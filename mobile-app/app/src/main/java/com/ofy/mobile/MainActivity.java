package com.ofy.mobile;

import android.content.Intent;
import android.content.pm.PackageInfo;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.TextUtils;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.widget.EditText;
import android.widget.TextView;
import android.widget.Toast;

import androidx.appcompat.app.AlertDialog;
import androidx.appcompat.app.AppCompatActivity;
import androidx.appcompat.widget.Toolbar;
import androidx.core.view.GravityCompat;
import androidx.drawerlayout.widget.DrawerLayout;
import androidx.recyclerview.widget.LinearLayoutManager;
import androidx.recyclerview.widget.RecyclerView;

import org.json.JSONObject;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * 首页：已连接时只展示电脑上的文件夹；未连接时展示引导和「连接电脑」按钮。
 * 连接相关的内容都在右侧抽屉里：未连接时是「连接电脑」表单（地址 + 配对码 + 连接按钮），
 * 已连接后只展示连接信息（电脑地址 / 连接时间 / 有效期至 / 剩余时间）和「断开连接」按钮，
 * 不再显示输入框和连接按钮。
 */
public class MainActivity extends AppCompatActivity {

    private EditText hostIn;
    private EditText pairIn;
    private TextView connectMsg;
    private TextView emptyText;
    private TextView drawerTitle;
    private TextView connHost;
    private TextView connTime;
    private TextView connExpiry;
    private TextView connRemain;
    private View emptyView;
    private View progress;
    private RecyclerView dirList;
    private Toolbar toolbar;
    private View entryRow;
    private View formBox;
    private View infoBox;
    private View connectEntryBtn;
    private DrawerLayout drawer;

    private DirAdapter adapter;
    private final ExecutorService io = Executors.newSingleThreadExecutor();
    private final Handler ui = new Handler(Looper.getMainLooper());
    private boolean connected;

    // 心跳统一由 HeartbeatManager 管：连上后每 15 秒轮询；App 进入后台（最小化/切走/息屏）立即发 exit 离线，
    // 再次回到前台立即发 start 上线并恢复轮询；启动 App 连上电脑时在 runConnect 里立即发一次 start。

