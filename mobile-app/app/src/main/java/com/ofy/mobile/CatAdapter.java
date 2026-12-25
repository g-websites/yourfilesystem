package com.ofy.mobile;

import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.widget.TextView;

import androidx.annotation.NonNull;
import androidx.recyclerview.widget.RecyclerView;

import java.util.ArrayList;
import java.util.List;

/** 分类列表：一级分类顶格，子分类缩进一格。 */
public class CatAdapter extends RecyclerView.Adapter<CatAdapter.VH> {

    public interface Listener {
        void onClick(Models.Cat c);

        void onLongClick(Models.Cat c);
    }

    /** 一行 = 一个分类 + 它的层级（0 一级，1 子分类）。 */
    public static class Row {
        public final Models.Cat cat;
        public final int depth;

        public Row(Models.Cat cat, int depth) {
            this.cat = cat;
            this.depth = depth;
        }
    }

    private final List<Row> data = new ArrayList<>();
    private final Listener listener;

    public CatAdapter(Listener listener) {
        this.listener = listener;
    }

    public void submit(List<Row> rows) {
        data.clear();
        if (rows != null) data.addAll(rows);
        notifyDataSetChanged();
    }

    @NonNull
    @Override
    public VH onCreateViewHolder(@NonNull ViewGroup parent, int viewType) {
        View v = LayoutInflater.from(parent.getContext()).inflate(R.layout.item_cat, parent, false);
        return new VH(v);
    }

    @Override
    public void onBindViewHolder(@NonNull VH h, int position) {
        Row row = data.get(position);
        Models.Cat c = row.cat;
        h.name.setText(c.name);
        h.name.setPadding(dp(h.itemView, 14 + row.depth * 26), h.name.getPaddingTop(),
                h.name.getPaddingRight(), h.name.getPaddingBottom());
        String meta;
        if (row.depth == 0) {
            meta = c.count + " 个文件（含子分类）";
        } else {
            meta = c.count + " 个文件";
        }
        h.meta.setText(meta);
        h.dot.setVisibility(row.depth == 0 ? View.VISIBLE : View.INVISIBLE);
        h.itemView.setOnClickListener(v -> listener.onClick(c));
        h.itemView.setOnLongClickListener(v -> {
            listener.onLongClick(c);
            return true;
        });
    }

    @Override
    public int getItemCount() {
        return data.size();
    }

    private int dp(View v, int value) {
        return Math.round(value * v.getResources().getDisplayMetrics().density);
    }

    static class VH extends RecyclerView.ViewHolder {
        final TextView name;
        final TextView meta;
        final View dot;

        VH(@NonNull View v) {
            super(v);
            name = v.findViewById(R.id.name);
            meta = v.findViewById(R.id.meta);
            dot = v.findViewById(R.id.dot);
        }
    }
}