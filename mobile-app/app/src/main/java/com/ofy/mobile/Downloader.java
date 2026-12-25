package com.ofy.mobile;

import android.app.Activity;
import android.content.ContentResolver;
import android.content.ContentValues;
import android.net.Uri;
import android.os.Environment;
import android.provider.MediaStore;

import java.io.IOException;
import java.io.OutputStream;
import java.util.Locale;

/** 把电脑上的文件下载到手机「下载/只为你管理」目录里（Android 10+ 不需要任何权限）。 */
public final class Downloader {

    public interface Callback {
        void ok(String where);

        void fail(String msg);
    }

    private Downloader() {
    }

    public static void download(Activity act, Models.FileItem f, BusyDialog busy, Callback cb) {
        new Thread(() -> {
            ContentResolver r = act.getContentResolver();
            Uri target = null;
            try {
                ContentValues v = new ContentValues();
                v.put(MediaStore.Downloads.DISPLAY_NAME, f.name);
                v.put(MediaStore.Downloads.MIME_TYPE, mimeOf(f.ext));
                v.put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/只为你管理");
                target = r.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v);
                if (target == null) throw new IOException("手机没让写下载目录");
                try (OutputStream out = r.openOutputStream(target)) {
                    if (out == null) throw new IOException("打不开下载文件");
                    Api.download(f.id, out, p -> act.runOnUiThread(() -> {
                        if (busy != null) busy.set("正在下载 " + p + "%", p);
                    }));
                }
                final String where = "下载/只为你管理/" + f.name;
                act.runOnUiThread(() -> cb.ok(where));
            } catch (Exception e) {
                if (target != null) {
                    try {
                        r.delete(target, null, null);
                    } catch (Exception ignored) {
                    }
                }
                final String m = e.getMessage() == null ? "下载失败" : e.getMessage();
                act.runOnUiThread(() -> cb.fail(m));
            }
        }).start();
    }

    public static String mimeOf(String ext) {
        if (ext == null) return "application/octet-stream";
        switch (ext.toLowerCase(Locale.ROOT)) {
            case "jpg":
            case "jpeg":
                return "image/jpeg";
            case "png":
                return "image/png";
            case "gif":
                return "image/gif";
            case "webp":
                return "image/webp";
            case "heic":
                return "image/heic";
            case "mp4":
                return "video/mp4";
            case "mov":
                return "video/quicktime";
            case "mkv":
                return "video/x-matroska";
            case "mp3":
                return "audio/mpeg";
            case "m4a":
                return "audio/mp4";
            case "wav":
                return "audio/wav";
            case "pdf":
                return "application/pdf";
            case "txt":
                return "text/plain";
            case "zip":
                return "application/zip";
            default:
                return "application/octet-stream";
        }
    }
}