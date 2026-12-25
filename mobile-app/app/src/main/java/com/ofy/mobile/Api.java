package com.ofy.mobile;

import android.content.ContentResolver;
import android.content.Context;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.Closeable;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.List;

/**
 * 和电脑端（只为你管理）的局域网接口说话。
 * 协议见电脑端 mobileapi.go / mobileupload.go / mobilemedia.go / mobilecategory.go。
 */
public final class Api {

    public static String base = "";
    public static String pair = "";
    // 配对成功后电脑端下发的会话令牌：之后所有请求都用它，配对码刷新也不影响已配对的手机
    public static String token = "";

    /** 每个分片 4 MB：Wi-Fi 断了最多重传 4 MB，不会整个视频重来。 */
    public static final int CHUNK_SIZE = 4 * 1024 * 1024;

    public interface Progress {
        void onProgress(int percent);

        /** 服务端说已经收了多少——续传时用它提示「从 x% 继续」。 */
        default void onResume(long done, long total) {
        }
    }

    private Api() {
    }

    public static class ApiException extends IOException {
        public ApiException(String msg) {
            super(msg);
        }
    }

    /** 服务端说「进度对不上」，里面带着它真实的进度，客户端照这个数续。 */
    public static class ConflictException extends ApiException {
        public final long offset;
        public final long size;

        ConflictException(String msg, long offset, long size) {
            super(msg);
            this.offset = offset;
            this.size = size;
        }
    }

    public static void configure(String baseUrl, String pairCode, String tokenValue) {
        String b = baseUrl.trim();
        while (b.endsWith("/")) b = b.substring(0, b.length() - 1);
        if (!b.startsWith("http://") && !b.startsWith("https://")) b = "http://" + b;
        base = b;
        pair = pairCode == null ? "" : pairCode.trim();
        token = tokenValue == null ? "" : tokenValue.trim();
    }

    private static boolean hasToken() {
        return token != null && !token.isEmpty();
    }

    /** 断开连接后清空本机保存的连接参数，避免还带着旧令牌去请求。 */
    public static void reset() {
        base = "";
        pair = "";
        token = "";
    }

    private static String credentialQuery() {
        return hasToken() ? ("token=" + enc(token)) : ("pair=" + enc(pair));
    }

