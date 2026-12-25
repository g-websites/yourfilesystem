package com.ofy.mobile;

import android.graphics.drawable.Drawable;
import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.widget.ImageView;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.annotation.Nullable;
import androidx.recyclerview.widget.RecyclerView;

import com.bumptech.glide.Glide;
import com.bumptech.glide.load.DataSource;
import com.bumptech.glide.load.engine.GlideException;
import com.bumptech.glide.request.RequestListener;
import com.bumptech.glide.request.target.Target;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/** 文件网格：图片/视频显示电脑端生成的缩略图，其余显示扩展名。 */
public class FileAdapter extends RecyclerView.Adapter<FileAdapter.VH> {

    public interface Listener {
        void onClick(Models.FileItem f);

        void onLongClick(Models.FileItem f);
    }

    private final List<Models.FileItem> data = new ArrayList<>();
    private final Listener listener;

    public FileAdapter(Listener listener) {
        this.listener = listener;
    }

    public void submit(List<Models.FileItem> list) {
        data.clear();
        if (list != null) data.addAll(list);
        notifyDataSetChanged();
    }

    public void append(List<Models.FileItem> list) {
        if (list == null || list.isEmpty()) return;
        int start = data.size();
        data.addAll(list);
        notifyItemRangeInserted(start, list.size());
    }

    public int count() {
        return data.size();
    }

    @NonNull
    @Override
    public VH onCreateViewHolder(@NonNull ViewGroup parent, int viewType) {
        View v = LayoutInflater.from(parent.getContext()).inflate(R.layout.item_file, parent, false);
        return new VH(v);
    }

    @Override
    public void onBindViewHolder(@NonNull VH h, int position) {
        Models.FileItem f = data.get(position);
        h.name.setText(f.name);
        h.meta.setText(Fmt.size(f.size) + " · " + Fmt.date(f.mtime));
        String ext = f.ext == null ? "" : f.ext.toUpperCase(Locale.ROOT);
        h.ext.setText(ext.isEmpty() ? "·" : ext);
        h.ext.setVisibility(View.VISIBLE);
        h.thumb.setImageDrawable(null);
        h.dup.setVisibility(f.dupCount > 1 ? View.VISIBLE : View.GONE);
        if (f.dupCount > 1) h.dup.setText("重复 " + f.dupCount);

        boolean showable = "image".equals(f.kind) || "video".equals(f.kind);
        if (showable) {
            Glide.with(h.itemView.getContext())
                    .load(Api.thumbUrl(f.id))
                    .centerCrop()
                    .listener(new RequestListener<Drawable>() {
                        @Override
                        public boolean onLoadFailed(@Nullable GlideException e, Object model, @NonNull Target<Drawable> target, boolean isFirstResource) {
                            return false; // 失败就留着扩展名占位
                        }

                        @Override
                        public boolean onResourceReady(@NonNull Drawable resource, @NonNull Object model, Target<Drawable> target, @NonNull DataSource dataSource, boolean isFirstResource) {
                            h.ext.setVisibility(View.GONE);
                            return false;
                        }
                    })
                    .into(h.thumb);
        }
        h.itemView.setOnClickListener(v -> listener.onClick(f));
        h.itemView.setOnLongClickListener(v -> {
            listener.onLongClick(f);
            return true;
        });
    }

    @Override
    public int getItemCount() {
        return data.size();
    }

    static class VH extends RecyclerView.ViewHolder {
        final ImageView thumb;
        final TextView ext;
        final TextView name;
        final TextView meta;
        final TextView dup;

        VH(@NonNull View v) {
            super(v);
            thumb = v.findViewById(R.id.thumb);
            ext = v.findViewById(R.id.extBadge);
            name = v.findViewById(R.id.name);
            meta = v.findViewById(R.id.meta);
            dup = v.findViewById(R.id.dupBadge);
        }
    }
}