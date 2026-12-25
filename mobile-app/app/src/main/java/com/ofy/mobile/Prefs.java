package com.ofy.mobile;

import android.content.Context;
import android.content.SharedPreferences;

/** 保存「连的是哪台电脑」——地址 + 配对后拿到的会话令牌。 */
public final class Prefs {
    private static final String FILE = "ofy";

    private Prefs() {
    }

    private static SharedPreferences sp(Context c) {
        return c.getApplicationContext().getSharedPreferences(FILE, Context.MODE_PRIVATE);
    }

    public static String host(Context c) {
        return sp(c).getString("host", "");
    }

    public static String token(Context c) {
        return sp(c).getString("token", "");
    }

    public static void save(Context c, String host, String token) {
        sp(c).edit().putString("host", host).putString("token", token).remove("pair").apply();
    }

    public static void clear(Context c) {
        sp(c).edit().remove("host").remove("pair").remove("token").apply();
    }
}