    // 当前连接信息（来自电脑端 /m/session）：电脑地址、本次连接时间、有效期截止时间（unix 秒）与电脑时钟偏差
    private String connHostText = "";
    private long connPairedAt = 0;
    private long connExpiresAt = 0;
    private long connSkewSec = 0;
    private boolean remainTicking = false;
    private final Runnable remainTick = new Runnable() {
        @Override
        public void run() {
            remainTicking = false;
            if (!connected) return;
            updateRemain();
            remainTicking = true;
            ui.postDelayed(this, 30000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);

        toolbar = findViewById(R.id.toolbar);
        setSupportActionBar(toolbar);

        hostIn = findViewById(R.id.host);
        pairIn = findViewById(R.id.pair);
        connectMsg = findViewById(R.id.connectMsg);
        emptyText = findViewById(R.id.emptyText);
        emptyView = findViewById(R.id.emptyView);
        progress = findViewById(R.id.progress);
        dirList = findViewById(R.id.dirList);
        entryRow = findViewById(R.id.entryRow);
        formBox = findViewById(R.id.formBox);
        infoBox = findViewById(R.id.infoBox);
        connectEntryBtn = findViewById(R.id.connectEntryBtn);
        drawer = findViewById(R.id.drawerLayout);
        drawerTitle = findViewById(R.id.drawerTitle);
        connHost = findViewById(R.id.connHost);
        connTime = findViewById(R.id.connTime);
        connExpiry = findViewById(R.id.connExpiry);
        connRemain = findViewById(R.id.connRemain);

        drawer.addDrawerListener(new DrawerLayout.SimpleDrawerListener() {
            @Override
            public void onDrawerOpened(View drawerView) {
                renderConnDrawer();
                startRemainTick();
            }

            @Override
            public void onDrawerClosed(View drawerView) {
                stopRemainTick();
            }
        });

        findViewById(R.id.drawerClose).setOnClickListener(v -> drawer.closeDrawer(GravityCompat.END));
        findViewById(R.id.catBtn).setOnClickListener(v -> openCategories());
        connectEntryBtn.setOnClickListener(v -> openConnDrawer());
        findViewById(R.id.connectBtn).setOnClickListener(v -> connect(false));
        findViewById(R.id.disconnectBtn).setOnClickListener(v -> confirmDisconnect());

        adapter = new DirAdapter(d -> {
            Intent i = new Intent(this, BrowserActivity.class);
            i.putExtra("dirId", d.id);
            i.putExtra("dirName", d.name);
            startActivity(i);
        });
        dirList.setLayoutManager(new LinearLayoutManager(this));
        dirList.setAdapter(adapter);

        emptyText.setText("还没有连上电脑\n在电脑上打开「只为你管理」→ 窗口菜单「手机 APP」\n点下方「连接电脑」，填地址和 6 位数字配对码");
        connectEntryBtn.setVisibility(View.VISIBLE);
        showEmpty(true);

        String host = Prefs.host(this);
        String token = Prefs.token(this);
        if (!host.isEmpty()) {
            hostIn.setText(host);
            pairIn.setText("");
            if (!token.isEmpty()) {
                runConnect(host, "", token, true);
            } else {
                // 旧版本只存过旧配对码：请用户输入电脑上新的 6 位数字配对码
                emptyText.setText("已连接过电脑，但新版需要重新配对\n在电脑上打开「只为你管理」→ 窗口菜单「手机 APP」\n点下方「连接电脑」，填地址和 6 位数字配对码");
                connectEntryBtn.setVisibility(View.VISIBLE);
                showEmpty(true);
                drawer.post(this::openConnDrawer);
            }
        }
    }

    @Override
    public boolean onCreateOptionsMenu(Menu menu) {
        getMenuInflater().inflate(R.menu.main_menu, menu);
        return true;
    }

    @Override
    public boolean onPrepareOptionsMenu(Menu menu) {
        MenuItem item = menu.findItem(R.id.action_connect);
        if (item != null) item.setTitle(connected ? "连接信息" : "连接设置");
        return super.onPrepareOptionsMenu(menu);
    }

    @Override
    public boolean onOptionsItemSelected(MenuItem item) {
        if (item.getItemId() == R.id.action_refresh) {
            if (connected) connect(true);
            else connect(false);
            return true;
        }
        if (item.getItemId() == R.id.action_categories) {
            openCategories();
            return true;
        }
        if (item.getItemId() == R.id.action_connect) {
            openConnDrawer();
            return true;
        }
        if (item.getItemId() == R.id.action_version) {
            showVersionDialog();
            return true;
        }
        return super.onOptionsItemSelected(item);
    }

    // 导航菜单「版本信息」：显示当前安卓客户端版本号
    private void showVersionDialog() {
        String ver = "";
        try {
            PackageInfo pi = getPackageManager().getPackageInfo(getPackageName(), 0);
            ver = pi.versionName == null ? "" : pi.versionName;
        } catch (Exception ignored) { }
        if (ver.isEmpty()) ver = "未知";
        new AlertDialog.Builder(this)
            .setTitle("版本信息")
            .setMessage("只为你管理 · 手机版\n版本号：" + ver)
            .setPositiveButton("知道了", null)
            .show();
    }

    private String normalizeHost(String raw) {
        String h = raw.trim();
        if (h.startsWith("http://")) h = h.substring(7);
        if (h.startsWith("https://")) h = h.substring(8);
        while (h.endsWith("/")) h = h.substring(0, h.length() - 1);
        // 只填了 IP 就补默认端口（和电脑端一致）
        if (!h.contains(":")) h = h + ":18980";
        return h;
    }

    private void connect(boolean silent) {
        String raw = hostIn.getText().toString();
        String pair = pairIn.getText().toString().trim();
        if (TextUtils.isEmpty(raw)) {
            openConnDrawer();
            toast("先填电脑地址，比如 192.168.1.8:18980");
            return;
        }
        final String host = normalizeHost(raw);
        if (TextUtils.isEmpty(pair)) {
            // 没填配对码：已经配对过就直接用保存的令牌重连
            String savedToken = Prefs.token(this);
            if (!savedToken.isEmpty()) {
                runConnect(host, "", savedToken, silent);
                return;
            }
            openConnDrawer();
            toast("还要填电脑上显示的 6 位数字配对码");
            return;
        }
        if (!pair.matches("\\d{6}")) {
            openConnDrawer();
            toast("配对码是 6 位数字，请看电脑上显示的最新配对码");
            return;
        }
        runConnect(host, pair, "", silent);
    }

    // 有 6 位配对码就走 /m/pair 配对，拿到会话令牌后之后的请求都带令牌；
    // 已配对过则直接用保存的令牌重连，再向电脑端查一次当前会话（连接时间 / 有效期）。
    private void runConnect(String host, String pair, String token, boolean silent) {
        progress.setVisibility(View.VISIBLE);
        if (!silent) connectMsg.setVisibility(View.GONE);
        io.execute(() -> {
            try {
                Api.configure(host, pair, token);
                Api.ping();
                String useToken = token;
                long expiresAt = 0;
                long nowSec = System.currentTimeMillis() / 1000;
                if (!pair.isEmpty()) {
                    JSONObject paired = Api.pairDevice(this, pair);
                    useToken = paired.optString("token", "");
                    if (TextUtils.isEmpty(useToken)) throw new Api.ApiException("电脑端没有返回配对令牌");
                    expiresAt = paired.optLong("expiresAt", 0);
                    Api.configure(host, "", useToken);
                }
                // 启动 App / 重新连上电脑：在拉文件夹之前先立即发一次 start 心跳，尽量早告诉电脑端「我上线了」
                try {
                    Api.heartbeat("start");
                } catch (Exception ignored) {
                    // 心跳失败不挡连目录；下面 onConnected 后的定时心跳会继续补
                }
                JSONObject d = Api.dirs();
                List<Models.Dir> dirs = Models.parseDirs(d);
                long pairedAt = 0;
                long skew = 0;
                try {
                    JSONObject s = Api.session();
                    pairedAt = s.optLong("pairedAt", 0);
                    long ex = s.optLong("expiresAt", 0);
                    if (ex > 0) expiresAt = ex;
                    long st = s.optLong("serverTime", 0);
                    if (st > 0) skew = st - nowSec;
                } catch (Exception ignored) {
                    // 电脑端较旧没有 /m/session：连接时间按本机当前时间显示，有效期退回配对响应里的值
                }
                if (pairedAt <= 0) pairedAt = nowSec;
                final long fPairedAt = pairedAt, fExpiresAt = expiresAt, fSkew = skew;
                final String finalToken = useToken;
                ui.post(() -> onConnected(host, finalToken, dirs, fPairedAt, fExpiresAt, fSkew));
            } catch (Exception e) {
                String msg = e.getMessage() == null ? "连不上" : e.getMessage();
                ui.post(() -> onFailed(msg));
            }
        });
    }

    private void onConnected(String host, String token, List<Models.Dir> dirs, long pairedAt, long expiresAt, long skew) {
        progress.setVisibility(View.GONE);
        connected = true;
        // 启动时的 start 心跳已在 runConnect 连上后立刻发过；这里让心跳管理器开启每 15 秒一次的定时轮询
        HeartbeatManager.enable();
        connHostText = host;
        connPairedAt = pairedAt;
        connExpiresAt = expiresAt;
        connSkewSec = skew;
        Prefs.save(this, host, token);
        pairIn.setText("");
        connectMsg.setVisibility(View.GONE);
        if (drawer.isDrawerOpen(GravityCompat.END)) drawer.closeDrawer(GravityCompat.END);
        toolbar.setSubtitle("已连接 " + host);
        adapter.submit(dirs);
        entryRow.setVisibility(View.VISIBLE);
        connectEntryBtn.setVisibility(View.GONE);
        if (dirs.isEmpty()) {
            emptyText.setText("这台电脑上还没有管理任何文件夹\n在电脑上加一个目录后再刷新");
            showEmpty(true);
        } else {
            showEmpty(false);
        }
        renderConnDrawer();
        invalidateOptionsMenu();
    }

    private void onFailed(String msg) {
        progress.setVisibility(View.GONE);
        connected = false;
        HeartbeatManager.disable();
        toolbar.setSubtitle(getString(R.string.tagline));
        entryRow.setVisibility(View.GONE);
        adapter.submit(null);
        connectMsg.setText(msg);
        connectMsg.setTextColor(getColor(R.color.danger));
        connectMsg.setVisibility(View.VISIBLE);
        emptyText.setText("连不上电脑\n确认电脑端已点「开启手机 App 连接」，手机和电脑在同一个 Wi-Fi\n点下方「连接电脑」可修改地址和配对码");
        showEmpty(true);
        connectEntryBtn.setVisibility(View.VISIBLE);
        renderConnDrawer();
        invalidateOptionsMenu();
        // 连接失败时直接把抽屉弹出来，让用户看到原因并改地址 / 配对码
        drawer.post(() -> drawer.openDrawer(GravityCompat.END));
    }

    /* ---------------- 连接抽屉 ---------------- */

    private void openConnDrawer() {
        renderConnDrawer();
        drawer.openDrawer(GravityCompat.END);
    }

    /** 已连接：只展示连接信息面板；未连接：只展示连接表单。 */
    private void renderConnDrawer() {
        if (connected) {
            drawerTitle.setText("连接信息");
            formBox.setVisibility(View.GONE);
            infoBox.setVisibility(View.VISIBLE);
            connHost.setText(TextUtils.isEmpty(connHostText) ? "—" : connHostText);
            connTime.setText(connPairedAt > 0 ? fmtDateTime(connPairedAt) : "—");
            connExpiry.setText(connExpiresAt > 0 ? fmtDateTime(connExpiresAt) : "—");
            updateRemain();
        } else {
            drawerTitle.setText("连接电脑");
            infoBox.setVisibility(View.GONE);
            formBox.setVisibility(View.VISIBLE);
        }
    }

    private void updateRemain() {
        if (!connected) return;
        if (connExpiresAt <= 0) {
            connRemain.setText("—");
            connRemain.setTextColor(getColor(R.color.text));
            return;
        }
        long now = System.currentTimeMillis() / 1000 + connSkewSec;
        long left = connExpiresAt - now;
        connRemain.setText(fmtRemain(left));
        connRemain.setTextColor(getColor(left > 0 ? R.color.text : R.color.danger));
    }

    private void startRemainTick() {
        if (!connected || remainTicking) return;
        remainTicking = true;
        ui.postDelayed(remainTick, 30000);
    }

    private void stopRemainTick() {
        remainTicking = false;
        ui.removeCallbacks(remainTick);
    }

    /** 断开连接前的二次确认。 */
    private void confirmDisconnect() {
        new AlertDialog.Builder(this)
            .setTitle("断开连接")
            .setMessage("断开后这台手机会退出连接，电脑端也会把这台设备标记为已断开；下次需要输入电脑上新的 6 位数字配对码重新连接。")
            .setNegativeButton("取消", null)
            .setPositiveButton("断开连接", (d, w) -> doDisconnect())
            .show();
    }

    /** 通知电脑端吊销本机令牌（连不上也照样清本机），然后回到未连接状态。 */
    private void doDisconnect() {
        if (drawer.isDrawerOpen(GravityCompat.END)) drawer.closeDrawer(GravityCompat.END);
        progress.setVisibility(View.VISIBLE);
        io.execute(() -> {
            try {
                Api.logout();
            } catch (Exception ignored) {
                // 电脑端没开或已断开：本地照样退出
            }
            ui.post(() -> {
                Prefs.clear(this);
                Api.reset();
                connected = false;
                HeartbeatManager.disable();
                connHostText = "";
                connPairedAt = 0;
                connExpiresAt = 0;
                connSkewSec = 0;
                stopRemainTick();
                pairIn.setText("");
                connectMsg.setVisibility(View.GONE);
                toolbar.setSubtitle(getString(R.string.tagline));
                adapter.submit(null);
                entryRow.setVisibility(View.GONE);
                emptyText.setText("已断开连接\n点下方「连接电脑」，填地址和 6 位数字配对码可重新连接");
                showEmpty(true);
                connectEntryBtn.setVisibility(View.VISIBLE);
                progress.setVisibility(View.GONE);
                renderConnDrawer();
                invalidateOptionsMenu();
                toast("已断开连接");
            });
        });
    }

    /* ---------------- 心跳 ---------------- */
    // 心跳的发送时机（启动 start / 每 15 秒 poll / 最小化或退出 exit / 回到前台 start）统一在 HeartbeatManager 里处理，
    // 由 OfyApp 监听整个 App 的前后台切换来驱动。

    @Override
    protected void onDestroy() {
        stopRemainTick();
        super.onDestroy();
    }

    private String fmtDateTime(long ts) {
        if (ts <= 0) return "—";
        return new SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.CHINA).format(new Date(ts * 1000));
    }

    private String fmtRemain(long sec) {
        if (sec <= 0) return "已过期";
        long d = sec / 86400;
        long h = (sec % 86400) / 3600;
        long m = (sec % 3600) / 60;
        if (d > 0) return d + " 天 " + h + " 小时 " + m + " 分钟";
        if (h > 0) return h + " 小时 " + m + " 分钟";
        return Math.max(1, m) + " 分钟";
    }

    /** 分类在手机上是独立一页：既能当检索入口，也是管理分类的地方。 */
    private void openCategories() {
        if (!connected) {
            toast("先连上电脑");
            return;
        }
        startActivity(new Intent(this, CategoryActivity.class));
    }

    private void showEmpty(boolean show) {
        emptyView.setVisibility(show ? View.VISIBLE : View.GONE);
        dirList.setVisibility(show ? View.GONE : View.VISIBLE);
    }

    private void toast(String s) {
        Toast.makeText(this, s, Toast.LENGTH_SHORT).show();
    }
}