package com.ofy.mobile;

import android.os.Handler;
import android.os.Looper;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * 手机端上下线心跳统一管理：
 *   - App 在前台且已连接：每 15 秒发一次 poll 心跳；
 *   - App 最小化 / 切到其它 App / 息屏（整个 App 进入后台）：立刻发一次 exit 心跳并停止轮询，
 *     电脑端马上显示离线，后台期间不会再发 poll 把状态变回在线；
 *   - 再次回到 App 前台：立刻发一次 start 心跳并恢复每 15 秒轮询，电脑端重新显示在线；
 *   - 退出 App（finish）：同样发 exit 心跳，尽量等最多 1.7 秒把它送出去。
 */
public final class HeartbeatManager {

    private static final long INTERVAL_MS = 15000;
    private static final Handler ui = new Handler(Looper.getMainLooper());
    private static final ExecutorService io = Executors.newSingleThreadExecutor();

    private static boolean enabled = false;       // 已连上电脑（有可用会话令牌）
    private static boolean foreground = true;     // 整个 App 是否在前台
    private static boolean polling = false;       // 定时 poll 是否已排队
    private static boolean offlineAnnounced = false; // 本次进入后台是否已经发过 exit
    // 所有心跳请求串行发送：保证切到后台时 exit 心跳一定排在正在发/排队中的 poll 之后，
    // 不会出现「先发 exit 离线、后到的 poll 又把电脑端刷回在线」的乱序。
    private static final Object sendLock = new Object();

    private HeartbeatManager() {
    }

    private static final Runnable tick = new Runnable() {
        @Override
        public void run() {
            polling = false;
            if (!enabled || !foreground) return;
            sendAsync("poll");
            polling = true;
            ui.postDelayed(this, INTERVAL_MS);
        }
    };

    /** 连上电脑后调用：开启定时心跳（前台时）；若已经退到后台则直接补发离线心跳。 */
    public static void enable() {
        enabled = true;
        offlineAnnounced = false;
        if (foreground) {
            startPolling();
        } else {
            offlineAnnounced = true;
            sendExitAsync();
        }
    }

    /** 断开连接 / 连接失败后调用：停止定时心跳，不再向电脑端发心跳。 */
    public static void disable() {
        enabled = false;
        offlineAnnounced = false;
        stopPolling();
    }

    /** 整个 App 回到前台（启动进入 / 从后台恢复）：立即发 start 心跳并恢复定时轮询。 */
    public static void onAppForeground() {
        foreground = true;
        if (!enabled) return;
        offlineAnnounced = false;
        sendAsync("start");
        startPolling();
    }

    /** 整个 App 进入后台（最小化 / 切到其它 App / 息屏）：立即发 exit 心跳并停止定时轮询。 */
    public static void onAppBackground(boolean finishing) {
        foreground = false;
        stopPolling();
        if (!enabled || offlineAnnounced) return;
        offlineAnnounced = true;
        if (finishing) {
            sendExitAndWait(1700);
        } else {
            sendExitAsync();
        }
    }

    private static void startPolling() {
        if (!enabled || !foreground || polling) return;
        polling = true;
        ui.removeCallbacks(tick);
        ui.postDelayed(tick, INTERVAL_MS);
    }

    private static void stopPolling() {
        polling = false;
        ui.removeCallbacks(tick);
    }

    private static void sendAsync(final String event) {
        io.execute(new Runnable() {
            @Override
            public void run() {
                synchronized (sendLock) {
                    // 已经切到后台 / 已断开：排队中的 start/poll 直接作废，避免把刚发的离线状态又刷回在线
                    if (!enabled || !foreground) return;
                    try {
                        Api.heartbeat(event);
                    } catch (Exception ignored) {
                        // 网络抖动或已断开：等下一轮心跳 / 电脑端 45 秒超时自动判离线
                    }
                }
            }
        });
    }

    private static void sendExitAsync() {
        new Thread(new Runnable() {
            @Override
            public void run() {
                sendExitLocked();
            }
        }).start();
    }

    private static void sendExitAndWait(long maxMs) {
        Thread bye = new Thread(new Runnable() {
            @Override
            public void run() {
                sendExitLocked();
            }
        });
        bye.start();
        try {
            bye.join(maxMs);
        } catch (InterruptedException ignored) {
        }
    }

    private static void sendExitLocked() {
        synchronized (sendLock) {
            try {
                Api.heartbeatExit();
            } catch (Exception ignored) {
                // 电脑端没开 / 网络不通：还有电脑端 45 秒无心跳自动判离线的兜底
            }
        }
    }
}