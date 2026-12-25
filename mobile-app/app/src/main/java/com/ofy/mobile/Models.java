package com.ofy.mobile;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.ArrayList;
import java.util.List;

/** 接口返回的数据结构（和电脑端 mobileapi.go 一一对应）。 */
public final class Models {

    public static class Dir {
        public long id;
        public String name = "";
        public String path = "";
        public String kind = "linked";
        public int count;
        public long totalSize;
    }

    public static class Sub {
        public String name = "";
        public String rel = "";
        public int count;
        public long totalSize;
    }

    /** 分类：只有两级，parentId == 0 是一级分类。 */
    public static class Cat {
        public long id;
        public String name = "";
        public long parentId;
        public int direct; // 自己挂了多少文件
        public int count;  // 含子分类一共多少文件

        public boolean isTop() {
            return parentId == 0;
        }
    }

    public static class FileItem {
        public long id;
        public String name = "";
        public String kind = "other";
        public String ext = "";
        public String relPath = "";
        public long size;
        public long mtime;
        public boolean thumb;
        public int dupCount;
        public long dirId;
        public String dirName = "";
        public final List<Cat> cats = new ArrayList<>();

        /** 这个文件在不在某个分类里（一级分类算上它自己）。 */
        public boolean inCat(long catId) {
            for (Cat c : cats) if (c.id == catId) return true;
            return false;
        }
    }

    private Models() {
    }

    public static List<Dir> parseDirs(JSONObject o) {
        List<Dir> out = new ArrayList<>();
        JSONArray arr = o.optJSONArray("dirs");
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject j = arr.optJSONObject(i);
            if (j == null) continue;
            Dir d = new Dir();
            d.id = j.optLong("id");
            d.name = j.optString("name", "");
            d.path = j.optString("path", "");
            d.kind = j.optString("kind", "linked");
            d.count = j.optInt("count");
            d.totalSize = j.optLong("totalSize");
            out.add(d);
        }
        return out;
    }

    public static List<Sub> parseSubs(JSONObject o) {
        List<Sub> out = new ArrayList<>();
        JSONArray arr = o.optJSONArray("subs");
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject j = arr.optJSONObject(i);
            if (j == null) continue;
            Sub s = new Sub();
            s.name = j.optString("name", "");
            s.rel = j.optString("rel", "");
            s.count = j.optInt("count");
            s.totalSize = j.optLong("totalSize");
            out.add(s);
        }
        return out;
    }

    public static List<Cat> parseCats(JSONObject o) {
        List<Cat> out = new ArrayList<>();
        JSONArray arr = o.optJSONArray("cats");
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject j = arr.optJSONObject(i);
            if (j == null) continue;
            Cat c = new Cat();
            c.id = j.optLong("id");
            c.name = j.optString("name", "");
            c.parentId = j.optLong("parentId");
            c.direct = j.optInt("direct");
            c.count = j.optInt("count");
            out.add(c);
        }
        return out;
    }

    public static List<FileItem> parseFiles(JSONObject o) {
        List<FileItem> out = new ArrayList<>();
        JSONArray arr = o.optJSONArray("items");
        if (arr == null) return out;
        for (int i = 0; i < arr.length(); i++) {
            JSONObject j = arr.optJSONObject(i);
            if (j == null) continue;
            FileItem f = new FileItem();
            f.id = j.optLong("id");
            f.name = j.optString("name", "");
            f.kind = j.optString("kind", "other");
            f.ext = j.optString("ext", "");
            f.relPath = j.optString("relPath", "");
            f.size = j.optLong("size");
            f.mtime = j.optLong("mtime");
            f.thumb = j.optBoolean("thumb");
            f.dupCount = j.optInt("dupCount");
            f.dirId = j.optLong("dirId");
            f.dirName = j.optString("dirName", "");
            JSONArray cats = j.optJSONArray("cats");
            if (cats != null) {
                for (int k = 0; k < cats.length(); k++) {
                    JSONObject cj = cats.optJSONObject(k);
                    if (cj == null) continue;
                    Cat c = new Cat();
                    c.id = cj.optLong("id");
                    c.name = cj.optString("name", "");
                    f.cats.add(c);
                }
            }
            out.add(f);
        }
        return out;
    }
}