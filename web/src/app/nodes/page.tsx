"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { Filter, Pencil, Plus, RefreshCw, Search, Tag, X } from "lucide-react";
import { api } from "@/lib/api";
import { useAuth } from "@/components/providers/auth-provider";
import { Button, DataState, IconButton, Modal, PageHeader, inputClass } from "@/components/ui/core";
import { formatDate } from "@/lib/format";

type NodeTag = { id?: string; key: string; value: string; color?: string };
type NodeItem = {
  id: string; source_id: string; source_name: string; name: string; protocol: string;
  server: string; port: number; region_code: string; region_name: string; tags: NodeTag[];
  source_version: number; last_sync_at: string | null; last_seen_at: string | null;
};
type Facet = { value: string; label: string; count: number };
type NodePage = { items: NodeItem[]; total: number; protocols: Facet[]; regions: Facet[]; sources: Facet[]; tags: Facet[] };
type Filters = { search: string; source_id: string; protocol: string; region: string; tag: string };

const emptyFilters: Filters = { search: "", source_id: "", protocol: "", region: "", tag: "" };

export default function NodesPage() {
  const { user } = useAuth();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const endpoint = admin ? "/api/v1/admin/nodes" : "/api/v1/nodes";
  const [data, setData] = useState<NodePage | null>(null);
  const [filters, setFilters] = useState<Filters>(emptyFilters);
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<NodeItem | null>(null);
  const [tags, setTags] = useState<NodeTag[]>([]);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true); setError("");
    const query = new URLSearchParams({ limit: "50", offset: String(offset) });
    Object.entries(filters).forEach(([key, value]) => { if (value) query.set(key, value); });
    try { setData(await api<NodePage>(`${endpoint}?${query}`)); }
    catch (reason) { setError(reason instanceof Error ? reason.message : "无法加载节点"); }
    finally { setLoading(false); }
  }, [endpoint, filters, offset]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    const sourceID = new URLSearchParams(window.location.search).get("source_id") || "";
    if (sourceID) setFilters((value) => ({ ...value, source_id: sourceID }));
  }, []);

  function submitSearch(event: FormEvent) {
    event.preventDefault(); setOffset(0); setFilters((value) => ({ ...value, search: search.trim() }));
  }
  function change(key: keyof Filters, value: string) { setOffset(0); setFilters((current) => ({ ...current, [key]: value })); }
  function openTags(node: NodeItem) { setEditing(node); setTags(node.tags.map(({ key, value, color }) => ({ key, value, color: color || "" }))); }
  async function saveTags(event: FormEvent) {
    event.preventDefault(); if (!editing) return; setBusy(true);
    try {
      await api(`/api/v1/admin/nodes/${editing.id}/tags`, { method: "PUT", body: JSON.stringify({ tags: tags.filter((item) => item.key.trim() && item.value.trim()) }) });
      setEditing(null); await load();
    } catch (reason) { setError(reason instanceof Error ? reason.message : "标签保存失败"); }
    finally { setBusy(false); }
  }

  const items = data?.items ?? [];
  return <div className="container space-y-6 py-7">
    <PageHeader title="节点资源浏览" description={admin ? "组织内已规范化的节点资源与标签。" : "来自已授权订阅来源的节点资源。"} actions={<Button variant="secondary" onClick={load}><RefreshCw className="h-4 w-4" />刷新</Button>} />
    <section className="space-y-3 border-b border-border pb-5">
      <form onSubmit={submitSearch} className="flex gap-2">
        <label className="relative min-w-0 flex-1"><Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-muted-foreground" /><input value={search} onChange={(event) => setSearch(event.target.value)} className={`${inputClass} pl-9`} placeholder="搜索节点、来源或服务器" /></label>
        <Button><Search className="h-4 w-4" />搜索</Button>
      </form>
      <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
        <FacetSelect label="全部来源" value={filters.source_id} items={data?.sources ?? []} onChange={(value) => change("source_id", value)} />
        <FacetSelect label="全部地区" value={filters.region} items={data?.regions ?? []} onChange={(value) => change("region", value)} />
        <FacetSelect label="全部协议" value={filters.protocol} items={data?.protocols ?? []} onChange={(value) => change("protocol", value)} />
        <FacetSelect label="全部标签" value={filters.tag} items={data?.tags ?? []} onChange={(value) => change("tag", value)} />
      </div>
      {Object.values(filters).some(Boolean) && <Button variant="ghost" onClick={() => { setSearch(""); setOffset(0); setFilters(emptyFilters); }}><Filter className="h-4 w-4" />清除筛选</Button>}
    </section>

    <div className="flex items-center justify-between text-sm"><p><span className="font-semibold">{data?.total ?? 0}</span> 个节点</p><p className="text-muted-foreground">第 {data?.total ? offset + 1 : 0}-{Math.min(offset + 50, data?.total ?? 0)} 个</p></div>
    <div className="overflow-hidden rounded-lg border border-border bg-card">
      <DataState loading={loading} error={error} empty={!loading && !error && !items.length} onRetry={load} />
      {!!items.length && <>
        <div className="hidden overflow-x-auto md:block"><table className="w-full min-w-[920px] text-left text-sm"><thead className="border-b border-border bg-muted/40 text-xs text-muted-foreground"><tr><th className="px-4 py-3 font-medium">节点</th><th className="px-4 py-3 font-medium">来源</th><th className="px-4 py-3 font-medium">地区 / 协议</th><th className="px-4 py-3 font-medium">标签</th><th className="px-4 py-3 font-medium">最近同步</th>{admin && <th className="w-16 px-4 py-3" />}</tr></thead><tbody className="divide-y divide-border">{items.map((node) => <tr key={node.id} className="hover:bg-muted/25"><td className="px-4 py-3"><p className="max-w-72 break-words font-medium">{node.name}</p><p className="mt-1 font-mono text-xs text-muted-foreground">{node.server}:{node.port}</p></td><td className="px-4 py-3">{node.source_name}</td><td className="px-4 py-3"><p>{node.region_name}</p><p className="mt-1 text-xs uppercase text-muted-foreground">{node.protocol}</p></td><td className="px-4 py-3"><TagList tags={node.tags} /></td><td className="px-4 py-3 text-muted-foreground">{formatDate(node.last_sync_at)}</td>{admin && <td className="px-4 py-3"><IconButton label="编辑标签" onClick={() => openTags(node)}><Pencil className="h-4 w-4" /></IconButton></td>}</tr>)}</tbody></table></div>
        <div className="divide-y divide-border md:hidden">{items.map((node) => <article key={node.id} className="space-y-3 p-4"><div className="flex items-start justify-between gap-3"><div className="min-w-0"><h2 className="break-words font-medium">{node.name}</h2><p className="mt-1 text-xs text-muted-foreground">{node.source_name}</p></div>{admin && <IconButton label="编辑标签" onClick={() => openTags(node)}><Tag className="h-4 w-4" /></IconButton>}</div><div className="grid grid-cols-2 gap-3 text-sm"><div><p className="text-xs text-muted-foreground">地区 / 协议</p><p className="mt-1">{node.region_name} · <span className="uppercase">{node.protocol}</span></p></div><div><p className="text-xs text-muted-foreground">同步</p><p className="mt-1">{formatDate(node.last_sync_at)}</p></div></div><p className="break-all font-mono text-xs text-muted-foreground">{node.server}:{node.port}</p><TagList tags={node.tags} /></article>)}</div>
      </>}
    </div>
    {(offset > 0 || offset + 50 < (data?.total ?? 0)) && <div className="flex justify-end gap-2"><Button variant="secondary" disabled={!offset} onClick={() => setOffset(Math.max(0, offset - 50))}>上一页</Button><Button variant="secondary" disabled={offset + 50 >= (data?.total ?? 0)} onClick={() => setOffset(offset + 50)}>下一页</Button></div>}

    <Modal open={!!editing} title={`节点标签 · ${editing?.name ?? ""}`} onClose={() => setEditing(null)}>
      <form onSubmit={saveTags} className="space-y-4">
        <div className="space-y-2">{tags.map((item, index) => <div key={index} className="grid grid-cols-[1fr_1fr_42px] gap-2"><input aria-label="标签分类" className={inputClass} value={item.key} placeholder="用途" onChange={(event) => setTags((values) => values.map((tag, position) => position === index ? { ...tag, key: event.target.value } : tag))} /><input aria-label="标签值" className={inputClass} value={item.value} placeholder="AI" onChange={(event) => setTags((values) => values.map((tag, position) => position === index ? { ...tag, value: event.target.value } : tag))} /><IconButton type="button" label="移除标签" onClick={() => setTags((values) => values.filter((_, position) => position !== index))}><X className="h-4 w-4" /></IconButton></div>)}</div>
        <Button type="button" variant="secondary" onClick={() => setTags((values) => [...values, { key: "", value: "" }])}><Plus className="h-4 w-4" />添加标签</Button>
        <div className="flex justify-end gap-2 border-t border-border pt-4"><Button type="button" variant="secondary" onClick={() => setEditing(null)}>取消</Button><Button disabled={busy}>保存标签</Button></div>
      </form>
    </Modal>
  </div>;
}

function FacetSelect({ label, value, items, onChange }: { label: string; value: string; items: Facet[]; onChange: (value: string) => void }) {
  return <select aria-label={label} className={inputClass} value={value} onChange={(event) => onChange(event.target.value)}><option value="">{label}</option>{items.map((item) => <option key={item.value} value={item.value}>{item.label} ({item.count})</option>)}</select>;
}

function TagList({ tags }: { tags: NodeTag[] }) {
  return tags.length ? <div className="flex flex-wrap gap-1.5">{tags.map((tag) => <span key={`${tag.key}:${tag.value}`} className="inline-flex max-w-full items-center gap-1 rounded border border-border bg-muted/50 px-1.5 py-0.5 text-xs"><span className="truncate">{tag.key}:{tag.value}</span></span>)}</div> : <span className="text-xs text-muted-foreground">未标记</span>;
}
