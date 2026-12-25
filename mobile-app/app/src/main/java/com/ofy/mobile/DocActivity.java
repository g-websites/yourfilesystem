package com.ofy.mobile;

import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.widget.TextView;
import android.widget.Toast;

import androidx.appcompat.app.AppCompatActivity;

import com.google.android.material.appbar.MaterialToolbar;

import org.json.JSONObject;

/**
 * 文档在线预览（Word / Excel / PPT / Markdown / txt / sql / 各种代码）。
 *
 * 内容由电脑端 /m/doc/<id> 解析好再发过来：Office 转 HTML、md 转 HTML、纯文本直接给字，
 * 手机这边只负责用 WebView 显示——不装 Office、不下载文件也能看。
 */
public class DocActivity extends AppCompatActivity {

    private long fileId;
    private String name = "文档";
    private String ext = "";
    private long size;

    private WebView web;
    private View loading;
    private TextView noteBar;
    private TextView emptyText;

    private final Handler ui = new Handler(Looper.getMainLooper());

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_doc);

        fileId = getIntent().getLongExtra("id", 0);
        name = getIntent().getStringExtra("name");
        ext = getIntent().getStringExtra("ext");
        size = getIntent().getLongExtra("size", 0);
        if (name == null) name = "文档";
        if (ext == null) ext = "";

        MaterialToolbar bar = findViewById(R.id.toolbar);
        bar.setTitle(name);
        bar.setSubtitle(Fmt.size(size) + (ext.isEmpty() ? "" : " · ." + ext));
        bar.setNavigationOnClickListener(v -> finish());

        web = findViewById(R.id.web);
        loading = findViewById(R.id.loading);
        noteBar = findViewById(R.id.noteBar);
        emptyText = findViewById(R.id.emptyText);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(false);
        s.setDefaultTextEncodingName("UTF-8");
        web.setBackgroundColor(0xFFFFFFFF);

        findViewById(R.id.downloadBtn).setOnClickListener(v -> download());
        load();
    }

    private void load() {
        loading.setVisibility(View.VISIBLE);
        new Thread(() -> {
            try {
                JSONObject d = Api.doc(fileId);
                String kind = d.optString("kind", "none");
                String html = d.optString("html", "");
                String text = d.optString("text", "");
                String note = d.optString("note", "");
                ui.post(() -> show(kind, html, text, note));
            } catch (Exception e) {
                ui.post(() -> fail(e.getMessage()));
            }
        }).start();
    }

    private void show(String kind, String html, String text, String note) {
        loading.setVisibility(View.GONE);
        if (note != null && !note.trim().isEmpty()) {
            noteBar.setText(note.trim());
            noteBar.setVisibility(View.VISIBLE);
        }
        switch (kind) {
            case "html":
                web.loadDataWithBaseURL(null, wrap(html), "text/html", "UTF-8", null);
                break;
            case "text": {
                String pre = "<pre class=\"plain\">" + esc(text) + "</pre>";
                web.loadDataWithBaseURL(null, wrap(pre), "text/html", "UTF-8", null);
                break;
            }
            case "pdf":
                // 理论上进不来（PDF 走 PdfActivity），兜底提示一下
                web.setVisibility(View.GONE);
                emptyText.setText("这个 PDF 没能按页打开，点下面的「下载到手机」用手机自带的阅读器看。");
                emptyText.setVisibility(View.VISIBLE);
                break;
            default:
                web.setVisibility(View.GONE);
                emptyText.setText(note == null || note.trim().isEmpty()
                        ? "这个文档暂时没法在手机上预览，可以下载到手机或用电脑打开。"
                        : note.trim());
                emptyText.setVisibility(View.VISIBLE);
                break;
        }
    }

    private void fail(String msg) {
        loading.setVisibility(View.GONE);
        web.setVisibility(View.GONE);
        emptyText.setText("预览失败：" + msg + "\n\n点下面的「下载到手机」可以直接存到手机里看。");
        emptyText.setVisibility(View.VISIBLE);
    }

    /** 给电脑端拼好的 HTML 套一层手机友好的排版：字号、行高、表格、代码块、图片宽度。 */
    private String wrap(String body) {
        String css = "body{margin:16px 14px 28px;font:15px/1.75 sans-serif;color:#1F2330;"
                + "word-wrap:break-word;overflow-wrap:break-word}"
                + "h1,h2,h3,h4{line-height:1.4;margin:18px 0 8px}"
                + "h1{font-size:21px}h2{font-size:19px}h3{font-size:17px}h4{font-size:15px;color:#79808F}"
                + "p{margin:8px 0}"
                + "table{border-collapse:collapse;width:100%;font-size:13px;margin:10px 0}"
                + "td,th{border:1px solid #E6E9F0;padding:6px 8px;vertical-align:top}"
                + "th{background:#F4F5F7}"
                + "img{max-width:100%;height:auto;border-radius:6px}"
                + "pre{background:#F4F5F7;padding:12px;border-radius:10px;font-size:12.5px;"
                + "white-space:pre-wrap;word-break:break-word;margin:10px 0}"
                + "code{background:#F4F5F7;padding:1px 4px;border-radius:4px;font-size:12.5px}"
                + "pre code{background:none;padding:0}"
                + "blockquote{margin:10px 0;padding:4px 12px;border-left:3px solid #4F6BF6;color:#79808F}"
                + "a{color:#4F6BF6}hr{border:none;border-top:1px solid #E6E9F0;margin:16px 0}"
                + "pre.plain{font-family:monospace;font-size:12.5px;line-height:1.6}";
        return "<!doctype html><html><head><meta charset=\"utf-8\">"
                + "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">"
                + "<style>" + css + "</style></head><body>" + body + "</body></html>";
    }

    private static String esc(String s) {
        if (s == null) return "";
        return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;");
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
                Toast.makeText(DocActivity.this, "已保存到 " + where, Toast.LENGTH_LONG).show();
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                Toast.makeText(DocActivity.this, "下载失败：" + msg, Toast.LENGTH_LONG).show();
            }
        });
    }

    @Override
    protected void onDestroy() {
        if (web != null) {
            web.destroy();
            web = null;
        }
        super.onDestroy();
    }
}