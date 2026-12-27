package com.ofy.mobile;

import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.provider.OpenableColumns;
import android.text.Editable;
import android.text.TextWatcher;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;
import androidx.appcompat.widget.Toolbar;
import androidx.recyclerview.widget.GridLayoutManager;
import androidx.recyclerview.widget.LinearLayoutManager;
import androidx.recyclerview.widget.RecyclerView;

import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * 文件浏览。两种看法共用这一页：
 *  - scope=dir（默认）：在某个电脑文件夹里逐层往下钻，可以上传、可以看子文件夹；
 *  - scope=category / uncategorized：看某个分类（含子分类）里的文件，用来按分类检索。
 */
public class BrowserActivity extends AppCompatActivity {

    private String scope = "dir";
    private long dirId;
    private String dirName = "";
    private long catId;
    private String catName = "";

    private String sub = "";
    private String keyword = "";
    private String sort = "mtime_desc";
    private String sortLabel = "最新";
    private int page = 1;
    private int total = 0;
    private static final int PAGE_SIZE = 60;
    private boolean loading = false;

    private final List<Models.FileItem> items = new ArrayList<>();
    private FileAdapter fileAdapter;
    private SubAdapter subAdapter;

    private RecyclerView fileList;
    private RecyclerView subList;
    private View subWrap;
    private View emptyView;
    private View progress;
    private TextView emptyText;
    private TextView countText;
    private TextView subTitle;
    private LinearLayout crumb;
    private View crumbBar;
    private EditText search;
    private TextView sortBtn;
    private Toolbar toolbar;

    private final ExecutorService io = Executors.newSingleThreadExecutor();
    private final Handler ui = new Handler(Looper.getMainLooper());
    private Runnable searchPending;
    // 缩略图是电脑端按需生成的，第一次进某个文件夹时可能还没好：这里只自动补刷一次
    private boolean thumbRetryScheduled;

    private final ActivityResultLauncher<String[]> picker =
            registerForActivityResult(new ActivityResultContracts.OpenMultipleDocuments(), uris -> {
                if (uris != null && !uris.isEmpty()) uploadAll(uris);
            });

    private boolean isCategoryMode() {
        return !"dir".equals(scope);
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_browser);

        scope = getIntent().getStringExtra("scope");
        if (scope == null) scope = "dir";
        dirId = getIntent().getLongExtra("dirId", 0);
        dirName = getIntent().getStringExtra("dirName");
        if (dirName == null) dirName = "文件夹";
        catId = getIntent().getLongExtra("catId", 0);
        catName = getIntent().getStringExtra("catName");
        if (catName == null) catName = "分类";

        toolbar = findViewById(R.id.toolbar);
        toolbar.setTitle(isCategoryMode() ? catName : dirName);
        setSupportActionBar(toolbar);
        toolbar.setNavigationOnClickListener(v -> finish());

        crumbBar = findViewById(R.id.crumbBar);
        crumb = findViewById(R.id.crumb);
        subWrap = findViewById(R.id.subWrap);
        subTitle = findViewById(R.id.subTitle);
        subList = findViewById(R.id.subList);
        fileList = findViewById(R.id.fileList);
        emptyView = findViewById(R.id.emptyView);
        emptyText = findViewById(R.id.emptyText);
        progress = findViewById(R.id.progress);
        countText = findViewById(R.id.countText);
        search = findViewById(R.id.search);
        sortBtn = findViewById(R.id.sortBtn);

        if (isCategoryMode()) {
            // 分类里没有「子文件夹」这层，也不该在这里上传（文件得落到某个文件夹里）
            crumbBar.setVisibility(View.GONE);
            subWrap.setVisibility(View.GONE);
            findViewById(R.id.uploadFab).setVisibility(View.GONE);
            ((com.google.android.material.textfield.TextInputLayout) findViewById(R.id.searchBox))
                    .setHint("搜索这个分类里的文件名");
            toolbar.setSubtitle("category".equals(scope) ? "分类 · 含子分类" : "还没归类的文件");
        }

        subAdapter = new SubAdapter(s -> {
            sub = s.rel;
            reload();
        });
        subList.setLayoutManager(new LinearLayoutManager(this, LinearLayoutManager.HORIZONTAL, false));
        subList.setAdapter(subAdapter);

