package com.ofy.mobile;

import android.media.AudioAttributes;
import android.media.MediaPlayer;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.widget.SeekBar;
import android.widget.TextView;
import android.widget.Toast;

import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;

import java.io.IOException;

/**
 * 在线听电脑上的音频（mp3 / m4a / flac / wav …）。
 *
 * 和视频走同一个 /m/media/<id>：电脑端边读边发、认 Range，所以能拖进度条，不用先下载。
 * 同一个文件夹里还有别的音频时，可以「上一首 / 下一首」，一首放完自动接着下一首。
 */
public class AudioActivity extends AppCompatActivity {

    private MediaPlayer player;
    private boolean prepared;
    private boolean userPaused;
    private boolean released;

    private TextView title;
    private TextView meta;
    private TextView posText;
    private TextView durText;
    private TextView stateText;
    private SeekBar bar;
    private View playBtn;
    private View prevBtn;
    private View nextBtn;
    private View loading;

    /** 当前文件夹里的整条音频队列（按列表顺序），index 指向正在听的那首。 */
    private long[] ids = new long[0];
    private String[] names = new String[0];
    private String[] exts = new String[0];
    private long[] sizes = new long[0];
    private int index;

    private final Handler ui = new Handler(Looper.getMainLooper());
    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            if (player == null || released) return;
            if (prepared) {
                int pos = player.getCurrentPosition();
                bar.setProgress(pos);
                posText.setText(Fmt.clock(pos));
            }
            ui.postDelayed(this, 400);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_audio);

        readQueue();

        title = findViewById(R.id.title);
        meta = findViewById(R.id.meta);
        posText = findViewById(R.id.posText);
        durText = findViewById(R.id.durText);
        stateText = findViewById(R.id.stateText);
        bar = findViewById(R.id.seek);
        playBtn = findViewById(R.id.playBtn);
        prevBtn = findViewById(R.id.prevBtn);
        nextBtn = findViewById(R.id.nextBtn);
        loading = findViewById(R.id.loading);

        com.google.android.material.appbar.MaterialToolbar tbar = findViewById(R.id.toolbar);
        tbar.setNavigationOnClickListener(v -> finish());
        tbar.setTitle("在线听");

        findViewById(R.id.downloadBtn).setOnClickListener(v -> download());
        playBtn.setOnClickListener(v -> toggle());
        prevBtn.setOnClickListener(v -> playAt(index - 1));
        nextBtn.setOnClickListener(v -> playAt(index + 1));

        bar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener() {
            @Override
            public void onProgressChanged(SeekBar sb, int progress, boolean fromUser) {
                if (fromUser) posText.setText(Fmt.clock(progress));
            }

            @Override
            public void onStartTrackingTouch(SeekBar sb) {
            }

            @Override
            public void onStopTrackingTouch(SeekBar sb) {
                if (player != null && prepared) {
                    player.seekTo(sb.getProgress());
                    if (!player.isPlaying() && !userPaused) player.start();
                }
            }
        });

        playAt(index);
    }

    /** 收下 BrowserActivity 传来的整条队列；没传就退化成单曲。 */
    private void readQueue() {
        ids = getIntent().getLongArrayExtra("ids");
        names = getIntent().getStringArrayExtra("names");
        exts = getIntent().getStringArrayExtra("exts");
        sizes = getIntent().getLongArrayExtra("sizes");
        index = getIntent().getIntExtra("index", 0);
        if (ids == null || ids.length == 0 || names == null || exts == null || sizes == null
                || names.length != ids.length || exts.length != ids.length || sizes.length != ids.length) {
            long id = getIntent().getLongExtra("id", 0);
            String name = getIntent().getStringExtra("name");
            String ext = getIntent().getStringExtra("ext");
            ids = new long[]{id};
            names = new String[]{name == null ? "音频" : name};
            exts = new String[]{ext == null ? "" : ext};
            sizes = new long[]{getIntent().getLongExtra("size", 0)};
            index = 0;
        }
        if (index < 0) index = 0;
        if (index >= ids.length) index = ids.length - 1;
    }

    private void playAt(int i) {
        if (i < 0 || i >= ids.length) return;
        index = i;
        String ext = exts[i] == null ? "" : exts[i];
        title.setText(names[i]);
        meta.setText(Fmt.size(sizes[i]) + (ext.isEmpty() ? "" : " · ." + ext)
                + (ids.length > 1 ? " · 第 " + (i + 1) + " / " + ids.length + " 首" : ""));
        boolean multi = ids.length > 1;
        prevBtn.setVisibility(multi ? View.VISIBLE : View.GONE);
        nextBtn.setVisibility(multi ? View.VISIBLE : View.GONE);
        prevBtn.setAlpha(i > 0 ? 1f : 0.35f);
        nextBtn.setAlpha(i + 1 < ids.length ? 1f : 0.35f);

        released = false;
        prepared = false;
        userPaused = false;
        ui.removeCallbacks(tick);
        stopPlayer();
        bar.setProgress(0);
        posText.setText("00:00");
        durText.setText("00:00");
        stateText.setText("正在从电脑取流…");
        loading.setVisibility(View.VISIBLE);
        playBtn.setEnabled(false);
        updateBtn(false);

        player = new MediaPlayer();
        player.setAudioAttributes(new AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_MEDIA)
                .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                .build());
        try {
            player.setDataSource(Api.mediaUrl(ids[i]));
        } catch (IOException e) {
            onBroken("连不上电脑：" + e.getMessage());
            return;
        }
        player.setOnPreparedListener(mp -> {
            prepared = true;
            loading.setVisibility(View.GONE);
            playBtn.setEnabled(true);
            int dur = mp.getDuration();
            bar.setMax(Math.max(dur, 1));
            durText.setText(Fmt.clock(dur));
            mp.start();
            stateText.setText("正在播放");
            updateBtn(true);
            ui.removeCallbacks(tick);
            ui.post(tick);
        });
        // 放完自动接下一首；最后一首才停下来
        player.setOnCompletionListener(mp -> {
            if (index + 1 < ids.length) {
                playAt(index + 1);
            } else {
                stateText.setText("播放完了");
                updateBtn(false);
                bar.setProgress(0);
                posText.setText("00:00");
            }
        });
        player.setOnErrorListener((mp, what, extra) -> {
            onBroken("手机自带的播放器解不了这个音频格式（常见于 .ape、.wma 或特殊编码）。可以先下载到手机用别的播放器听。");
            return true;
        });
        player.prepareAsync();
    }

    private void stopPlayer() {
        if (player == null) return;
        try {
            player.reset();
            player.release();
        } catch (Exception ignored) {
        }
        player = null;
    }

    private void onBroken(String msg) {
        loading.setVisibility(View.GONE);
        playBtn.setEnabled(false);
        stateText.setText("播放失败");
        new AlertDialog.Builder(this)
                .setTitle("这个音频放不出来")
                .setMessage(msg)
                .setPositiveButton("下载到手机", (d, w) -> download())
                .setNegativeButton("知道了", null)
                .show();
    }

    private void toggle() {
        if (player == null || !prepared) return;
        if (player.isPlaying()) {
            player.pause();
            userPaused = true;
            stateText.setText("已暂停");
            updateBtn(false);
        } else {
            player.start();
            userPaused = false;
            stateText.setText("正在播放");
            updateBtn(true);
        }
    }

    private void updateBtn(boolean playing) {
        ((TextView) playBtn).setText(playing ? "❚❚  暂停" : "▶  播放");
    }

    private void download() {
        Models.FileItem f = new Models.FileItem();
        f.id = ids[index];
        f.name = names[index];
        f.ext = exts[index] == null ? "" : exts[index];
        f.size = sizes[index];
        BusyDialog busy = new BusyDialog(this, "下载到手机");
        busy.set("正在连接…", -1);
        busy.show();
        Downloader.download(this, f, busy, new Downloader.Callback() {
            @Override
            public void ok(String where) {
                busy.dismiss();
                Toast.makeText(AudioActivity.this, "已保存到 " + where, Toast.LENGTH_LONG).show();
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                Toast.makeText(AudioActivity.this, "下载失败：" + msg, Toast.LENGTH_LONG).show();
            }
        });
    }

    @Override
    protected void onDestroy() {
        released = true;
        ui.removeCallbacks(tick);
        stopPlayer();
        super.onDestroy();
    }
}