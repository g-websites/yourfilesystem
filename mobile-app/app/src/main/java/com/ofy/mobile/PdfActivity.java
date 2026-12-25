package com.ofy.mobile;

import android.graphics.Bitmap;
import android.graphics.Color;
import android.graphics.pdf.PdfRenderer;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.util.DisplayMetrics;
import android.view.View;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import androidx.appcompat.app.AppCompatActivity;

import com.google.android.material.appbar.MaterialToolbar;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;

/**
 * PDF 在线预览：先把文件按字节收进 App 的缓存目录，再用系统自带的 PdfRenderer 逐页画成位图。
 *
 * 为什么不在线一页页取：PdfRenderer 要一个可随机读的文件描述符（要能读目录里的 xref），
 * 网络流不满足；所以「边下边显示」改成「下完立刻按页渲染」——手机靠电脑的局域网，
 * 几十 MB 的 PDF 通常几秒就好了，期间有进度条。下完的缓存在 App 里，下次打开秒开。
 */
public class PdfActivity extends AppCompatActivity {

    private static final int MAX_PAGES = 60; // 再多的页数也没人往下滚，留个上限省内存

    private long fileId;
    private String name = "PDF";
    private String ext = "pdf";
    private long size;

    private LinearLayout pages;
    private View loading;
    private TextView hint;
    private TextView pageInfo;

    private ParcelFileDescriptor pfd;
    private PdfRenderer renderer;
    private volatile boolean stopped;
    private final Handler ui = new Handler(Looper.getMainLooper());

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_pdf);

        fileId = getIntent().getLongExtra("id", 0);
        name = getIntent().getStringExtra("name");
        ext = getIntent().getStringExtra("ext");
        size = getIntent().getLongExtra("size", 0);
        if (name == null) name = "PDF";
        if (ext == null) ext = "pdf";

        MaterialToolbar bar = findViewById(R.id.toolbar);
        bar.setTitle(name);
        bar.setSubtitle(Fmt.size(size));
        bar.setNavigationOnClickListener(v -> finish());

        pages = findViewById(R.id.pages);
        loading = findViewById(R.id.loading);
        hint = findViewById(R.id.hint);
        pageInfo = findViewById(R.id.pageInfo);

        findViewById(R.id.downloadBtn).setOnClickListener(v -> download());
        open();
    }

    /** 缓存文件名带上文件 id + 大小，电脑上换了内容（大小变了）就会重新取。 */
    private File cacheFile() {
        return new File(getCacheDir(), "pdf-" + fileId + "-" + size + ".pdf");
    }

    private void open() {
        File f = cacheFile();
        if (f.exists() && f.length() == size) {
            render(f);
            return;
        }
        hint.setText("正在从电脑取这个 PDF…");
        new Thread(() -> {
            try (FileOutputStream out = new FileOutputStream(f)) {
                Api.download(fileId, out, percent -> ui.post(() ->
                        hint.setText("正在从电脑取这个 PDF… " + percent + "%")));
                ui.post(() -> render(f));
            } catch (Exception e) {
                ui.post(() -> fail(e.getMessage()));
            }
        }).start();
    }

    private void render(File f) {
        loading.setVisibility(View.VISIBLE);
        hint.setText("正在排版…");
        final int width = Math.max(320, getScreenWidth() - dp(24));
        new Thread(() -> {
            try {
                pfd = ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_ONLY);
                renderer = new PdfRenderer(pfd);
                final int count = renderer.getPageCount();
                final int shown = Math.min(count, MAX_PAGES);
                ui.post(() -> {
                    loading.setVisibility(View.GONE);
                    pageInfo.setText("共 " + count + " 页" + (count > shown ? "（显示前 " + shown + " 页）" : ""));
                    hint.setVisibility(count > shown ? View.VISIBLE : View.GONE);
                    if (count > shown) hint.setText("页数较多，手机上先显示前 " + shown + " 页；完整版可以下载到手机看。");
                });
                for (int i = 0; i < shown && !stopped; i++) {
                    final Bitmap bmp = renderPage(i, width);
                    final int index = i;
                    if (bmp == null) continue;
                    ui.post(() -> addPage(bmp, index + 1));
                }
            } catch (Exception e) {
                ui.post(() -> fail(e.getMessage()));
            }
        }).start();
    }

    /** 在渲染线程里调用：PdfRenderer 不保证线程安全，全流程只在一个后台线程里跑。 */
    private Bitmap renderPage(int index, int width) {
        try (PdfRenderer.Page page = renderer.openPage(index)) {
            float scale = width / (float) page.getWidth();
            int h = Math.max(1, (int) (page.getHeight() * scale));
            Bitmap bmp = Bitmap.createBitmap(width, h, Bitmap.Config.ARGB_8888);
            bmp.eraseColor(Color.WHITE);
            page.render(bmp, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY);
            return bmp;
        } catch (Exception e) {
            return null;
        }
    }

    private void addPage(Bitmap bmp, int pageNo) {
        if (stopped) return;
        ImageView iv = new ImageView(this);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.topMargin = dp(10);
        iv.setLayoutParams(lp);
        iv.setImageBitmap(bmp);
        iv.setBackgroundColor(Color.WHITE);
        iv.setContentDescription("第 " + pageNo + " 页");
        pages.addView(iv);

        TextView no = new TextView(this);
        no.setText("第 " + pageNo + " 页");
        no.setTextSize(11f);
        no.setTextColor(getColor(R.color.text_sub));
        no.setPadding(0, dp(4), 0, dp(2));
        pages.addView(no);
    }

    private void fail(String msg) {
        loading.setVisibility(View.GONE);
        hint.setVisibility(View.VISIBLE);
        hint.setText("这个 PDF 打不开：" + msg + "\n可以点下面的「下载到手机」用手机自带的阅读器看。");
    }

    private int getScreenWidth() {
        DisplayMetrics dm = new DisplayMetrics();
        getWindowManager().getDefaultDisplay().getMetrics(dm);
        return dm.widthPixels;
    }

    private int dp(int v) {
        return Math.round(v * getResources().getDisplayMetrics().density);
    }

    private void download() {
        Models.FileItem f = new Models.FileItem();
        f.id = fileId;
        f.name = name;
        f.ext = ext;
        f.size = size;
        BusyDialog busy = new BusyDialog(this, "下载到手机");
        busy.set("正在连接…", -1);
        busy.show();
        Downloader.download(this, f, busy, new Downloader.Callback() {
            @Override
            public void ok(String where) {
                busy.dismiss();
                Toast.makeText(PdfActivity.this, "已保存到 " + where, Toast.LENGTH_LONG).show();
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                Toast.makeText(PdfActivity.this, "下载失败：" + msg, Toast.LENGTH_LONG).show();
            }
        });
    }

    @Override
    protected void onDestroy() {
        stopped = true;
        if (renderer != null) {
            try {
                renderer.close();
            } catch (Exception ignored) {
            }
            renderer = null;
        }
        if (pfd != null) {
            try {
                pfd.close();
            } catch (IOException ignored) {
            }
            pfd = null;
        }
        super.onDestroy();
    }
}