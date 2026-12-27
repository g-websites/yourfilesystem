package com.ofy.mobile;

import android.graphics.drawable.Drawable;
import android.os.Bundle;
import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.widget.ImageView;
import android.widget.ProgressBar;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.annotation.Nullable;
import androidx.appcompat.app.AppCompatActivity;
import androidx.appcompat.widget.Toolbar;
import androidx.recyclerview.widget.RecyclerView;
import androidx.viewpager2.widget.ViewPager2;

import com.bumptech.glide.Glide;
import com.bumptech.glide.load.DataSource;
import com.bumptech.glide.load.engine.GlideException;
import com.bumptech.glide.request.RequestListener;
import com.bumptech.glide.request.target.Target;

/** 图片全屏预览：同一列表里的图片可以左右滑动切换上一张 / 下一张，并支持下载到手机。 */
public class ImageViewerActivity extends AppCompatActivity implements ImagePageAdapter.Listener {

    private Toolbar toolbar;
    private TextView meta;
    private ViewPager2 pager;

    /** 当前列表里的整条图片队列（按列表顺序），index 指向正在看的那个。 */
    private long[] ids = new long[0];
    private String[] names = new String[0];
    private String[] exts = new String[0];
    private long[] sizes = new long[0];
    private boolean[] failed = new boolean[0];
    private int index;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_image);

        readQueue();

        toolbar = findViewById(R.id.toolbar);
        meta = findViewById(R.id.meta);
        pager = findViewById(R.id.pager);

        toolbar.setNavigationOnClickListener(v -> finish());

        pager.setAdapter(new ImagePageAdapter(ids, this));
        pager.setOffscreenPageLimit(1);
        pager.registerOnPageChangeCallback(new ViewPager2.OnPageChangeCallback() {
            @Override
            public void onPageSelected(int position) {
                index = position;
                updateHeader();
            }
        });
        pager.setCurrentItem(index, false);
        updateHeader();

        findViewById(R.id.downloadBtn).setOnClickListener(v -> download());
    }

    /** 收下 BrowserActivity 传来的图片队列；没传（比如从别处单开）就退化成单张。 */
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
            names = new String[]{name == null ? "图片" : name};
            exts = new String[]{ext == null ? "" : ext};
            sizes = new long[]{getIntent().getLongExtra("size", 0)};
            index = 0;
        }
        if (index < 0) index = 0;
        if (index >= ids.length) index = ids.length - 1;
        failed = new boolean[ids.length];
    }

    private void updateHeader() {
        String name = names[index];
        String ext = exts[index] == null ? "" : exts[index];
        toolbar.setTitle(name);
        String sub = Fmt.size(sizes[index]) + (ext.isEmpty() ? "" : " · ." + ext);
        if (ids.length > 1) sub += " · " + (index + 1) + " / " + ids.length;
        toolbar.setSubtitle(sub);
        meta.setText(failed[index]
                ? "这张图预览不了（可能是格式不支持），可以直接下载到手机再看"
                : name + "  ·  " + Fmt.size(sizes[index]));
    }

    @Override
    public void onPageLoadState(int position, boolean ok) {
        if (position < 0 || position >= failed.length) return;
        failed[position] = !ok;
        if (position == index) updateHeader();
    }

    private void download() {
        final int at = index;
        Models.FileItem f = new Models.FileItem();
        f.id = ids[at];
        f.name = names[at];
        f.ext = exts[at] == null ? "" : exts[at];
        f.size = sizes[at];
        BusyDialog busy = new BusyDialog(this, "下载到手机");
        busy.set("正在连接…", -1);
        busy.show();
        Downloader.download(this, f, busy, new Downloader.Callback() {
            @Override
            public void ok(String where) {
                busy.dismiss();
                if (index == at) meta.setText("已保存到 " + where);
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                if (index == at) meta.setText("下载失败：" + msg);
            }
        });
    }
}

/** ViewPager2 的图片页适配器：每页一个可左右滑动的全屏 ImageView。 */
class ImagePageAdapter extends RecyclerView.Adapter<ImagePageAdapter.Holder> {

    interface Listener {
        void onPageLoadState(int position, boolean ok);
    }

    private final long[] ids;
    private final Listener listener;

    ImagePageAdapter(long[] ids, Listener listener) {
        this.ids = ids;
        this.listener = listener;
    }

    @NonNull
    @Override
    public Holder onCreateViewHolder(@NonNull ViewGroup parent, int viewType) {
        View v = LayoutInflater.from(parent.getContext()).inflate(R.layout.item_image_page, parent, false);
        return new Holder(v);
    }

    @Override
    public void onBindViewHolder(@NonNull Holder h, int position) {
        h.bind(ids[position], listener);
    }

    @Override
    public void onViewRecycled(@NonNull Holder h) {
        super.onViewRecycled(h);
        Glide.with(h.image).clear(h.image);
        h.image.setImageDrawable(null);
        h.progress.setVisibility(View.GONE);
    }

    @Override
    public int getItemCount() {
        return ids.length;
    }

    static class Holder extends RecyclerView.ViewHolder {
        final ImageView image;
        final ProgressBar progress;

        Holder(@NonNull View itemView) {
            super(itemView);
            image = itemView.findViewById(R.id.pageImage);
            progress = itemView.findViewById(R.id.pageProgress);
        }

        void bind(long id, Listener listener) {
            progress.setVisibility(View.VISIBLE);
            image.setImageDrawable(null);
            Glide.with(image)
                    .load(Api.viewUrl(id))
                    .listener(new RequestListener<Drawable>() {
                        @Override
                        public boolean onLoadFailed(@Nullable GlideException e, Object model,
                                                    @NonNull Target<Drawable> target, boolean isFirstResource) {
                            progress.setVisibility(View.GONE);
                            int pos = getBindingAdapterPosition();
                            if (pos != RecyclerView.NO_POSITION) listener.onPageLoadState(pos, false);
                            return false;
                        }

                        @Override
                        public boolean onResourceReady(@NonNull Drawable resource, @NonNull Object model,
                                                       Target<Drawable> target, @NonNull DataSource dataSource,
                                                       boolean isFirstResource) {
                            progress.setVisibility(View.GONE);
                            int pos = getBindingAdapterPosition();
                            if (pos != RecyclerView.NO_POSITION) listener.onPageLoadState(pos, true);
                            return false;
                        }
                    })
                    .into(image);
        }
    }
}