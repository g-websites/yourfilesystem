package com.ofy.mobile;

import android.app.Activity;
import android.util.TypedValue;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;

import androidx.appcompat.app.AlertDialog;

/** 一个不能取消的进度弹窗：上传/下载时显示第几个、百分之多少。 */
public class BusyDialog {

    private final AlertDialog dialog;
    private final TextView msg;
    private final ProgressBar bar;

    public BusyDialog(Activity a, String title) {
        LinearLayout box = new LinearLayout(a);
        box.setOrientation(LinearLayout.VERTICAL);
        int p = dp(a, 20);
        box.setPadding(p, p, p, dp(a, 8));

        msg = new TextView(a);
        msg.setText("准备中…");
        msg.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        box.addView(msg);

        bar = new ProgressBar(a, null, android.R.attr.progressBarStyleHorizontal);
        bar.setMax(100);
        bar.setIndeterminate(true);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(a, 6));
        lp.topMargin = dp(a, 12);
        box.addView(bar, lp);

        dialog = new AlertDialog.Builder(a)
                .setTitle(title)
                .setView(box)
                .setCancelable(false)
                .create();
    }

    private static int dp(Activity a, int v) {
        return Math.round(v * a.getResources().getDisplayMetrics().density);
    }

    public void show() {
        if (!dialog.isShowing()) dialog.show();
    }

    public void set(String text, int percent) {
        msg.setText(text);
        if (percent < 0) {
            bar.setIndeterminate(true);
        } else {
            bar.setIndeterminate(false);
            bar.setProgress(Math.max(0, Math.min(100, percent)));
        }
    }

    public void dismiss() {
        if (dialog.isShowing()) dialog.dismiss();
    }
}