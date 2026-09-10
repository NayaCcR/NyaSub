"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Pencil, Plus, RefreshCw, Tag, Trash2, Undo2, X } from "lucide-react";
import { api } from "@/lib/api";
import { useAuth } from "@/components/providers/auth-provider";
import { Button, DataState, Field, IconButton, Modal, PageHeader, inputClass, textareaClass } from "@/components/ui/core";
import { formatDate } from "@/lib/format";

type NodeTag = { key: string; value: string; color?: string };
type NodeItem = { id: string; source_id: string; source_name: string; source_type: string; name: string; protocol: string; server: string; port: number; region_name: string; tags: NodeTag[]; groups: string[]; enabled: boolean; overridden: boolean; last_sync_at: string | null };
type NodeConfig = { name: string; protocol: string; server: string; port: number; options?: Record<string, unknown> };
type NodeDetail = { id: string; source_id: string; source_name: string; source_type: string; node: NodeConfig; groups: string[]; enabled: boolean; overridden: boolean; source_version: number };
type Facet = { value: string; label: string; count: number };
type Group = { name: string; node_count: number };
type Source = { id: string; name: string; type: string; enabled: boolean };
type NodePage = { items: NodeItem[]; total: number; protocols: Facet[]; regions: Facet[]; sources: Facet[]; tags: Facet[]; groups?: Facet[] };
const emptyFilters = { search: "", source_id: "", protocol: "", region: "", tag: "", group: "" };
const failure = (reason: unknown) => reason instanceof Error ? reason.message : "操作失败，请重试";

