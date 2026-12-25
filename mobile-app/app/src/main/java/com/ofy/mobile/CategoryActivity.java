package com.ofy.mobile;

import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.widget.TextView;
import android.widget.Toast;

import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;
import androidx.appcompat.widget.Toolbar;
import androidx.recyclerview.widget.LinearLayoutManager;
import androidx.recyclerview.widget.RecyclerView;

import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * 分类：电脑端只有两级（一级分类 → 子分类），这里照同样的结构展示。
 * 点一个分类就能看到里面所有文件（一级分类会把子分类的也带出来），长按分类可以改名/删除/加子分类。
 */
public class CategoryActivity extends AppCompatActivity {

    private CatAdapter adapter;
    private RecyclerView list;
    private View emptyView;
    private View progress;

    private final List<CatAdapter.Row> rows = new ArrayList<>();
    private final ExecutorService io = Executors.newSingleThreadExecutor();
    private final Handler ui = new Handler(Looper.getMainLooper());

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_category);

        Toolbar toolbar = findViewById(R.id.toolbar);
        toolbar.setTitle("分类");
        setSupportActionBar(toolbar);
        toolbar.setNavigationOnClickListener(v -> finish());

        list = findViewById(R.id.catList);
        emptyView = findViewById(R.id.emptyView);
        progress = findViewById(R.id.progress);

        adapter = new CatAdapter(new CatAdapter.Listener() {
            @Override
            public void onClick(Models.Cat c) {
                openCategory(c);
            }

            @Override
            public void onLongClick(Models.Cat c) {
                showCatActions(c);
            }
        });
        list.setLayoutManager(new LinearLayoutManager(this));
        list.setAdapter(adapter);

        findViewById(R.id.newCatFab).setOnClickListener(v -> promptCreate(0, "新建分类"));
    }

    @Override
    protected void onResume() {
        super.onResume();
        load();
    }

    @Override
    public boolean onCreateOptionsMenu(Menu menu) {
        getMenuInflater().inflate(R.menu.category_menu, menu);
        return true;
    }

    @Override
    public boolean onOptionsItemSelected(MenuItem item) {
        if (item.getItemId() == R.id.action_new_cat) {
            promptCreate(0, "新建分类");
            return true;
        }
        if (item.getItemId() == R.id.action_uncategorized) {
            openUncategorized();
            return true;
        }
        return super.onOptionsItemSelected(item);
    }

    // ---------- 数据 ----------

    private void load() {
        progress.setVisibility(View.VISIBLE);
        io.execute(() -> {
            try {
                final List<Models.Cat> cats = Models.parseCats(Api.cats());
                ui.post(() -> render(cats));
            } catch (Exception e) {
                final String msg = e.getMessage() == null ? "读不到分类" : e.getMessage();
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast(msg);
                });
            }
        });
    }

    private void render(List<Models.Cat> cats) {
        progress.setVisibility(View.GONE);
        // 一级分类按 id 排（和电脑端顺序一致），子分类紧跟在它下面
        List<CatAdapter.Row> out = new ArrayList<>();
        List<Models.Cat> tops = new ArrayList<>();
        for (Models.Cat c : cats) if (c.isTop()) tops.add(c);
        for (Models.Cat top : tops) {
            out.add(new CatAdapter.Row(top, 0));
            for (Models.Cat c : cats) {
                if (c.parentId == top.id) out.add(new CatAdapter.Row(c, 1));
            }
        }
        rows.clear();
        rows.addAll(out);
        adapter.submit(out);
        emptyView.setVisibility(out.isEmpty() ? View.VISIBLE : View.GONE);
        list.setVisibility(out.isEmpty() ? View.GONE : View.VISIBLE);
        TextView t = findViewById(R.id.emptyText);
        t.setText("还没有分类\n点右下角「新建分类」，比如「旅行」「证件」「工作」\n建好以后长按文件夹里的文件就能放进来");
    }

    private void openCategory(Models.Cat c) {
        android.content.Intent i = new android.content.Intent(this, BrowserActivity.class);
        i.putExtra("scope", "category");
        i.putExtra("catId", c.id);
        i.putExtra("catName", c.name);
        startActivity(i);
    }

    private void openUncategorized() {
        android.content.Intent i = new android.content.Intent(this, BrowserActivity.class);
        i.putExtra("scope", "uncategorized");
        i.putExtra("catName", "未归类");
        startActivity(i);
    }

    // ---------- 增删改 ----------

    private void promptCreate(final long parentId, String title) {
        final android.widget.EditText input = new android.widget.EditText(this);
        input.setHint("分类名字，比如「旅行」");
        input.setSingleLine(true);
        new AlertDialog.Builder(this)
                .setTitle(title)
                .setView(input)
                .setPositiveButton("建好", (d, w) -> {
                    String name = input.getText().toString().trim();
                    if (name.isEmpty()) {
                        toast("名字不能空着");
                        return;
                    }
                    doCreate(name, parentId);
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void doCreate(final String name, final long parentId) {
        progress.setVisibility(View.VISIBLE);
        io.execute(() -> {
            try {
                Api.createCat(name, parentId);
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast("已建好「" + name + "」");
                    load();
                });
            } catch (Exception e) {
                final String msg = e.getMessage() == null ? "建分类失败" : e.getMessage();
                ui.post(() -> {
                    progress.setVisibility(View.GONE);
                    toast(msg);
                });
            }
        });
    }

    private void showCatActions(final Models.Cat c) {
        List<String> actions = new ArrayList<>();
        if (c.isTop()) actions.add("新建子分类");
        actions.add("重命名");
        actions.add("删除这个分类");
        new AlertDialog.Builder(this)
                .setTitle(c.name)
                .setItems(actions.toArray(new String[0]), (d, which) -> {
                    String a = actions.get(which);
                    if (a.equals("新建子分类")) promptCreate(c.id, "在「" + c.name + "」下新建子分类");
                    else if (a.equals("重命名")) promptRename(c);
                    else confirmDelete(c);
                })
                .show();
    }

    private void promptRename(final Models.Cat c) {
        final android.widget.EditText input = new android.widget.EditText(this);
        input.setText(c.name);
        input.setSingleLine(true);
        new AlertDialog.Builder(this)
                .setTitle("重命名分类")
                .setView(input)
                .setPositiveButton("保存", (d, w) -> {
                    String name = input.getText().toString().trim();
                    if (name.isEmpty()) {
                        toast("名字不能空着");
                        return;
                    }
                    io.execute(() -> {
                        try {
                            Api.renameCat(c.id, name);
                            ui.post(this::load);
                        } catch (Exception e) {
                            final String msg = e.getMessage() == null ? "改名失败" : e.getMessage();
                            ui.post(() -> toast(msg));
                        }
                    });
                })
                .setNegativeButton("取消", null)
                .show();
    }

    private void confirmDelete(final Models.Cat c) {
        String extra = c.isTop() ? "\n\n它下面的子分类会一起删掉。" : "";
        new AlertDialog.Builder(this)
                .setTitle("删除「" + c.name + "」？")
                .setMessage("只删分类，不会删电脑上的文件。" + extra)
                .setPositiveButton("删除", (d, w) -> io.execute(() -> {
                    try {
                        Api.deleteCat(c.id);
                        ui.post(this::load);
                    } catch (Exception e) {
                        final String msg = e.getMessage() == null ? "删除失败" : e.getMessage();
                        ui.post(() -> toast(msg));
                    }
                }))
                .setNegativeButton("取消", null)
                .show();
    }

    private void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}