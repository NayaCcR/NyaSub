"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Pencil, Plus, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { Button, DataState, Field, Modal, PageHeader, StatusBadge, inputClass, textareaClass } from "@/components/ui/core";

type Selection = { source_ids: string[]; groups: string[] };
type Profile = { id: string; name: string; provider_id: string; provider_name: string; rule_template_id: string; rule_name: string; target_format: string; parameters: Record<string, unknown>; selection?: Selection; short_link_enabled: boolean; enabled: boolean };
type Resource = { id: string; name: string; enabled: boolean; is_default?: boolean; type?: string; node_count?: number; capabilities?: { targets?: (string | { id?: string; name?: string; value?: string })[]; data?: { targets?: string[] } } };
type Group = { name: string; node_count: number };
type Data = { profiles: Profile[]; sources: Resource[]; providers: Resource[]; rules: Resource[]; groups: Group[] };
const failure = (reason: unknown) => reason instanceof Error ? reason.message : "操作失败，请重试";

export default function ProfilesPage() {
  const [data, setData] = useState<Data | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<Profile | null | undefined>(undefined);
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try { const [profiles, sources, providers, rules, groups] = await Promise.all([api<Profile[]>("/api/v1/admin/profiles"), api<Resource[]>("/api/v1/admin/sources"), api<Resource[]>("/api/v1/admin/providers"), api<Resource[]>("/api/v1/admin/rules"), api<Group[]>("/api/v1/admin/node-groups")]); setData({ profiles, sources, providers, rules, groups }); }
    catch (reason) { setError(failure(reason)); } finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  return <div className="container space-y-6 py-7">
    <PageHeader title="分发订阅" description="将多个订阅来源和独立节点汇入一条链接；按分组选择节点，为用户分配可用订阅。" actions={<><Button variant="secondary" onClick={load}><RefreshCw className="h-4 w-4" />刷新</Button><Button disabled={!data} onClick={() => setEditing(null)}><Plus className="h-4 w-4" />新建订阅</Button></>} />
    <div className="grid gap-3 rounded-lg border border-border bg-card p-4 text-sm sm:grid-cols-3"><div><p className="font-medium">1. 整理节点</p><p className="mt-1 text-muted-foreground">导入来源或添加独立节点，设置分组。</p><Link href="/nodes" className="mt-2 inline-block text-primary">管理节点 →</Link></div><div><p className="font-medium">2. 组成分发订阅</p><p className="mt-1 text-muted-foreground">选择来源、分组和客户端格式。</p></div><div><p className="font-medium">3. 授权并导入</p><p className="mt-1 text-muted-foreground">给用户分配来源和订阅，再复制专属链接。</p><Link href="/admin/users" className="mt-2 inline-block text-primary">分配给用户 →</Link></div></div>
    <DataState loading={loading} error={error} empty={!loading && !error && !data?.profiles.length} onRetry={load} />
    <div className="grid gap-3 lg:grid-cols-2">{data?.profiles.map((profile) => <article key={profile.id} className="space-y-4 rounded-lg border border-border bg-card p-4"><div className="flex items-start justify-between gap-3"><div><h2 className="font-semibold">{profile.name}</h2><p className="mt-1 text-xs text-muted-foreground">{profile.target_format} · {profile.provider_name}</p></div><StatusBadge status={profile.enabled ? "active" : "disabled"} /></div><dl className="space-y-2 text-sm"><div><dt className="text-xs text-muted-foreground">来源范围</dt><dd className="mt-1">{profile.selection?.source_ids?.length ? profile.selection.source_ids.map((id) => data.sources.find((source) => source.id === id)?.name ?? "已移除来源").join("、") : "用户所有已授权来源（包含独立节点来源）"}</dd></div><div><dt className="text-xs text-muted-foreground">节点分组</dt><dd className="mt-1">{profile.selection?.groups?.length ? profile.selection.groups.join("、") : "全部分组与未分组节点"}</dd></div><div><dt className="text-xs text-muted-foreground">规则模板</dt><dd className="mt-1">{profile.rule_name}</dd></div></dl><div className="flex justify-between gap-2 border-t border-border pt-3"><Link href="/subscription" className="self-center text-sm text-primary hover:underline">获取我的链接 →</Link><Button variant="secondary" onClick={() => setEditing(profile)}><Pencil className="h-4 w-4" />编辑订阅</Button></div></article>)}</div>
    <Modal open={editing !== undefined} title={editing ? `编辑订阅 · ${editing.name}` : "新建分发订阅"} onClose={() => setEditing(undefined)}>{editing !== undefined && data && <ProfileEditor key={editing?.id ?? "new"} profile={editing} data={data} onClose={() => setEditing(undefined)} onSaved={async () => { setEditing(undefined); await load(); }} />}</Modal>
  </div>;
}

