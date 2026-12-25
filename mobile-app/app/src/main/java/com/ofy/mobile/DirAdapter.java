package com.ofy.mobile;

import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.recyclerview.widget.RecyclerView;

import java.util.ArrayList;
import java.util.List;

/** 首页的文件夹列表。 */
public class DirAdapter extends RecyclerView.Adapter<DirAdapter.VH> {

    public interface OnClick {
        void onClick(Models.Dir d);
    }

    private final List<Models.Dir> data = new ArrayList<>();
    private final OnClick onClick;

    public DirAdapter(OnClick onClick) {
        this.onClick = onClick;
    }

    public void submit(List<Models.Dir> list) {
        data.clear();
        if (list != null) data.addAll(list);
        notifyDataSetChanged();
    }

    @NonNull
    @Override
    public VH onCreateViewHolder(@NonNull ViewGroup parent, int viewType) {
        View v = LayoutInflater.from(parent.getContext()).inflate(R.layout.item_dir, parent, false);
        return new VH(v);
    }

    @Override
    public void onBindViewHolder(@NonNull VH h, int position) {
        Models.Dir d = data.get(position);
        h.name.setText(d.name);
        String meta = d.count + " 个文件";
        if (d.totalSize > 0) meta += " · " + Fmt.size(d.totalSize);
        h.meta.setText(meta + "  ·  " + d.path);
        h.badge.setText("created".equals(d.kind) ? "新建" : "接管");
        h.itemView.setOnClickListener(v -> onClick.onClick(d));
    }

    @Override
    public int getItemCount() {
        return data.size();
    }

    static class VH extends RecyclerView.ViewHolder {
        final TextView name;
        final TextView meta;
        final TextView badge;

        VH(@NonNull View v) {
            super(v);
            name = v.findViewById(R.id.name);
            meta = v.findViewById(R.id.meta);
            badge = v.findViewById(R.id.badge);
        }
    }
}