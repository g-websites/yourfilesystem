package com.ofy.mobile;

import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.recyclerview.widget.RecyclerView;

import java.util.ArrayList;
import java.util.List;

/** 文件夹里那一排子文件夹。 */
public class SubAdapter extends RecyclerView.Adapter<SubAdapter.VH> {

    public interface OnClick {
        void onClick(Models.Sub s);
    }

    private final List<Models.Sub> data = new ArrayList<>();
    private final OnClick onClick;

    public SubAdapter(OnClick onClick) {
        this.onClick = onClick;
    }

    public void submit(List<Models.Sub> list) {
        data.clear();
        if (list != null) data.addAll(list);
        notifyDataSetChanged();
    }

    @NonNull
    @Override
    public VH onCreateViewHolder(@NonNull ViewGroup parent, int viewType) {
        View v = LayoutInflater.from(parent.getContext()).inflate(R.layout.item_subdir, parent, false);
        return new VH(v);
    }

    @Override
    public void onBindViewHolder(@NonNull VH h, int position) {
        Models.Sub s = data.get(position);
        h.name.setText(s.name);
        String meta = s.count > 0 ? (s.count + " 个 · " + Fmt.size(s.totalSize)) : "空文件夹";
        h.meta.setText(meta);
        h.itemView.setOnClickListener(v -> onClick.onClick(s));
    }

    @Override
    public int getItemCount() {
        return data.size();
    }

    static class VH extends RecyclerView.ViewHolder {
        final TextView name;
        final TextView meta;

        VH(@NonNull View v) {
            super(v);
            name = v.findViewById(R.id.name);
            meta = v.findViewById(R.id.meta);
        }
    }
}