function ProfileEditor({ profile, data, onClose, onSaved }: { profile: Profile | null; data: Data; onClose: () => void; onSaved: () => Promise<void> }) {
  const [name, setName] = useState(profile?.name ?? "");
  const [providerID, setProviderID] = useState(profile?.provider_id ?? data.providers.find((item) => item.enabled)?.id ?? "");
  const [ruleID, setRuleID] = useState(profile?.rule_template_id ?? data.rules.find((item) => item.enabled && item.is_default)?.id ?? data.rules.find((item) => item.enabled)?.id ?? "");
  const [target, setTarget] = useState(profile?.target_format ?? "clash-meta");
  const [sources, setSources] = useState(profile?.selection?.source_ids ?? []);
  const [groups, setGroups] = useState(profile?.selection?.groups ?? []);
  const [allSources, setAllSources] = useState(!sources.length);
  const [allGroups, setAllGroups] = useState(!groups.length);
  const [enabled, setEnabled] = useState(profile?.enabled ?? true);
  const [shortLink, setShortLink] = useState(profile?.short_link_enabled ?? false);
  const [parameters, setParameters] = useState(JSON.stringify(profile?.parameters ?? {}, null, 2));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const provider = data.providers.find((item) => item.id === providerID);
  const reportedTargets = provider?.capabilities?.targets ?? provider?.capabilities?.data?.targets ?? [];
  const targets = Array.from(new Set(reportedTargets.map((value) => typeof value === "string" ? value : value.id || value.value || value.name || "").filter(Boolean)));
  const choices = targets.length ? targets : ["clash-meta", "clash", "singbox", "v2ray", "surge"];
  const groupItems = Array.from(new Set([...data.groups.map((item) => item.name), ...groups])).map((name) => ({ id: name, name, detail: `${data.groups.find((group) => group.name === name)?.node_count ?? 0} 个节点` }));
  const sourceItems = data.sources.map((source) => ({ id: source.id, name: source.name, detail: `${source.type === "manual" ? "独立节点 · " : ""}${source.node_count ?? 0} 个节点${source.enabled ? "" : " · 已停用"}` }));
  async function save(event: FormEvent) {
    event.preventDefault(); setError("");
    if (!allSources && !sources.length) { setError("请选择至少一个来源，或使用全部已授权来源"); return; }
    if (!allGroups && !groups.length) { setError("请选择至少一个分组，或使用全部节点"); return; }
    let parsed: unknown;
    try { parsed = JSON.parse(parameters); if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error(); } catch { setError("转换参数必须是有效的 JSON 对象"); return; }
    setBusy(true);
    try { await api(`/api/v1/admin/profiles${profile ? `/${profile.id}` : ""}`, { method: profile ? "PATCH" : "POST", body: JSON.stringify({ name: name.trim(), provider_id: providerID, rule_template_id: ruleID, target_format: target.trim(), parameters: parsed, selection: { source_ids: allSources ? [] : sources, groups: allGroups ? [] : groups }, short_link_enabled: shortLink, enabled }) }); await onSaved(); }
    catch (reason) { setError(failure(reason)); } finally { setBusy(false); }
  }
  return <form onSubmit={save} className="space-y-5"><Field label="订阅名称"><input required className={inputClass} value={name} onChange={(event) => setName(event.target.value)} placeholder="例如：自用 / 香港与日本" /></Field>
    <ResourceSelection label="选择来源" allLabel="用户全部已授权来源" all={allSources} setAll={setAllSources} items={sourceItems} selected={sources} setSelected={setSources} />
    <ResourceSelection label="选择节点分组" allLabel="全部节点（包含未分组节点）" all={allGroups} setAll={setAllGroups} items={groupItems} selected={groups} setSelected={setGroups} />
    <p className="rounded-md bg-primary/5 p-3 text-xs leading-5 text-muted-foreground">只分发同时符合「来源范围」与「任一选中分组」的启用节点。每位用户仍需获得这些来源的授权；选择全部时，后续新授权的来源和新增节点会自动加入。</p>
    <div className="grid gap-3 sm:grid-cols-2"><Field label="转换服务"><select required className={inputClass} value={providerID} onChange={(event) => setProviderID(event.target.value)}><option value="">请选择转换服务</option>{data.providers.map((item) => <option key={item.id} value={item.id}>{item.name}{item.enabled ? "" : "（已停用）"}</option>)}</select></Field><Field label="规则模板"><select required className={inputClass} value={ruleID} onChange={(event) => setRuleID(event.target.value)}><option value="">请选择规则模板</option>{data.rules.map((item) => <option key={item.id} value={item.id}>{item.name}{item.is_default ? "（默认）" : ""}{item.enabled ? "" : "（已停用）"}</option>)}</select></Field></div>
    {(!data.providers.length || !data.rules.length) && <p className="text-sm text-muted-foreground">请先配置 <Link href="/admin/providers" className="text-primary">转换服务</Link> 和 <Link href="/admin/rules" className="text-primary">规则模板</Link>。</p>}
    <Field label="客户端格式" hint={targets.length ? "可选择服务上报的格式，也可填写自定义格式标识。" : "服务尚未上报支持格式，请确认所选格式受该转换服务支持。"}><input required className={inputClass} list="profile-targets" value={target} onChange={(event) => setTarget(event.target.value)} /><datalist id="profile-targets">{choices.map((value) => <option key={value} value={value} />)}</datalist></Field>
    <details><summary className="cursor-pointer text-sm font-medium">高级转换参数</summary><div className="mt-3"><Field label="转换参数 JSON"><textarea className={textareaClass} value={parameters} onChange={(event) => setParameters(event.target.value)} spellCheck={false} /></Field><label className="mt-3 flex items-center gap-2 text-sm"><input type="checkbox" checked={shortLink} onChange={(event) => setShortLink(event.target.checked)} />启用已配置的短链接服务</label></div></details>
    <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} className="accent-primary" />启用该分发订阅</label>{error && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{error}</p>}
    <div className="flex justify-end gap-2 border-t border-border pt-4"><Button type="button" variant="secondary" disabled={busy} onClick={onClose}>取消</Button><Button disabled={busy || !providerID || !ruleID}>{busy ? "保存中…" : "保存订阅"}</Button></div>
  </form>;
}

function ResourceSelection({ label, allLabel, all, setAll, items, selected, setSelected }: { label: string; allLabel: string; all: boolean; setAll: (value: boolean) => void; items: { id: string; name: string; detail: string }[]; selected: string[]; setSelected: (value: string[]) => void }) {
  return <fieldset className="space-y-2"><legend className="mb-2 text-sm font-medium">{label}</legend><label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={all} onChange={(event) => setAll(event.target.checked)} className="accent-primary" />{allLabel}</label><div className="max-h-44 space-y-1 overflow-y-auto rounded-lg border border-border p-2">{items.length ? items.map((item) => <label key={item.id} className={`flex items-center gap-2 rounded p-2 text-sm ${all ? "opacity-50" : "hover:bg-muted"}`}><input type="checkbox" checked={all || selected.includes(item.id)} disabled={all} onChange={(event) => setSelected(event.target.checked ? [...selected, item.id] : selected.filter((id) => id !== item.id))} className="accent-primary" /><span className="min-w-0 flex-1 break-words">{item.name}</span><span className="text-xs text-muted-foreground">{item.detail}</span></label>) : <p className="p-2 text-xs text-muted-foreground">暂无选项，请先添加来源或为节点设置分组。</p>}</div></fieldset>;
}
