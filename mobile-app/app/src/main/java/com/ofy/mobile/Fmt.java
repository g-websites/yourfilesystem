package com.ofy.mobile;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;

/** 显示用的小工具：体积、时间、类型名。 */
public final class Fmt {

    private Fmt() {
    }

    public static boolean isVideo(String k) {
        return "video".equals(k);
    }

    public static boolean isAudio(String k) {
        return "audio".equals(k);
    }

    /** 视频/音频都能在线播（走同一个 /m/media 流）。 */
    public static boolean isMedia(String k) {
        return isVideo(k) || isAudio(k);
    }

    /** 播放器里的时长显示：mm:ss / h:mm:ss。 */
    public static String clock(int ms) {
        if (ms < 0) ms = 0;
        int total = ms / 1000;
        int h = total / 3600;
        int m = (total % 3600) / 60;
        int s = total % 60;
        if (h > 0) return String.format(Locale.CHINA, "%d:%02d:%02d", h, m, s);
        return String.format(Locale.CHINA, "%02d:%02d", m, s);
    }

    public static String size(long n) {
        if (n < 1024) return n + " B";
        if (n < 1024 * 1024) return String.format(Locale.CHINA, "%.1f KB", n / 1024.0);
        if (n < 1024L * 1024 * 1024) return String.format(Locale.CHINA, "%.1f MB", n / 1024.0 / 1024.0);
        return String.format(Locale.CHINA, "%.2f GB", n / 1024.0 / 1024.0 / 1024.0);
    }

    public static String date(long sec) {
        if (sec <= 0) return "";
        return new SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.CHINA).format(new Date(sec * 1000));
    }

    public static String kind(String k) {
        if (k == null) return "文件";
        switch (k) {
            case "image":
                return "图片";
            case "video":
                return "视频";
            case "audio":
                return "音频";
            case "doc":
                return "文档";
            default:
                return "文件";
        }
    }

    public static boolean isImage(String k) {
        return "image".equals(k);
    }

    /** PDF 自己按页渲染（PdfRenderer），其余文档交给电脑端解析成 HTML/文本。 */
    public static boolean isPdf(String ext) {
        return ext != null && "pdf".equalsIgnoreCase(ext.trim());
    }

    /**
     * 能在手机上预览的文档：Office（新格式）、PDF、以及各种纯文本/代码。
     * 旧版 .doc/.xls/.ppt 也放进来——电脑端会回一句「另存为 x 格式」的说明，比干瞪眼强。
     */
    public static boolean isDoc(String ext) {
        if (ext == null) return false;
        switch (ext.trim().toLowerCase(Locale.ROOT)) {
            case "pdf":
            case "doc":
            case "docx":
            case "docm":
            case "dotx":
            case "dotm":
            case "xls":
            case "xlsx":
            case "xlsm":
            case "xltx":
            case "xltm":
            case "ppt":
            case "pptx":
            case "pptm":
            case "potx":
            case "potm":
            case "ppsx":
            case "ppsm":
            case "rtf":
            case "txt":
            case "md":
            case "markdown":
            case "sql":
            case "csv":
            case "tsv":
            case "json":
            case "xml":
            case "yml":
            case "yaml":
            case "log":
            case "ini":
            case "conf":
            case "html":
            case "htm":
            case "css":
            case "js":
            case "ts":
            case "py":
            case "go":
            case "java":
            case "c":
            case "h":
            case "cpp":
            case "cs":
            case "php":
            case "rb":
            case "sh":
            case "bat":
            case "ps1":
                return true;
            default:
                return false;
        }
    }

    /** 服务端直接给浏览器/手机看不一定解得了，这几类走 /m/view 转码 */
    public static boolean needsTranscode(String ext) {
        if (ext == null) return false;
        switch (ext.toLowerCase(Locale.ROOT)) {
            case "heic":
            case "heif":
            case "tif":
            case "tiff":
            case "avif":
                return true;
            default:
                return false;
        }
    }
}