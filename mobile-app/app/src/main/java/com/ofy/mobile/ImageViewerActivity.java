package com.ofy.mobile;

import android.graphics.drawable.Drawable;
import android.os.Bundle;
import android.view.View;
import android.widget.ImageView;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.annotation.Nullable;
import androidx.appcompat.app.AppCompatActivity;
import androidx.appcompat.widget.Toolbar;

import com.bumptech.glide.Glide;
import com.bumptech.glide.load.DataSource;
import com.bumptech.glide.load.engine.GlideException;
import com.bumptech.glide.request.RequestListener;
import com.bumptech.glide.request.target.Target;

/** 图片全屏预览 + 一键下载到手机。 */
public class ImageViewerActivity extends AppCompatActivity {

    private long id;
    private String name = "";
    private String ext = "";
    private long size;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_image);

        id = getIntent().getLongExtra("id", 0);
        name = getIntent().getStringExtra("name");
        ext = getIntent().getStringExtra("ext");
        size = getIntent().getLongExtra("size", 0);
        if (name == null) name = "图片";

        Toolbar toolbar = findViewById(R.id.toolbar);
        toolbar.setTitle(name);
        toolbar.setSubtitle(Fmt.size(size) + (ext == null || ext.isEmpty() ? "" : " · ." + ext));
        toolbar.setNavigationOnClickListener(v -> finish());

        ImageView img = findViewById(R.id.image);
        final View progress = findViewById(R.id.progress);
        ((TextView) findViewById(R.id.meta)).setText(name + "  ·  " + Fmt.size(size));

        Glide.with(this)
                .load(Api.viewUrl(id))
                .listener(new RequestListener<Drawable>() {
                    @Override
                    public boolean onLoadFailed(@Nullable GlideException e, Object model, @NonNull Target<Drawable> target, boolean isFirstResource) {
                        progress.setVisibility(View.GONE);
                        TextView m = findViewById(R.id.meta);
                        m.setText("这张图预览不了（可能是格式不支持），可以直接下载到手机再看");
                        return false;
                    }

                    @Override
                    public boolean onResourceReady(@NonNull Drawable resource, @NonNull Object model, Target<Drawable> target, @NonNull DataSource dataSource, boolean isFirstResource) {
                        progress.setVisibility(View.GONE);
                        return false;
                    }
                })
                .into(img);

        findViewById(R.id.downloadBtn).setOnClickListener(v -> {
            Models.FileItem f = new Models.FileItem();
            f.id = id;
            f.name = name;
            f.ext = ext == null ? "" : ext;
            f.size = size;
            BusyDialog busy = new BusyDialog(this, "下载到手机");
            busy.set("正在连接…", -1);
            busy.show();
            Downloader.download(this, f, busy, new Downloader.Callback() {
                @Override
                public void ok(String where) {
                    busy.dismiss();
                    ((TextView) findViewById(R.id.meta)).setText("已保存到 " + where);
                }

                @Override
                public void fail(String msg) {
                    busy.dismiss();
                    ((TextView) findViewById(R.id.meta)).setText("下载失败：" + msg);
                }
            });
        });
    }
}