export default function NodesPage() {
  const { user } = useAuth();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const endpoint = admin ? "/api/v1/admin/nodes" : "/api/v1/nodes";
  const [data, setData] = useState<NodePage | null>(null);
  const [filters, setFilters] = useState(emptyFilters);
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");
  const [editing, setEditing] = useState<NodeDetail | null | undefined>(undefined);
  const [tagNode, setTagNode] = useState<NodeItem | null>(null);
  const [tags, setTags] = useState<NodeTag[]>([]);
  const [busy, setBusy] = useState("");
  const [groups, setGroups] = useState<Group[]>([]);
  const [sources, setSources] = useState<Source[]>([]);
  const load = useCallback(async () => {
    setLoading(true); setError("");
    const query = new URLSearchParams({ limit: "50", offset: String(offset) });
    Object.entries(filters).forEach(([key, value]) => { if (value) query.set(key, value); });
    try { setData(await api<NodePage>(`${endpoint}?${query}`)); } catch (reason) { setError(failure(reason)); } finally { setLoading(false); }
  }, [endpoint, filters, offset]);
  const loadReferences = useCallback(async () => {
    if (!admin) return;
    try { const [groupList, sourceList] = await Promise.all([api<Group[]>("/api/v1/admin/node-groups"), api<Source[]>("/api/v1/admin/sources")]); setGroups(groupList); setSources(sourceList); } catch (reason) { setActionError(failure(reason)); }
  }, [admin]);
  useEffect(() => { void load(); }, [load]);
  useEffect(() => { void loadReferences(); }, [loadReferences]);
  useEffect(() => { const query = new URLSearchParams(window.location.search); setFilters((value) => ({ ...value, source_id: query.get("source_id") || "", group: query.get("group") || "" })); }, []);
  function change(key: keyof typeof emptyFilters, value: string) { setOffset(0); setFilters((current) => ({ ...current, [key]: value })); }
  async function openDetail(node: NodeItem) {
    setBusy(node.id); setActionError("");
    try { setEditing(await api<NodeDetail>(`${endpoint}/${node.id}`)); } catch (reason) { setActionError(failure(reason)); } finally { setBusy(""); }
  }
  async function saveTags(event: FormEvent) {
    event.preventDefault(); if (!tagNode) return; setBusy("tags"); setActionError("");
    try { await api(`/api/v1/admin/nodes/${tagNode.id}/tags`, { method: "PUT", body: JSON.stringify({ tags: tags.filter((item) => item.key.trim() && item.value.trim()) }) }); setTagNode(null); await load(); } catch (reason) { setActionError(failure(reason)); } finally { setBusy(""); }
  }
  const items = data?.items ?? [];
  const facets: { key: "source_id" | "group" | "region" | "protocol" | "tag"; label: string; items: Facet[] }[] = [
    { key: "source_id", label: "全部来源", items: data?.sources ?? [] }, { key: "group", label: "全部分组", items: admin ? groups.map((g) => ({ value: g.name, label: g.name, count: g.node_count })) : data?.groups ?? [] },
    { key: "region", label: "全部地区", items: data?.regions ?? [] }, { key: "protocol", label: "全部协议", items: data?.protocols ?? [] }, { key: "tag", label: "全部标签", items: data?.tags ?? [] },
  ];
  return <div className="container space-y-6 py-7">
    <PageHeader title={admin ? "节点与分组" : "可用节点"} description={admin ? "查看和编辑连接配置，添加独立节点，再按来源与分组组成订阅。" : "浏览管理员分配给你的节点与分组。"} actions={<><Button variant="secondary" onClick={load}><RefreshCw className="h-4 w-4" />刷新</Button>{admin && <Button onClick={() => { setActionError(""); setEditing(null); }}><Plus className="h-4 w-4" />添加节点</Button>}</>} />
    {actionError && !tagNode && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{actionError}</p>}
    <section className="space-y-3 border-b border-border pb-5"><form onSubmit={(event) => { event.preventDefault(); change("search", search.trim()); }} className="flex gap-2"><input aria-label="搜索节点" value={search} onChange={(event) => setSearch(event.target.value)} className={inputClass} placeholder="搜索节点、来源或服务器" /><Button>搜索</Button></form>
      <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-5">{facets.map(({ key, label, items: options }) => <select key={key} aria-label={label} className={inputClass} value={filters[key]} onChange={(event) => change(key, event.target.value)}><option value="">{label}</option>{filters[key] && !options.some((item) => item.value === filters[key]) && <option value={filters[key]}>{filters[key]}</option>}{options.map((item) => <option key={item.value} value={item.value}>{item.label} ({item.count})</option>)}</select>)}</div>
      {Object.values(filters).some(Boolean) && <Button variant="ghost" onClick={() => { setSearch(""); setOffset(0); setFilters(emptyFilters); }}>清除筛选</Button>}
    </section>
    <div className="flex flex-wrap justify-between gap-2 text-sm"><p><strong>{data?.total ?? 0}</strong> 个节点</p>{admin && <Link className="text-primary hover:underline" href="/admin/profiles">按分组创建分发订阅 →</Link>}</div>
    <div className="overflow-hidden rounded-lg border border-border bg-card"><DataState loading={loading} error={error} empty={!loading && !error && !items.length} onRetry={load} />
      {!!items.length && <div className="divide-y divide-border">{items.map((node) => <article key={node.id} className="grid gap-3 p-4 hover:bg-muted/20 md:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_minmax(130px,1fr)_auto] md:items-center">
        <div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><h2 className="break-words font-medium">{node.name}</h2>{node.enabled === false && <span className="text-xs text-destructive">已停用</span>}{node.overridden && <span className="text-xs text-primary">自定义配置</span>}</div><p className="mt-1 break-all font-mono text-xs text-muted-foreground">{node.server}:{node.port}</p><p className="mt-1 text-xs text-muted-foreground">{node.region_name || "未识别地区"} · <span className="uppercase">{node.protocol}</span></p></div>
        <div className="text-sm"><p>{node.source_name}</p><p className="mt-1 text-xs text-muted-foreground">{node.source_type === "manual" ? "独立节点" : `同步 ${formatDate(node.last_sync_at)}`}</p></div>
        <div className="space-y-2"><div className="flex flex-wrap gap-1.5">{node.groups?.length ? node.groups.map((group) => <button key={group} onClick={() => change("group", group)} className="rounded-full bg-primary/10 px-2 py-1 text-xs text-primary hover:bg-primary/20">{group}</button>) : <span className="text-xs text-muted-foreground">未分组</span>}</div><div className="flex flex-wrap gap-1">{(node.tags ?? []).filter((tag) => tag.key !== "group").map((tag) => <span key={`${tag.key}:${tag.value}`} className="rounded border border-border px-1.5 py-0.5 text-xs">{tag.key}:{tag.value}</span>)}</div></div>
        {admin && <div className="flex gap-2"><Button variant="secondary" disabled={busy === node.id} onClick={() => openDetail(node)}><Pencil className="h-4 w-4" />详情 / 编辑</Button><IconButton label="编辑标签" onClick={() => { setActionError(""); setTagNode(node); setTags((node.tags ?? []).filter((tag) => tag.key !== "group").map(({ key, value, color }) => ({ key, value, color: color || "" }))); }}><Tag className="h-4 w-4" /></IconButton></div>}
      </article>)}</div>}
    </div>
    {(offset > 0 || offset + 50 < (data?.total ?? 0)) && <div className="flex justify-end gap-2"><Button variant="secondary" disabled={!offset} onClick={() => setOffset(Math.max(0, offset - 50))}>上一页</Button><Button variant="secondary" disabled={offset + 50 >= (data?.total ?? 0)} onClick={() => setOffset(offset + 50)}>下一页</Button></div>}
    <Modal open={editing !== undefined} title={editing ? `节点详情 · ${editing.node.name}` : "添加独立节点"} onClose={() => setEditing(undefined)}>{editing !== undefined && <NodeEditor key={editing?.id ?? "new"} detail={editing} groups={groups} sources={sources} onClose={() => setEditing(undefined)} onSaved={async () => { setEditing(undefined); await Promise.all([load(), loadReferences()]); }} />}</Modal>
    <Modal open={!!tagNode} title={`节点标签 · ${tagNode?.name ?? ""}`} onClose={() => setTagNode(null)}><form onSubmit={saveTags} className="space-y-4"><div className="space-y-2">{tags.map((item, index) => <div key={index} className="grid grid-cols-[1fr_1fr_42px] gap-2"><input aria-label="标签分类" className={inputClass} value={item.key} placeholder="用途" onChange={(event) => setTags((values) => values.map((tag, position) => position === index ? { ...tag, key: event.target.value } : tag))} /><input aria-label="标签值" className={inputClass} value={item.value} placeholder="AI" onChange={(event) => setTags((values) => values.map((tag, position) => position === index ? { ...tag, value: event.target.value } : tag))} /><IconButton type="button" label="移除标签" onClick={() => setTags((values) => values.filter((_, position) => position !== index))}><X className="h-4 w-4" /></IconButton></div>)}</div><Button type="button" variant="secondary" onClick={() => setTags((values) => [...values, { key: "", value: "" }])}>添加标签</Button>{actionError && <p role="alert" className="text-sm text-destructive">{actionError}</p>}<div className="flex justify-end gap-2 border-t border-border pt-4"><Button type="button" variant="secondary" onClick={() => setTagNode(null)}>取消</Button><Button disabled={busy === "tags"}>保存标签</Button></div></form></Modal>
  </div>;
}