        fileAdapter = new FileAdapter(new FileAdapter.Listener() {
            @Override
            public void onClick(Models.FileItem f) {
                openFile(f);
            }

            @Override
            public void onLongClick(Models.FileItem f) {
                showFileActions(f);
            }
        });
        GridLayoutManager gm = new GridLayoutManager(this, 3);
        fileList.setLayoutManager(gm);
        fileList.setAdapter(fileAdapter);

        fileList.addOnScrollListener(new RecyclerView.OnScrollListener() {
            @Override
            public void onScrolled(RecyclerView rv, int dx, int dy) {
                if (dy <= 0 || loading) return;
                int last = gm.findLastVisibleItemPosition();
                if (items.size() < total && last >= items.size() - 4) loadFiles(page + 1, true);
            }
        });

        search.addTextChangedListener(new TextWatcher() {
            @Override
            public void beforeTextChanged(CharSequence s, int st, int c, int a) {
            }

            @Override
            public void onTextChanged(CharSequence s, int st, int b, int c) {
            }

            @Override
            public void afterTextChanged(Editable s) {
                final String kw = s.toString().trim();
                if (searchPending != null) ui.removeCallbacks(searchPending);
                searchPending = () -> {
                    if (!kw.equals(keyword)) {
                        keyword = kw;
                        reload();
                    }
                };
                ui.postDelayed(searchPending, 320);
            }
        });

        sortBtn.setOnClickListener(v -> pickSort());
        findViewById(R.id.uploadFab).setOnClickListener(v -> picker.launch(new String[]{"*/*"}));