    /** 配对接口：把电脑上显示的 6 位数字配对码发给电脑端，换回会话令牌；顺带报设备名，电脑端会记进「已连接设备」。 */
    public static JSONObject pairDevice(Context ctx, String code) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(base + "/m/pair").openConnection();
        c.setConnectTimeout(8000);
        c.setReadTimeout(15000);
        c.setRequestMethod("POST");
        c.setRequestProperty("X-Ofy-Pair", code == null ? "" : code.trim());
        c.setRequestProperty("Accept", "application/json");
        c.setRequestProperty("Content-Type", "application/json");
        c.setDoOutput(true);
        JSONObject info = new JSONObject();
        try {
            info.put("pair", code == null ? "" : code.trim());
            ContentResolver cr = ctx.getApplicationContext().getContentResolver();
            String androidId = Settings.Secure.getString(cr, Settings.Secure.ANDROID_ID);
            info.put("deviceId", androidId == null || androidId.isEmpty() ? Build.FINGERPRINT : androidId);
            String devName = null;
            try {
                devName = Settings.Global.getString(cr, Settings.Global.DEVICE_NAME);
            } catch (Throwable ignored) {
                // 个别定制系统读不到设备名，退回型号
            }
            if (devName == null || devName.trim().isEmpty()) devName = Build.MODEL;
            info.put("name", devName == null ? "Android 手机" : devName);
            info.put("model", Build.MODEL == null ? "" : Build.MODEL);
            info.put("os", "Android " + Build.VERSION.RELEASE);
        } catch (JSONException ignored) {
            // 理论上不会发生；至少把配对码带上
        }
        byte[] data = info.toString().getBytes(StandardCharsets.UTF_8);
        c.setFixedLengthStreamingMode(data.length);
        try (OutputStream o = c.getOutputStream()) {
            o.write(data);
        }
        return ok(exec(c));
    }

    public static boolean configured() {
        return base != null && !base.isEmpty();
    }

    public static String enc(String s) {
        try {
            return URLEncoder.encode(s, "UTF-8");
        } catch (Exception e) {
            return s;
        }
    }

    public static String thumbUrl(long id) {
        return base + "/m/thumb/" + id + "?" + credentialQuery();
    }

    public static String viewUrl(long id) {
        return base + "/m/view/" + id + "?" + credentialQuery();
    }

    public static String downloadUrl(long id) {
        return base + "/m/download/" + id + "?" + credentialQuery();
    }

    /** 视频流地址：服务端认 Range，能拖着进度条看。 */
    public static String mediaUrl(long id) {
        return base + "/m/media/" + id + "?" + credentialQuery();
    }

    /**
     * 文档预览内容：电脑端把 docx/xlsx/pptx 解成 HTML、md 转 HTML、
     * txt/sql 之类给纯文本，PDF 只回个 kind 让手机自己按页渲染。
     */
    public static JSONObject doc(long id) throws IOException {
        return readJson(open(withPair("/m/doc/" + id), 30000));
    }

    private static void setAuth(HttpURLConnection c) {
        if (hasToken()) c.setRequestProperty("X-Ofy-Token", token);
        else c.setRequestProperty("X-Ofy-Pair", pair);
    }

    private static HttpURLConnection open(String url, int readTimeout) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
        c.setConnectTimeout(8000);
        c.setReadTimeout(readTimeout);
        setAuth(c);
        c.setRequestProperty("Accept", "application/json");
        return c;
    }

    private static String withPair(String path) {
        return base + path + (path.contains("?") ? "&" : "?") + credentialQuery();
    }

    private static JSONObject readJson(HttpURLConnection c) throws IOException {
        Resp r = exec(c);
        return ok(r);
    }

    private static String readAll(InputStream in) throws IOException {
        if (in == null) return "";
        try (InputStream s = new BufferedInputStream(in)) {
            ByteArrayOutputStream bos = new ByteArrayOutputStream();
            byte[] buf = new byte[8192];
            int n;
            while ((n = s.read(buf)) > 0) bos.write(buf, 0, n);
            return new String(bos.toByteArray(), StandardCharsets.UTF_8);
        }
    }

    // ---------- 底层收发 ----------

    static final class Resp {
        int code;
        JSONObject body;
    }

    private static Resp exec(HttpURLConnection c) throws IOException {
        Resp r = new Resp();
        try {
            r.code = c.getResponseCode();
            InputStream in = r.code >= 400 ? c.getErrorStream() : c.getInputStream();
            String body = readAll(in);
            if (body != null && !body.isEmpty()) {
                try {
                    r.body = new JSONObject(body);
                } catch (JSONException ignored) {
                }
            }
            return r;
        } finally {
            c.disconnect();
        }
    }

    private static JSONObject ok(Resp r) throws IOException {
        if (r.code == 401) {
            if (hasToken()) throw new ApiException("连接已失效（可能已过期或被电脑端断开），请点「连接设置」输入电脑上新的 6 位配对码重新配对");
            throw new ApiException("配对码不对，请输入电脑上显示的 6 位数字配对码");
        }
        if (r.code == 409) {
            long off = r.body == null ? -1 : r.body.optLong("offset", -1);
            long size = r.body == null ? 0 : r.body.optLong("size", 0);
            String msg = r.body == null ? "" : r.body.optString("error", "");
            throw new ConflictException(msg.isEmpty() ? "进度对不上" : msg, off, size);
        }
        if (r.code >= 400) {
            String msg = r.body != null ? r.body.optString("error", "") : "";
            if (msg.isEmpty()) msg = "电脑端返回 " + r.code;
            throw new ApiException(msg);
        }
        if (r.body == null) throw new ApiException("电脑端返回的内容看不懂");
        return r.body;
    }

    private static JSONObject call(String method, String path, byte[] data, String ctype, int readTimeout)
            throws IOException {
        return callWithTimeout(method, path, data, ctype, 8000, readTimeout);
    }

    private static JSONObject callWithTimeout(String method, String path, byte[] data, String ctype,
                                              int connectTimeout, int readTimeout) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(withPair(path)).openConnection();
        c.setConnectTimeout(connectTimeout);
        c.setReadTimeout(readTimeout);
        c.setRequestMethod(method);
        setAuth(c);
        c.setRequestProperty("Accept", "application/json");
        if (data != null) {
            c.setDoOutput(true);
            c.setFixedLengthStreamingMode(data.length);
            c.setRequestProperty("Content-Type", ctype);
            try (OutputStream o = c.getOutputStream()) {
                o.write(data);
            }
        }
        return ok(exec(c));
    }

    // ---------- 目录 / 文件 ----------

    /** 探活：不需要配对码，用来确认「这个地址上是不是只为你管理」。 */
    public static JSONObject ping() throws IOException {
        return readJson(open(base + "/m/ping", 8000));
    }

    /** 心跳：event = start（App 启动/连上电脑/回到前台）、poll（定时轮询）、exit（App 退出让电脑端立刻显示离线）。 */
    public static JSONObject heartbeat(String event) throws IOException {
        String ev = event == null ? "poll" : event;
        String body = "{\"event\":\"" + ev + "\"}";
        return callWithTimeout("POST", "/m/heartbeat", body.getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 8000, 8000);
    }

    /** 退出 App 专用的 exit 心跳：超时缩短到 1.5 秒，保证退出瞬间能尽快把「已离线」告诉电脑端，不长时间卡住销毁流程。 */
    public static JSONObject heartbeatExit() throws IOException {
        String body = "{\"event\":\"exit\"}";
        return callWithTimeout("POST", "/m/heartbeat", body.getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 1500, 1500);
    }

    /** 当前会话信息：本次连接时间（pairedAt）、有效期截止（expiresAt）、电脑端当前时间（serverTime）。 */
    public static JSONObject session() throws IOException {
        return readJson(open(withPair("/m/session"), 10000));
    }

    /** 手机端主动断开连接：让电脑端吊销当前令牌并把设备标记为已断开。 */
    public static JSONObject logout() throws IOException {
        return call("POST", "/m/logout", "{}".getBytes(StandardCharsets.UTF_8), "application/json; charset=utf-8", 10000);
    }

    public static JSONObject dirs() throws IOException {
        return readJson(open(withPair("/m/dirs"), 15000));
    }

    public static JSONObject subDirs(long dirId, String sub) throws IOException {
        return readJson(open(withPair("/m/subdirs?dirId=" + dirId + "&sub=" + enc(sub)), 15000));
    }

    public static JSONObject files(long dirId, String sub, int page, int size, String keyword, String sort) throws IOException {
        StringBuilder u = new StringBuilder("/m/files?dirId=").append(dirId)
                .append("&sub=").append(enc(sub))
                .append("&page=").append(page)
                .append("&size=").append(size)
                .append("&sort=").append(enc(sort));
        if (keyword != null && !keyword.isEmpty()) u.append("&keyword=").append(enc(keyword));
        return readJson(open(withPair(u.toString()), 20000));
    }

    /** 按分类看文件：一级分类会把子分类里的文件一起带出来。 */
    public static JSONObject filesInCategory(long catId, int page, int size, String keyword, String sort) throws IOException {
        StringBuilder u = new StringBuilder("/m/files?scope=category&catId=").append(catId)
                .append("&page=").append(page)
                .append("&size=").append(size)
                .append("&sort=").append(enc(sort));
        if (keyword != null && !keyword.isEmpty()) u.append("&keyword=").append(enc(keyword));
        return readJson(open(withPair(u.toString()), 20000));
    }

    /** 还没归到任何分类里的文件——用来提醒自己还有东西没整理。 */
    public static JSONObject filesUncategorized(int page, int size, String keyword, String sort) throws IOException {
        StringBuilder u = new StringBuilder("/m/files?scope=uncategorized")
                .append("&page=").append(page)
                .append("&size=").append(size)
                .append("&sort=").append(enc(sort));
        if (keyword != null && !keyword.isEmpty()) u.append("&keyword=").append(enc(keyword));
        return readJson(open(withPair(u.toString()), 20000));
    }

    // ---------- 分类 ----------

    public static JSONObject cats() throws IOException {
        return readJson(open(withPair("/m/cats"), 15000));
    }

    public static JSONObject createCat(String name, long parentId) throws IOException {
        JSONObject body = new JSONObject();
        try {
            body.put("name", name);
            body.put("parentId", parentId);
        } catch (JSONException ignored) {
        }
        return call("POST", "/m/cat/create", body.toString().getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 15000);
    }

    public static JSONObject renameCat(long id, String name) throws IOException {
        JSONObject body = new JSONObject();
        try {
            body.put("id", id);
            body.put("name", name);
        } catch (JSONException ignored) {
        }
        return call("POST", "/m/cat/rename", body.toString().getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 15000);
    }

    public static JSONObject deleteCat(long id) throws IOException {
        JSONObject body = new JSONObject();
        try {
            body.put("id", id);
        } catch (JSONException ignored) {
        }
        return call("POST", "/m/cat/delete", body.toString().getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 15000);
    }

    /** mode: add / remove / set / clear */
    public static JSONObject assignCats(List<Long> fileIds, List<Long> catIds, String mode) throws IOException {
        JSONObject body = new JSONObject();
        try {
            JSONArray fa = new JSONArray();
            for (Long id : fileIds) fa.put(id);
            JSONArray ca = new JSONArray();
            for (Long id : catIds) ca.put(id);
            body.put("fileIds", fa);
            body.put("catIds", ca);
            body.put("mode", mode);
        } catch (JSONException ignored) {
        }
        return call("POST", "/m/cat/assign", body.toString().getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 20000);
    }

    // ---------- 上传 ----------

    /** 老的单次上传：文件小、或者读不到大小时兜底用。 */
    public static JSONObject upload(Context ctx, Uri uri, String name, long size, long dirId, String sub, Progress cb)
            throws IOException {
        String boundary = "ofy" + System.currentTimeMillis();
        String url = withPair("/m/upload?dirId=" + dirId + "&sub=" + enc(sub));
        HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
        c.setConnectTimeout(8000);
        c.setReadTimeout(600000);
        c.setRequestMethod("POST");
        c.setDoOutput(true);
        c.setChunkedStreamingMode(64 * 1024);
        setAuth(c);
        c.setRequestProperty("Content-Type", "multipart/form-data; boundary=" + boundary);

        String safeName = name.replace("\\", "_").replace("\"", "_").replace("\r", "").replace("\n", "");
        String head = "--" + boundary + "\r\n"
                + "Content-Disposition: form-data; name=\"file\"; filename=\"" + safeName + "\"\r\n"
                + "Content-Type: application/octet-stream\r\n\r\n";
        String tail = "\r\n--" + boundary + "--\r\n";

        try (OutputStream out = c.getOutputStream()) {
            out.write(head.getBytes(StandardCharsets.UTF_8));
            long sent = 0;
            byte[] buf = new byte[64 * 1024];
            try (InputStream in = ctx.getContentResolver().openInputStream(uri)) {
                if (in == null) throw new ApiException("读不到这个文件");
                int n;
                while ((n = in.read(buf)) > 0) {
                    out.write(buf, 0, n);
                    sent += n;
                    if (cb != null && size > 0) cb.onProgress((int) Math.min(99, sent * 100 / size));
                }
            }
            out.write(tail.getBytes(StandardCharsets.UTF_8));
            out.flush();
        }

        if (cb != null) cb.onProgress(100);
        return readJson(c);
    }

    /**
     * 分片续传：先问电脑「这个文件传到哪了」，从那个字节继续发 4 MB 一块。
     * 断网、切后台、甚至杀掉 App 重来，只要文件没变，都会接着上次的位置传。
     */
    public static JSONObject uploadResumable(Context ctx, Uri uri, String name, long size,
                                             long dirId, String sub, Progress cb) throws IOException {
        if (size <= 0) return upload(ctx, uri, name, size, dirId, sub, cb);

        JSONObject initBody = new JSONObject();
        try {
            initBody.put("dirId", dirId);
            initBody.put("sub", sub == null ? "" : sub);
            initBody.put("name", name);
            initBody.put("size", size);
            initBody.put("token", tokenOf(ctx, uri, size));
        } catch (JSONException ignored) {
        }
        String body = initBody.toString();

        JSONObject init = call("POST", "/m/up/init", body.getBytes(StandardCharsets.UTF_8),
                "application/json; charset=utf-8", 20000);
        String id = init.optString("uploadId", "");
        long offset = init.optLong("offset", 0);
        long total = init.optLong("size", size);
        if (total <= 0) total = size;
        if (id.isEmpty()) throw new ApiException("电脑端没给出上传编号");

        if (offset > 0 && cb != null) cb.onResume(offset, total);

        int fails = 0;
        UriReader reader = new UriReader(ctx, uri);
        try {
            for (int round = 0; round < 6; round++) {
                while (offset < total) {
                    int want = (int) Math.min(CHUNK_SIZE, total - offset);
                    byte[] data = reader.readAt(offset, want);
                    if (data.length == 0) throw new ApiException("源文件读不下去了，可能被删掉了");
                    try {
                        JSONObject r = call("PUT", "/m/up/chunk?uploadId=" + enc(id) + "&offset=" + offset,
                                data, "application/octet-stream", 120000);
                        offset = r.optLong("offset", offset + data.length);
                        fails = 0;
                    } catch (ConflictException ce) {
                        // 电脑端进度和本地记的不一致（重试/重复提交）：按它说的来
                        if (ce.offset < 0) throw ce;
                        offset = ce.offset;
                    } catch (IOException e) {
                        if (++fails > 3) throw e;
                        sleep(600L * fails);
                        // 断线重连：重新问一次电脑端进度，接着传
                        JSONObject again = call("POST", "/m/up/init", body.getBytes(StandardCharsets.UTF_8),
                                "application/json; charset=utf-8", 20000);
                        id = again.optString("uploadId", id);
                        long serverOffset = again.optLong("offset", offset);
                        if (serverOffset >= 0) offset = serverOffset;
                    }
                    if (cb != null) cb.onProgress((int) Math.min(99, offset * 100 / total));
                }
                try {
                    JSONObject done = call("POST", "/m/up/done?uploadId=" + enc(id), null, null, 600000);
                    if (cb != null) cb.onProgress(100);
                    return done;
                } catch (ConflictException ce) {
                    if (ce.offset < 0) throw ce;
                    offset = ce.offset; // 还差一截，补上再收尾
                }
            }
        } finally {
            reader.close();
        }
        throw new ApiException("上传反复对不上进度，请再试一次");
    }

    /**
     * 上传令牌：拿文件的大小 + 修改时间做指纹，保证「同一个文件」多次重试算出同一个 id，
     * 断点才能对上；换了文件（哪怕同名）就会从头传。
     */
    private static String tokenOf(Context ctx, Uri uri, long size) {
        long stamp = 0;
        String[] cols = {"date_modified", "last_modified"};
        for (String col : cols) {
            try (android.database.Cursor c = ctx.getContentResolver().query(uri, new String[]{col}, null, null, null)) {
                if (c != null && c.moveToFirst() && !c.isNull(0)) {
                    stamp = c.getLong(0);
                    if (stamp > 0) break;
                }
            } catch (Exception ignored) {
            }
        }
        return size + "-" + stamp;
    }

    private static void sleep(long ms) {
        try {
            Thread.sleep(ms);
        } catch (InterruptedException ignored) {
            Thread.currentThread().interrupt();
        }
    }

    /** 按偏移量顺序读一个 content:// 文件（每块都从上次读到的位置继续，省掉重复 seek）。 */
    private static final class UriReader implements Closeable {
        private final ContentResolver cr;
        private final Uri uri;
        private InputStream in;
        private long pos;

        UriReader(Context ctx, Uri uri) {
            this.cr = ctx.getContentResolver();
            this.uri = uri;
        }

        byte[] readAt(long offset, int want) throws IOException {
            if (in == null || pos > offset) reopen();
            while (pos < offset) {
                long skipped = in.skip(offset - pos);
                if (skipped <= 0) {
                    if (in.read() < 0) break;
                    skipped = 1;
                }
                pos += skipped;
            }
            byte[] buf = new byte[want];
            int got = 0;
            while (got < want) {
                int n = in.read(buf, got, want - got);
                if (n <= 0) break;
                got += n;
            }
            pos += got;
            if (got == want) return buf;
            byte[] out = new byte[got];
            System.arraycopy(buf, 0, out, 0, got);
            return out;
        }

        private void reopen() throws IOException {
            close();
            in = cr.openInputStream(uri);
            if (in == null) throw new ApiException("读不到这个文件");
            pos = 0;
        }

        @Override
        public void close() {
            if (in != null) {
                try {
                    in.close();
                } catch (Exception ignored) {
                }
                in = null;
            }
        }
    }

    /** 下载一个文件，边收边写，进度按 Content-Length 算。 */
    public static void download(long id, OutputStream out, Progress cb) throws IOException {
        HttpURLConnection c = open(withPair("/m/download/" + id), 600000);
        int code = c.getResponseCode();
        if (code >= 400) {
            readJson(c);
            throw new ApiException("电脑端返回 " + code);
        }
        long total = -1;
        String cl = c.getHeaderField("Content-Length");
        if (cl != null) {
            try {
                total = Long.parseLong(cl);
            } catch (NumberFormatException ignored) {
            }
        }
        long got = 0;
        try (InputStream in = new BufferedInputStream(c.getInputStream())) {
            byte[] buf = new byte[64 * 1024];
            int n;
            while ((n = in.read(buf)) > 0) {
                out.write(buf, 0, n);
                got += n;
                if (cb != null && total > 0) cb.onProgress((int) Math.min(100, got * 100 / total));
            }
        } finally {
            c.disconnect();
        }
        if (cb != null) cb.onProgress(100);
    }
}