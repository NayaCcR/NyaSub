"use client";

import { FormEvent, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { Pencil, Plus, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { useApiData } from "@/lib/use-api-data";
import { formatDate } from "@/lib/format";
import { Button, DataState, Field, Modal, PageHeader, StatusBadge, inputClass } from "@/components/ui/core";
import { SourceTrafficDisplay, SourceTraffic } from "@/components/ui/source-traffic";

type Source = SourceTraffic & { id: string; name: string; remark: string; type: string; enabled: boolean; status: string; node_count: number; expire_at: string | null; last_sync_at: string | null; last_attempt_at?: string | null; last_error?: string };
const failure = (reason: unknown) => reason instanceof Error ? reason.message : "操作失败，请重试";

export default function SourcesPage() {
  const { data, error, loading, refresh } = useApiData<Source[]>("/api/v1/admin/sources");
  const [editing, setEditing] = useState<Source | null | undefined>(undefined);
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [pollUntil, setPollUntil] = useState(0);
  const polling = useRef(false);
  const [pending, setPending] = useState<{ id: string; previousAttempt?: string | null } | null>(null);
  useEffect(() => {
    if (!pending) return;
    const source = data?.find((item) => item.id === pending.id);
    if (!source?.last_attempt_at || source.last_attempt_at === pending.previousAttempt) return;
    const failed = !source.last_sync_at || new Date(source.last_attempt_at).getTime() > new Date(source.last_sync_at).getTime();
    setPending(null); setPollUntil(0);
    if (failed) { setNotice(""); setActionError(`「${source.name}」同步失败，请在同步记录中查看原因。`); }
    else setNotice(`「${source.name}」已同步，共 ${source.node_count} 个节点。${source.remaining == null ? "上游未提供完整流量统计。" : "流量统计已更新。"}`);
  }, [data, pending]);
  useEffect(() => {
    if (!pollUntil) return;
    const timer = window.setInterval(async () => {
      if (Date.now() > pollUntil) { setPollUntil(0); setPending(null); setNotice("同步仍在处理中，稍后点击刷新或在同步记录中查看结果。"); return; }
      if (polling.current) return;
      polling.current = true;
      try { await refresh(); } finally { polling.current = false; }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [pollUntil, refresh]);
  async function sync(source: Source) {
    setBusy(source.id); setActionError(""); setNotice("");
    try { await api(`/api/v1/admin/sources/${source.id}/sync`, { method: "POST" }); setNotice(`已提交「${source.name}」同步，节点与流量会在完成后更新。`); setPending({ id: source.id, previousAttempt: source.last_attempt_at }); setPollUntil(Date.now() + 45000); await refresh(); }
    catch (reason) { setActionError(failure(reason)); } finally { setBusy(""); }
  }
  return <div className="container space-y-6 py-7"><PageHeader title="订阅来源" description="导入上游订阅并自动同步节点与流量；独立节点也可作为来源参与聚合分发。" actions={<><Button variant="secondary" onClick={refresh}><RefreshCw className="h-4 w-4" />刷新</Button><Button onClick={() => setEditing(null)}><Plus className="h-4 w-4" />导入订阅</Button></>} />
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm"><p className="text-muted-foreground">流量来自上游上报，多个来源的额度分别计算。</p><Link className="text-primary hover:underline" href="/nodes">添加独立节点 →</Link></div>
    {actionError && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{actionError}</p>}{notice && <p role="status" className="rounded-lg bg-primary/10 p-3 text-sm">{notice}</p>}
    <div className="overflow-hidden rounded-lg border border-border bg-card"><DataState loading={loading && !data} error={error} empty={!loading && !error && !data?.length} onRetry={refresh} /><div className="divide-y divide-border">{data?.map((source) => <article key={source.id} className="grid gap-4 p-4 md:grid-cols-[minmax(160px,1.2fr)_minmax(150px,1fr)_minmax(140px,1fr)_auto] md:items-center"><div><div className="flex flex-wrap items-center gap-2"><h2 className="font-medium">{source.name}</h2><StatusBadge status={source.enabled ? source.status : "disabled"} /></div><p className="mt-1 text-xs text-muted-foreground">{source.type === "manual" ? "独立节点来源" : "上游订阅"}{source.remark ? ` · ${source.remark}` : ""}</p><Link href={`/nodes?source_id=${source.id}`} className="mt-2 inline-block text-sm font-medium text-primary hover:underline">{source.node_count ?? 0} 个节点 · 查看 / 分组</Link></div><div><p className="mb-1 text-xs text-muted-foreground">剩余流量</p><SourceTrafficDisplay source={source} /></div><div className="space-y-2 text-xs"><p>到期：{source.type === "manual" ? "不适用" : formatDate(source.expire_at)}</p><p className="text-muted-foreground">{source.type === "manual" ? "在节点页直接维护连接配置" : `最近成功同步：${formatDate(source.last_sync_at)}`}</p>{source.last_attempt_at && (!source.last_sync_at || new Date(source.last_attempt_at).getTime() > new Date(source.last_sync_at).getTime()) && <Link className="text-destructive hover:underline" href="/admin/sync">同步失败，查看记录 →</Link>}</div><div className="flex flex-wrap gap-2">{source.type !== "manual" && <Button variant="secondary" disabled={busy === source.id || !source.enabled} onClick={() => sync(source)}><RefreshCw className="h-4 w-4" />同步</Button>}<Button variant="secondary" onClick={() => setEditing(source)}><Pencil className="h-4 w-4" />编辑</Button></div></article>)}</div></div>
    <Modal open={editing !== undefined} title={editing ? `编辑来源 · ${editing.name}` : "导入订阅来源"} onClose={() => setEditing(undefined)}>{editing !== undefined && <SourceEditor key={editing?.id ?? "new"} source={editing} onClose={() => setEditing(undefined)} onSaved={async (result) => { setEditing(undefined); setActionError(""); if (result?.sync_status === "pending") { setNotice("来源已保存，正在自动同步。节点与流量将在完成后出现。"); if (result.id) setPending({ id: result.id }); setPollUntil(Date.now() + 45000); } else if (result?.sync_status === "failed") { setActionError(`来源已保存，但自动同步未启动：${result.sync_error || "请重试同步"}`); } else { setNotice(result?.removed ? "来源已移除。" : "来源已保存。"); } await refresh(); }} />}</Modal>
  </div>;
}
type SaveResult = { removed?: boolean; id?: string; sync_status?: string; sync_error?: string };
function SourceEditor({ source, onClose, onSaved }: { source: Source | null; onClose: () => void; onSaved: (result?: SaveResult) => Promise<void> }) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); const form = new FormData(event.currentTarget);
    const payload: Record<string, unknown> = { name: String(form.get("name") || "").trim(), remark: form.get("remark"), enabled: form.has("enabled") };
    if (source?.type !== "manual") { payload.type = form.get("type"); const url = String(form.get("url") || "").trim(); if (url) payload.url = url; }
    setBusy(true);
    try { const result = await api<SaveResult | undefined>(`/api/v1/admin/sources${source ? `/${source.id}` : ""}`, { method: source ? "PATCH" : "POST", body: JSON.stringify(payload) }); await onSaved(result); } catch (reason) { setError(failure(reason)); } finally { setBusy(false); }
  }
  async function remove() {
    if (!source || !window.confirm(`移除来源「${source.name}」及其分发授权？该来源的节点将不再出现在订阅中。`)) return;
    setBusy(true); setError("");
    try { await api(`/api/v1/admin/sources/${source.id}`, { method: "DELETE" }); await onSaved({ removed: true }); } catch (reason) { setError(failure(reason)); } finally { setBusy(false); }
  }
  return <form onSubmit={submit} className="space-y-4"><Field label="来源名称"><input required name="name" className={inputClass} defaultValue={source?.name ?? ""} placeholder="例如：主力订阅" /></Field><Field label="备注"><input name="remark" className={inputClass} defaultValue={source?.remark ?? ""} /></Field>{source?.type !== "manual" && <><Field label="订阅地址" hint={source ? "留空保留现有地址。保存后可点击同步更新节点。" : "保存后自动同步，支持订阅地址提供的流量信息。"}><input required={!source} name="url" type="url" className={inputClass} autoComplete="off" placeholder={source ? "已保存，输入新地址以替换" : "https://…"} /></Field><Field label="输入格式"><select name="type" className={inputClass} defaultValue={source?.type ?? "auto"}><option value="auto">自动识别</option><option value="clash">Clash YAML</option><option value="singbox">sing-box JSON</option><option value="uri">节点 URI / Base64</option></select></Field></>}<label className="flex items-center gap-2 text-sm"><input name="enabled" type="checkbox" defaultChecked={source?.enabled ?? true} className="accent-primary" />启用此来源</label><p className="text-xs leading-5 text-muted-foreground">停用来源后，其中的节点会从用户订阅中移除。分发给其他用户前，请在「用户与权限」中授予来源和订阅权限。</p>{error && <p role="alert" className="text-sm text-destructive">{error}</p>}<div className="flex flex-wrap justify-end gap-2 border-t border-border pt-4">{source && <Button type="button" variant="danger" className="mr-auto" disabled={busy} onClick={remove}>移除来源</Button>}<Button type="button" variant="secondary" onClick={onClose} disabled={busy}>取消</Button><Button disabled={busy}>{busy ? "保存中…" : "保存来源"}</Button></div></form>;
}