        reload();
    }

    @Override
    protected void onResume() {
        super.onResume();
        // 从分类页回来时文件可能已经变了，静默刷一遍
        if (!items.isEmpty()) loadFiles(1, false);
    }

    @Override
    public boolean onCreateOptionsMenu(Menu menu) {
        getMenuInflater().inflate(R.menu.browser_menu, menu);
        if (isCategoryMode()) {
            MenuItem root = menu.findItem(R.id.action_root);
            if (root != null) root.setVisible(false);
        }
        return true;
    }

    @Override
    public boolean onOptionsItemSelected(MenuItem item) {
        if (item.getItemId() == R.id.action_refresh) {
            reload();
            return true;
        }
        if (item.getItemId() == R.id.action_root) {
            sub = "";
            reload();
            return true;
        }
        if (item.getItemId() == R.id.action_info) {
            new AlertDialog.Builder(this)
                    .setTitle("当前连接的电脑")
                    .setMessage(Api.base + "\n\n状态：已配对（电脑端配对码已自动刷新）")
                    .setPositiveButton("知道了", null)
                    .show();
            return true;
        }
        return super.onOptionsItemSelected(item);
    }

    // ---------- 加载 ----------

    private void reload() {
        page = 1;
        items.clear();
        fileAdapter.submit(null);
        if (!isCategoryMode()) renderCrumbs();
        loadSubDirs();
        loadFiles(1, false);
    }

    private void loadSubDirs() {
        if (isCategoryMode()) return;
        final String s = sub;
        final boolean showSubs = keyword.isEmpty();
        io.execute(() -> {
            List<Models.Sub> subs = new ArrayList<>();
            try {
                subs = Models.parseSubs(Api.subDirs(dirId, s));
            } catch (Exception ignored) {
            }
            final List<Models.Sub> out = subs;
            ui.post(() -> {
                if (!s.equals(sub)) return;
                subAdapter.submit(out);
                subWrap.setVisibility(showSubs && !out.isEmpty() ? View.VISIBLE : View.GONE);
                subTitle.setText("子文件夹 · " + out.size() + " 个");
            });
        });
    }

    private void loadFiles(final int p, final boolean append) {
        if (loading) return;
        loading = true;
        if (!append) progress.setVisibility(View.VISIBLE);
        final String s = sub;
        final String kw = keyword;
        final String st = sort;
        io.execute(() -> {
            try {
                JSONObject o;
                if ("category".equals(scope)) {
                    o = Api.filesInCategory(catId, p, PAGE_SIZE, kw, st);
                } else if ("uncategorized".equals(scope)) {
                    o = Api.filesUncategorized(p, PAGE_SIZE, kw, st);
                } else {
                    o = Api.files(dirId, s, p, PAGE_SIZE, kw, st);
                }
                final List<Models.FileItem> list = Models.parseFiles(o);
                final int tot = o.optInt("total", list.size());
                ui.post(() -> {
                    if (!s.equals(sub) || !kw.equals(keyword) || !st.equals(sort)) {
                        loading = false;
                        progress.setVisibility(View.GONE);
                        return;
                    }
                    page = p;
                    total = tot;
                    if (append) {
                        items.addAll(list);
                        fileAdapter.append(list);
                    } else {
                        items.clear();
                        items.addAll(list);
                        fileAdapter.submit(list);
                    }
                    progress.setVisibility(View.GONE);
                    loading = false;
                    countText.setText("共 " + total + " 个文件" + (kw.isEmpty() ? "" : "（搜索：整棵树）"));
                    if (items.isEmpty()) {
                        emptyText.setText(emptyHint(kw));
                        emptyView.setVisibility(View.VISIBLE);
                    } else {
                        emptyView.setVisibility(View.GONE);
                        maybeRetryThumbs(list, p);
                    }
                });
            } catch (Exception e) {
                final String msg = e.getMessage() == null ? "读不到文件列表" : e.getMessage();
                ui.post(() -> {
                    loading = false;
                    progress.setVisibility(View.GONE);
                    emptyText.setText(msg);
                    emptyView.setVisibility(View.VISIBLE);
                    toast(msg);
                });
            }
        });
    }

    private String emptyHint(String kw) {
        if (!kw.isEmpty()) {
            return isCategoryMode()
                    ? "这个分类里没有名字带「" + kw + "」的文件"
                    : "没找到名字里带「" + kw + "」的文件";
        }
        if ("category".equals(scope)) {
            return "这个分类里还没有文件\n长按文件夹里的文件 →「加入分类…」就能放进来";
        }
        if ("uncategorized".equals(scope)) {
            return "所有文件都已经归好类了";
        }
        return "这一层还没有文件\n点右下角「上传」把照片视频传进来";
    }

    /** 这一页还有图片/视频没生成好缩略图时，1.8 秒后悄悄补刷一次（只做一次）。 */
    private void maybeRetryThumbs(List<Models.FileItem> list, int p) {
        if (thumbRetryScheduled || p != 1) return;
        boolean pending = false;
        for (Models.FileItem f : list) {
            if (("image".equals(f.kind) || "video".equals(f.kind)) && !f.thumb) {
                pending = true;
                break;
            }
        }
        if (!pending) return;
        thumbRetryScheduled = true;
        ui.postDelayed(() -> {
            thumbRetryScheduled = false;
            if (!isFinishing() && page == 1) loadFiles(1, false);
        }, 1800);
    }

    // ---------- 面包屑 ----------

    private void renderCrumbs() {
        crumb.removeAllViews();
        String[] segs = sub.isEmpty() ? new String[0] : sub.split("/");
        addCrumb(dirName, 0);
        for (int i = 0; i < segs.length; i++) {
            View sep = new TextView(this);
            ((TextView) sep).setText(" / ");
            ((TextView) sep).setTextColor(getColor(R.color.text_sub));
            crumb.addView(sep);
            addCrumb(segs[i], i + 1);
        }
    }

    private void addCrumb(String text, final int depth) {
        TextView t = new TextView(this);
        t.setText(text);
        t.setTextSize(13f);
        t.setPadding(4, 8, 4, 8);
        t.setTextColor(depth == (sub.isEmpty() ? 0 : sub.split("/").length)
                ? getColor(R.color.text)
                : getColor(R.color.brand));
        t.setOnClickListener(v -> {
            StringBuilder sb = new StringBuilder();
            String[] segs = sub.isEmpty() ? new String[0] : sub.split("/");
            for (int i = 0; i < depth; i++) {
                if (i > 0) sb.append('/');
                sb.append(segs[i]);
            }
            sub = sb.toString();
            reload();
        });
        crumb.addView(t);
    }

    // ---------- 排序 ----------

    private void pickSort() {
        final String[] labels = {"最新修改", "最早修改", "名称 A → Z", "名称 Z → A", "大小 从大到小", "大小 从小到大"};
        final String[] keys = {"mtime_desc", "mtime_asc", "name_asc", "name_desc", "size_desc", "size_asc"};
        final String[] shortLabels = {"最新", "最早", "名称↑", "名称↓", "大小↓", "大小↑"};
        int cur = 0;
        for (int i = 0; i < keys.length; i++) if (keys[i].equals(sort)) cur = i;
        new AlertDialog.Builder(this)
                .setTitle("排序方式")
                .setSingleChoiceItems(labels, cur, (d, which) -> {
                    sort = keys[which];
                    sortLabel = shortLabels[which];
                    sortBtn.setText(sortLabel);
                    d.dismiss();
                    reload();
                })
                .show();
    }

    // ---------- 打开文件 ----------

    private void openFile(Models.FileItem f) {
        if (Fmt.isImage(f.kind)) {
            startImage(f);
            return;
        }
        if (Fmt.isVideo(f.kind)) {
            playVideo(f);
            return;
        }
        if (Fmt.isAudio(f.kind)) {
            playAudio(f);
            return;
        }
        if (Fmt.isDoc(f.ext)) {
            openDoc(f);
            return;
        }
        showDetails(f);
    }

    /** 文档预览：PDF 由手机按页渲染，Word/Excel/PPT/Markdown/纯文本都交给电脑端解析成 HTML。 */
    private void openDoc(final Models.FileItem f) {
        Intent i = new Intent(this, Fmt.isPdf(f.ext) ? PdfActivity.class : DocActivity.class);
        i.putExtra("id", f.id);
        i.putExtra("name", f.name);
        i.putExtra("ext", f.ext);
        i.putExtra("size", f.size);
        startActivity(i);
    }

    /**
     * 图片预览：把当前列表里的所有图片按看到的顺序整条传给预览页，
     * 这样在预览页可以左右滑动切换上一张 / 下一张。
     */
    private void startImage(final Models.FileItem f) {
        List<Models.FileItem> queue = new ArrayList<>();
        for (Models.FileItem it : items) {
            if (Fmt.isImage(it.kind)) queue.add(it);
        }
        int index = -1;
        for (int i = 0; i < queue.size(); i++) {
            if (queue.get(i).id == f.id) {
                index = i;
                break;
            }
        }
        if (index < 0) {
            // 点开的文件还没在当前页里（比如刚翻页/搜索），至少让它自己能预览
            queue.add(0, f);
            index = 0;
        }

        long[] ids = new long[queue.size()];
        String[] names = new String[queue.size()];
        String[] exts = new String[queue.size()];
        long[] sizes = new long[queue.size()];
        for (int i = 0; i < queue.size(); i++) {
            Models.FileItem it = queue.get(i);
            ids[i] = it.id;
            names[i] = it.name;
            exts[i] = it.ext == null ? "" : it.ext;
            sizes[i] = it.size;
        }

        Intent i = new Intent(this, ImageViewerActivity.class);
        i.putExtra("id", f.id);
        i.putExtra("name", f.name);
        i.putExtra("ext", f.ext);
        i.putExtra("size", f.size);
        i.putExtra("ids", ids);
        i.putExtra("names", names);
        i.putExtra("exts", exts);
        i.putExtra("sizes", sizes);
        i.putExtra("index", index);
        startActivity(i);
    }

    /** 视频在线播放：不设体积上限，文件多大都直接取流（电脑端只边读边发，不转码）。 */
    private void playVideo(final Models.FileItem f) {
        startPlayer(f, VideoActivity.class, true);
    }

    private void playAudio(final Models.FileItem f) {
        startPlayer(f, AudioActivity.class, false);
    }

    /**
     * 把「当前列表里的同类媒体」整条传给播放页：这样在播放器里可以上一个 / 下一个，
     * 一个放完还能自动接着放。顺序就是列表里看到的顺序（含当前排序）。
     */
    private void startPlayer(final Models.FileItem f, Class<?> target, boolean videoMode) {
        List<Models.FileItem> queue = new ArrayList<>();
        for (Models.FileItem it : items) {
            if (videoMode ? Fmt.isVideo(it.kind) : Fmt.isAudio(it.kind)) queue.add(it);
        }
        int index = -1;
        for (int i = 0; i < queue.size(); i++) {
            if (queue.get(i).id == f.id) {
                index = i;
                break;
            }
        }
        if (index < 0) {
            // 点开的文件还没在当前页里（比如刚翻页/搜索），至少让它自己能被播
            queue.add(0, f);
            index = 0;
        }

        long[] ids = new long[queue.size()];
        String[] names = new String[queue.size()];
        String[] exts = new String[queue.size()];
        long[] sizes = new long[queue.size()];
        for (int i = 0; i < queue.size(); i++) {
            Models.FileItem it = queue.get(i);
            ids[i] = it.id;
            names[i] = it.name;
            exts[i] = it.ext == null ? "" : it.ext;
            sizes[i] = it.size;
        }

        Intent i = new Intent(this, target);
        i.putExtra("id", f.id);
        i.putExtra("name", f.name);
        i.putExtra("ext", f.ext);
        i.putExtra("size", f.size);
        i.putExtra("ids", ids);
        i.putExtra("names", names);
        i.putExtra("exts", exts);
        i.putExtra("sizes", sizes);
        i.putExtra("index", index);
        startActivity(i);
    }

    // ---------- 文件操作 ----------

    private void showFileActions(final Models.FileItem f) {
        final List<String> actions = new ArrayList<>();
        final List<Runnable> runs = new ArrayList<>();

        if (Fmt.isImage(f.kind)) {
            actions.add("看大图");
            runs.add(() -> openFile(f));
        } else if (Fmt.isVideo(f.kind)) {
            actions.add("在线播放");
            runs.add(() -> playVideo(f));
        } else if (Fmt.isAudio(f.kind)) {
            actions.add("在线听");
            runs.add(() -> playAudio(f));
        } else if (Fmt.isDoc(f.ext)) {
            actions.add("在线预览");
            runs.add(() -> openDoc(f));
        }
        actions.add("下载到手机");
        runs.add(() -> startDownload(f));

        actions.add("加入分类…");
        runs.add(() -> pickCategories(f));

        if ("category".equals(scope)) {
            actions.add("移出「" + catName + "」");
            runs.add(() -> removeFromCategory(f));
        }
        actions.add("详情");
        runs.add(() -> showDetails(f));

        new AlertDialog.Builder(this)
                .setTitle(f.name)
                .setItems(actions.toArray(new String[0]), (d, which) -> runs.get(which).run())
                .show();
    }

    private void showDetails(Models.FileItem f) {
        String where;
        if (isCategoryMode()) {
            String folder = f.dirName == null || f.dirName.isEmpty() ? "" : f.dirName + " / ";
            where = folder + (f.relPath == null || f.relPath.isEmpty() ? f.name : f.relPath);
        } else {
            where = sub.isEmpty() ? f.name : (sub + "/" + f.name);
        }
        StringBuilder msg = new StringBuilder();
        msg.append("类型：").append(Fmt.kind(f.kind)).append(f.ext.isEmpty() ? "" : "（." + f.ext + "）")
                .append("\n大小：").append(Fmt.size(f.size))
                .append("\n修改时间：").append(Fmt.date(f.mtime))
                .append("\n位置：").append(where);
        if (!f.cats.isEmpty()) {
            msg.append("\n分类：");
            for (int i = 0; i < f.cats.size(); i++) {
                if (i > 0) msg.append("、");
                msg.append(f.cats.get(i).name);
            }
        }
        if (Fmt.isVideo(f.kind)) {
            msg.append("\n\n可以直接在线播放（支持拖进度条）");
        } else if (Fmt.isAudio(f.kind)) {
            msg.append("\n\n可以直接在线听（支持拖进度条）");
        } else if (Fmt.isDoc(f.ext)) {
            msg.append("\n\n可以直接在线预览（内容由电脑端解析）");
        }
        new AlertDialog.Builder(this)
                .setTitle(f.name)
                .setMessage(msg.toString())
                .setPositiveButton("下载到手机", (d, w) -> startDownload(f))
                .setNegativeButton("取消", null)
                .show();
    }

    private void startDownload(Models.FileItem f) {
        BusyDialog busy = new BusyDialog(this, "下载到手机");
        busy.set("正在连接…", -1);
        busy.show();
        Downloader.download(this, f, busy, new Downloader.Callback() {
            @Override
            public void ok(String where) {
                busy.dismiss();
                toast("已保存到 " + where);
            }

            @Override
            public void fail(String msg) {
                busy.dismiss();
                toast("下载失败：" + msg);
            }
        });
    }

    // ---------- 分类 ----------

    /** 弹出分类多选：勾上的就是「这个文件所属的分类」，一次设定（mode=set）。 */
    private void pickCategories(final Models.FileItem f) {
        progress.setVisibility(View.VISIBLE);
        io.execute(() -> {
            try {
                final List<Models.Cat> cats = Models.parseCats(Api.cats());
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    if (cats.isEmpty()) {
                        new AlertDialog.Builder(this)
                                .setTitle("还没有分类")
                                .setMessage("先建一个分类，比如「旅行」「证件」「工作」，再回来把文件放进去。")
                                .setPositiveButton("去建分类", (d, w) -> startActivity(new Intent(this, CategoryActivity.class)))
                                .setNegativeButton("取消", null)
                                .show();
                        return;
                    }
                    showCatPicker(f, cats);
                });
            } catch (Exception e) {
                final String msg = e.getMessage() == null ? "读不到分类" : e.getMessage();
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast(msg);
                });
            }
        });
    }

    private void showCatPicker(final Models.FileItem f, final List<Models.Cat> cats) {
        // 只有两级：一级分类按顺序排，子分类紧跟在后面并缩进显示
        final List<Models.Cat> ordered = new ArrayList<>();
        for (Models.Cat c : cats) if (c.isTop()) ordered.add(c);
        for (Models.Cat top : new ArrayList<>(ordered)) {
            for (Models.Cat c : cats) if (c.parentId == top.id) ordered.add(c);
        }
        final String[] names = new String[ordered.size()];
        final boolean[] checked = new boolean[ordered.size()];
        for (int i = 0; i < ordered.size(); i++) {
            Models.Cat c = ordered.get(i);
            names[i] = c.isTop() ? c.name : "　└ " + c.name;
            checked[i] = f.inCat(c.id);
        }
        new AlertDialog.Builder(this)
                .setTitle("把「" + f.name + "」放进分类")
                .setMultiChoiceItems(names, checked, (d, which, isChecked) -> checked[which] = isChecked)
                .setPositiveButton("保存", (d, w) -> {
                    List<Long> ids = new ArrayList<>();
                    for (int i = 0; i < ordered.size(); i++) if (checked[i]) ids.add(ordered.get(i).id);
                    saveCategories(f, ids);
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void saveCategories(final Models.FileItem f, final List<Long> catIds) {
        progress.setVisibility(View.VISIBLE);
        io.execute(() -> {
            try {
                List<Long> files = new ArrayList<>();
                files.add(f.id);
                Api.assignCats(files, catIds, catIds.isEmpty() ? "clear" : "set");
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast(catIds.isEmpty() ? "已移出全部分类" : "分类已更新");
                    loadFiles(1, false);
                });
            } catch (Exception e) {
                final String msg = e.getMessage() == null ? "归类失败" : e.getMessage();
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast(msg);
                });
            }
        });
    }

    private void removeFromCategory(final Models.FileItem f) {
        String tip = "category".equals(scope)
                ? "只是不再属于这个分类（含它下面的子分类），电脑上的文件不会动。"
                : "只是把这些文件从分类里拿出来，电脑上的文件不会动。";
        new AlertDialog.Builder(this)
                .setTitle("移出「" + catName + "」？")
                .setMessage(tip)
                .setPositiveButton("移出", (d, w) -> {
                    progress.setVisibility(View.VISIBLE);
                    io.execute(() -> {
                        try {
                            // 文件可能挂在子分类上：把「这个分类 + 它的子分类」里属于它的那几个一起摘掉，
                            // 否则从一级分类里移出之后，文件还会因为子分类归属而留在列表里。
                            List<Long> targets = new ArrayList<>();
                            if ("category".equals(scope)) {
                                List<Models.Cat> cats = Models.parseCats(Api.cats());
                                for (Models.Cat c : f.cats) {
                                    if (c.id == catId || parentOf(cats, c.id) == catId) targets.add(c.id);
                                }
                            } else {
                                for (Models.Cat c : f.cats) targets.add(c.id);
                            }
                            if (targets.isEmpty()) {
                                ui.post(() -> {
                                    progress.setVisibility(View.GONE);
                                    toast("这个文件本来就不在这个分类里");
                                });
                                return;
                            }
                            List<Long> files = new ArrayList<>();
                            files.add(f.id);
                            Api.assignCats(files, targets, "remove");
                            ui.post(() -> {
                                progress.setVisibility(View.GONE);
                                toast("已移出");
                                loadFiles(1, false);
                            });
                        } catch (Exception e) {
                            final String msg = e.getMessage() == null ? "移出失败" : e.getMessage();
                            ui.post(() -> {
                                progress.setVisibility(View.GONE);
                                toast(msg);
                            });
                        }
                    });
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private long parentOf(List<Models.Cat> cats, long id) {
        for (Models.Cat c : cats) if (c.id == id) return c.parentId;
        return -1;
    }

    // ---------- 上传（分片续传） ----------

    private void uploadAll(List<Uri> uris) {
        final BusyDialog busy = new BusyDialog(this, "上传到电脑");
        busy.set("准备上传 " + uris.size() + " 个文件…", -1);
        busy.show();
        final String targetSub = sub;
        io.execute(() -> {
            int okCount = 0;
            int skipCount = 0;
            StringBuilder errs = new StringBuilder();
            for (int i = 0; i < uris.size(); i++) {
                Uri u = uris.get(i);
                String name = queryName(u);
                long size = querySize(u);
                final int idx = i + 1;
                final int totalN = uris.size();
                try {
                    Api.Progress cb = new Api.Progress() {
                        @Override
                        public void onProgress(int p) {
                            int overall = (idx - 1) * 100 / totalN + p / totalN;
                            ui.post(() -> busy.set("正在上传 " + idx + "/" + totalN + " · " + name
                                    + "\n" + p + "%（断点续传，断了也能接着传）", overall));
                        }

                        @Override
                        public void onResume(long done, long t) {
                            int pct = t <= 0 ? 0 : (int) (done * 100 / t);
                            ui.post(() -> busy.set("正在上传 " + idx + "/" + totalN + " · " + name
                                    + "\n上次已经传到 " + pct + "%，从这儿继续", pct));
                        }
                    };
                    JSONObject r;
                    if (size > 0) {
                        r = Api.uploadResumable(this, u, name, size, dirId, targetSub, cb);
                    } else {
                        r = Api.upload(this, u, name, size, dirId, targetSub, cb);
                    }
                    okCount += r.optInt("count", 0);
                    if (r.optBoolean("skipped", false) || r.optJSONArray("skipped") != null) {
                        skipCount += r.optBoolean("skipped", false) ? 1 : r.optJSONArray("skipped").length();
                    }
                } catch (Exception e) {
                    errs.append(name).append("：").append(e.getMessage()).append("\n");
                }
            }
            final int fok = okCount;
            final int fskip = skipCount;
            final String fe = errs.toString().trim();
            ui.post(() -> {
                busy.dismiss();
                StringBuilder sb = new StringBuilder();
                sb.append("已上传 ").append(fok).append(" 个");
                if (fskip > 0) sb.append("，").append(fskip).append(" 个内容重复已跳过");
                if (!fe.isEmpty()) sb.append("\n失败：\n").append(fe);
                new AlertDialog.Builder(this)
                        .setTitle("上传完成")
                        .setMessage(sb.toString())
                        .setPositiveButton("好", (d, w) -> reload())
                        .setCancelable(false)
                        .show();
            });
        });
    }

    private String queryName(Uri uri) {
        String name = null;
        try (Cursor c = getContentResolver().query(uri, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst()) name = c.getString(0);
        } catch (Exception ignored) {
        }
        if (name == null || name.isEmpty()) name = "手机文件";
        return name;
    }

    private long querySize(Uri uri) {
        try (Cursor c = getContentResolver().query(uri, new String[]{OpenableColumns.SIZE}, null, null, null)) {
            if (c != null && c.moveToFirst() && !c.isNull(0)) return c.getLong(0);
        } catch (Exception ignored) {
        }
        return 0;
    }

    private void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}