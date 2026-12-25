package com.ofy.mobile;

import android.net.Uri;
import android.os.Bundle;
import android.view.View;
import android.widget.MediaController;
import android.widget.ProgressBar;
import android.widget.TextView;
import android.widget.Toast;
import android.widget.VideoView;

import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;

/**
 * 在线预览电脑上的视频。
 *
 * 用的是电脑端 /m/media/<id>：那个接口认 Range 头，所以进度条能随便拖，
 * 不用把整个文件先下到手机。不设体积上限，多大的文件都照着播。
 *
 * 同一个文件夹里还有别的视频时，可以「上一个 / 下一个」，一个播完会自动接下一个。
 */
public class VideoActivity extends AppCompatActivity {

    private VideoView video;
    private ProgressBar loading;
    private TextView title;
    private TextView tip;
    private TextView posText;
    private View prevBtn;
    private View nextBtn;

    /** 当前文件夹里的整条视频队列（按列表顺序），index 指向正在播的那个。 */
    private long[] ids = new long[0];
    private String[] names = new String[0];
    private String[] exts = new String[0];
    private long[] sizes = new long[0];
    private int index;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_video);

        readQueue();

        video = findViewById(R.id.video);
        loading = findViewById(R.id.loading);
        title = findViewById(R.id.title);
        tip = findViewById(R.id.tip);
        posText = findViewById(R.id.posText);
        prevBtn = findViewById(R.id.prevBtn);
        nextBtn = findViewById(R.id.nextBtn);

        findViewById(R.id.backBtn).setOnClickListener(v -> finish());
        findViewById(R.id.downloadBtn).setOnClickListener(v -> download());
        prevBtn.setOnClickListener(v -> playAt(index - 1));
        nextBtn.setOnClickListener(v -> playAt(index + 1));

        MediaController mc = new MediaController(this);
        // 队列条挪到了顶部，底部留给播放进度条
        mc.setAnchorView(video);
        video.setMediaController(mc);
        video.setOnPreparedListener(mp -> {
            loading.setVisibility(View.GONE);
            mp.setLooping(false);
            video.start();
        });
        video.setOnErrorListener((mp, what, extra) -> {
            loading.setVisibility(View.GONE);
            new AlertDialog.Builder(VideoActivity.this)
                    .setTitle("这个视频放不出来")
                    .setMessage("电脑上的文件没问题，是手机自带的播放器解不了这个编码（常见于 .rmvb、"
                            + "某些 HEVC/H.265 或特殊封装的 .mkv）。\n\n可以先下载到手机用别的播放器看，"
                            + "或者直接在电脑上看。")
                    .setPositiveButton("下载到手机", (d, w) -> download())
                    .setNegativeButton("知道了", null)
                    .show();
            return true;
        });
        // 播完自动接下一个，最后一个才提示「播放完了」
        video.setOnCompletionListener(mp -> {
            if (index + 1 < ids.length) {
                playAt(index + 1);
            } else {
                Toast.makeText(this, "播放完了", Toast.LENGTH_SHORT).show();
            }
        });

        playAt(index);
    }

    /** 收下 BrowserActivity 传来的整条队列；没传（比如从别处单开）就退化成单曲。 */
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
            names = new String[]{name == null ? "视频" : name};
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
        title.setText(names[i]);
        String ext = exts[i] == null ? "" : exts[i];
        tip.setText(Fmt.size(sizes[i]) + (ext.isEmpty() ? "" : " · ." + ext));
        posText.setText(ids.length > 1 ? (i + 1) + " / " + ids.length : "");
        posText.setVisibility(ids.length > 1 ? View.VISIBLE : View.GONE);
        prevBtn.setVisibility(ids.length > 1 ? View.VISIBLE : View.GONE);
        nextBtn.setVisibility(ids.length > 1 ? View.VISIBLE : View.GONE);
        prevBtn.setAlpha(i > 0 ? 1f : 0.35f);
        nextBtn.setAlpha(i + 1 < ids.length ? 1f : 0.35f);

        loading.setVisibility(View.VISIBLE);
        video.setVideoURI(Uri.parse(Api.mediaUrl(ids[i])));
        video.requestFocus();
        video.start();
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
                Toast.makeText(VideoActivity.this, "已保存到 " + where, Toast.LENGTH_LONG).show();
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                Toast.makeText(VideoActivity.this, "下载失败：" + msg, Toast.LENGTH_LONG).show();
            }
        });
    }

    @Override
    protected void onPause() {
        super.onPause();
        if (video != null && video.isPlaying()) video.pause();
    }
}