function NodeEditor({ detail, groups, sources, onClose, onSaved }: { detail: NodeDetail | null; groups: Group[]; sources: Source[]; onClose: () => void; onSaved: () => Promise<void> }) {
  const [mode, setMode] = useState(detail ? "form" : "uri");
  const [node, setNode] = useState<NodeConfig>(detail?.node ?? { name: "", protocol: "hysteria2", server: "", port: 443 });
  const [options, setOptions] = useState(JSON.stringify(detail?.node.options ?? {}, null, 2));
  const [groupText, setGroupText] = useState((detail?.groups ?? []).join(", "));
  const [enabled, setEnabled] = useState(detail?.enabled ?? true);
  const [uri, setUri] = useState("");
  const [sourceID, setSourceID] = useState("");
  const [sourceName, setSourceName] = useState("独立节点");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const selectedGroups = Array.from(new Set(groupText.split(/[,，\n]/).map((value) => value.trim()).filter(Boolean)));
  function optionValue(key: string) { try { const value = JSON.parse(options)[key]; return typeof value === "string" || typeof value === "number" ? String(value) : ""; } catch { return ""; } }
  function setOption(key: string, value: string) {
    try { const parsed = JSON.parse(options); if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error(); if (value) parsed[key] = value; else delete parsed[key]; setOptions(JSON.stringify(parsed, null, 2)); setError(""); } catch { setError("请先修正高级参数 JSON，再编辑常用参数"); }
  }
  async function save(event: FormEvent) {
    event.preventDefault(); setError("");
    const payload: Record<string, unknown> = { groups: selectedGroups, enabled };
    if (mode === "uri") payload.uri = uri.trim();
    else { try { const parsed = JSON.parse(options); if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error(); payload.node = { ...node, name: node.name.trim(), server: node.server.trim(), options: parsed }; } catch { setError("高级参数必须是有效的 JSON 对象"); return; } }
    if (!detail) { if (sourceID) payload.source_id = sourceID; else payload.source_name = sourceName.trim(); }
    setBusy(true);
    try { await api(`/api/v1/admin/nodes${detail ? `/${detail.id}` : ""}`, { method: detail ? "PATCH" : "POST", body: JSON.stringify(payload) }); await onSaved(); } catch (reason) { setError(failure(reason)); } finally { setBusy(false); }
  }
  async function remove(restore: boolean) {
    if (!detail || !window.confirm(restore ? "恢复此节点的上游配置、启用状态和分组？" : `删除独立节点 ${detail.node.name}？`)) return;
    setBusy(true); setError("");
    try { await api(`/api/v1/admin/nodes/${detail.id}${restore ? "/override" : ""}`, { method: "DELETE" }); await onSaved(); } catch (reason) { setError(failure(reason)); } finally { setBusy(false); }
  }
  return <form onSubmit={save} className="space-y-4">
    {detail && <div className="rounded-lg bg-muted/50 p-3 text-sm"><p>{detail.source_name} · {detail.source_type === "manual" ? "独立节点" : "上游订阅节点"}</p><p className="mt-1 text-xs text-muted-foreground">{detail.source_type === "manual" ? "保存后将参与该来源的订阅分发。" : "编辑作为本地配置保留；同一上游节点再次同步时不会覆盖你的修改。"}</p></div>}
    <div className="flex gap-2"><Button type="button" variant={mode === "uri" ? "primary" : "secondary"} onClick={() => setMode("uri")}>{detail ? "替换为节点链接" : "粘贴节点链接"}</Button><Button type="button" variant={mode === "form" ? "primary" : "secondary"} onClick={() => setMode("form")}>手动配置</Button></div>
    {mode === "uri" ? <Field label="节点 URI" hint="一次添加一个节点。支持 hysteria2://、hy2://、h2://、vless://、vmess://、ss://、trojan://、tuic://。"><textarea required className={textareaClass} value={uri} onChange={(event) => setUri(event.target.value)} placeholder="hysteria2://password@server.example:443?sni=example.com#我的节点" autoComplete="off" spellCheck={false} /></Field> : <>
      <div className="grid gap-3 sm:grid-cols-2"><Field label="节点名称"><input required className={inputClass} value={node.name} onChange={(event) => setNode({ ...node, name: event.target.value })} /></Field><Field label="协议"><select className={inputClass} value={node.protocol} onChange={(event) => setNode({ ...node, protocol: event.target.value })}>{["hysteria2", "vless", "vmess", "ss", "trojan", "tuic"].map((value) => <option key={value}>{value}</option>)}</select></Field><Field label="服务器"><input required className={inputClass} value={node.server} onChange={(event) => setNode({ ...node, server: event.target.value })} placeholder="server.example.com" /></Field><Field label="端口"><input required type="number" min={1} max={65535} className={inputClass} value={node.port || ""} onChange={(event) => setNode({ ...node, port: Number(event.target.value) })} /></Field></div>
      <div className="grid gap-3 sm:grid-cols-2">{["vless", "vmess", "tuic"].includes(node.protocol) && <Field label="UUID"><input className={inputClass} value={optionValue("uuid")} onChange={(event) => setOption("uuid", event.target.value)} autoComplete="off" /></Field>}{["hysteria2", "ss", "trojan", "tuic"].includes(node.protocol) && <Field label="密码"><input className={inputClass} value={optionValue("password")} onChange={(event) => setOption("password", event.target.value)} autoComplete="off" /></Field>}<Field label="SNI"><input className={inputClass} value={optionValue("sni")} onChange={(event) => setOption("sni", event.target.value)} placeholder="可选" /></Field>{node.protocol === "ss" && <Field label="加密方式"><input className={inputClass} value={optionValue("cipher")} onChange={(event) => setOption("cipher", event.target.value)} placeholder="aes-128-gcm" /></Field>}</div>
      <details><summary className="cursor-pointer text-sm font-medium">完整协议参数（高级 JSON）</summary><div className="mt-3"><Field label="options" hint="包含全部协议参数，可编辑 Reality、TLS、传输、混淆等配置。常用参数与此处同步。"><textarea className={`${textareaClass} min-h-44`} value={options} onChange={(event) => setOptions(event.target.value)} spellCheck={false} /></Field></div></details>
    </>}
    {!detail && <div className="space-y-3"><Field label="归属来源" hint="用户需要该来源的授权，才能通过分发订阅使用这些节点。"><select className={inputClass} value={sourceID} onChange={(event) => setSourceID(event.target.value)}><option value="">新建独立节点来源</option>{sources.filter((source) => source.type === "manual" && source.enabled).map((source) => <option key={source.id} value={source.id}>{source.name}</option>)}</select></Field>{!sourceID && <Field label="独立节点来源名称"><input required className={inputClass} value={sourceName} onChange={(event) => setSourceName(event.target.value)} /></Field>}</div>}
    <Field label="分组" hint="用逗号分隔多个分组；输入新名称即可创建分组。"><input className={inputClass} value={groupText} onChange={(event) => setGroupText(event.target.value)} placeholder="自建, 香港, AI" /></Field>
    {!!groups.length && <div className="flex flex-wrap gap-2">{groups.map((group) => <button type="button" key={group.name} className={`rounded-full border px-2 py-1 text-xs ${selectedGroups.includes(group.name) ? "border-primary bg-primary/10 text-primary" : "border-border hover:bg-muted"}`} onClick={() => setGroupText((selectedGroups.includes(group.name) ? selectedGroups.filter((value) => value !== group.name) : [...selectedGroups, group.name]).join(", "))}>{group.name}</button>)}</div>}
    <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} className="accent-primary" />启用节点并加入分发</label>
    {error && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{error}</p>}
    <div className="flex flex-wrap justify-between gap-2 border-t border-border pt-4"><div>{detail?.source_type === "manual" ? <Button type="button" variant="danger" disabled={busy} onClick={() => remove(false)}><Trash2 className="h-4 w-4" />删除</Button> : detail?.overridden && <Button type="button" variant="secondary" disabled={busy} onClick={() => remove(true)}><Undo2 className="h-4 w-4" />恢复上游</Button>}</div><div className="flex gap-2"><Button type="button" variant="secondary" disabled={busy} onClick={onClose}>取消</Button><Button disabled={busy}>{busy ? "保存中…" : "保存节点"}</Button></div></div>
  </form>;
}
