package com.ofy.mobile;

import android.app.Activity;
import android.app.Application;
import android.os.Bundle;

/**
 * 应用级前后台监听：用 started activity 计数判断整个 App 是否进入后台（最小化/切到其它应用/息屏）。
 * 只有整个 App 的 Activity 全部停止（计数归零）才算「最小化」——在 App 内部从 MainActivity 打开
 * BrowserActivity / 分类页 / 查看器等不会误判为离线。
 */
public class OfyApp extends Application implements Application.ActivityLifecycleCallbacks {

    private int started = 0;

    @Override
    public void onCreate() {
        super.onCreate();
        registerActivityLifecycleCallbacks(this);
    }

    @Override
    public void onActivityStarted(Activity activity) {
        if (started == 0) {
            // App 从后台回到前台（或刚启动）：告诉电脑端我上线了
            HeartbeatManager.onAppForeground();
        }
        started++;
    }

    @Override
    public void onActivityStopped(Activity activity) {
        if (started > 0) started--;
        if (started == 0) {
            // 配置变化（如旋转屏幕）导致的重建不算最小化
            if (activity != null && activity.isChangingConfigurations()) return;
            boolean finishing = activity != null && activity.isFinishing();
            // App 进入后台（按 Home 最小化 / 切到其它 App / 息屏）：告诉电脑端我离线了
            HeartbeatManager.onAppBackground(finishing);
        }
    }

    @Override
    public void onActivityCreated(Activity activity, Bundle savedInstanceState) {
    }

    @Override
    public void onActivityResumed(Activity activity) {
    }

    @Override
    public void onActivityPaused(Activity activity) {
    }

    @Override
    public void onActivitySaveInstanceState(Activity activity, Bundle outState) {
    }

    @Override
    public void onActivityDestroyed(Activity activity) {
    }
}