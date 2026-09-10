"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Copy, FileInput, Pencil, Plus, Search, Trash2, X } from "lucide-react";
import { Button, Field, IconButton, inputClass, textareaClass } from "@/components/ui/core";
import { BUILTIN_POLICIES, getGroups, insertRules, isMatch, keepMatchesLast, moveRule, parseRule, readBulkRules, replaceRulePolicy, RoutingValue, RULE_TYPES, SUBCONVERTER_RULE_TYPES } from "./routing-model";

const PAGE_SIZE = 50;
type EditState = { index: number | null; type: string; content: string; policy: string; noResolve: boolean; raw: string; rawMode: boolean; atStart: boolean };

export function RulesEditor({ value, onChange, disabled, onPendingChange }: { value: RoutingValue; onChange: (value: RoutingValue) => void; disabled?: boolean; onPendingChange?: (pending: boolean) => void }) {
  const rules = useMemo(() => Array.isArray(value.rules) ? value.rules : [], [value.rules]);
  const parsed = useMemo(() => rules.map(parseRule), [rules]);
  const policies = useMemo(() => [...new Set([...getGroups(value).map((group) => group.name), ...BUILTIN_POLICIES])], [value]);
  const [search, setSearch] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [policyFilter, setPolicyFilter] = useState("");
  const [page, setPage] = useState(0);
  const [editing, setEditing] = useState<EditState | null>(null);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [bulkText, setBulkText] = useState("");
  const [bulkAtStart, setBulkAtStart] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [batchPolicy, setBatchPolicy] = useState("");
  const editorRef = useRef<HTMLDivElement>(null);
  const filtered = useMemo(() => {
    const query = search.trim().toLocaleLowerCase();
    return parsed.map((rule, index) => ({ ...rule, index })).filter((rule) => (!query || rule.raw.toLocaleLowerCase().includes(query)) && (!typeFilter || rule.type === typeFilter) && (!policyFilter || rule.policy === policyFilter));
  }, [parsed, search, typeFilter, policyFilter]);
  const maxPage = Math.max(0, Math.ceil(filtered.length / PAGE_SIZE) - 1);
  const currentPage = Math.min(page, maxPage);
  const visible = filtered.slice(currentPage * PAGE_SIZE, (currentPage + 1) * PAGE_SIZE);
  const types = [...new Set(parsed.map((rule) => rule.type))].sort();
  const firstMatch = parsed.findIndex((rule) => rule.type === "MATCH");
  const mutationDisabled = disabled || editing !== null || (bulkOpen && !!bulkText.trim());
  useEffect(() => { onPendingChange?.(editing !== null || (bulkOpen && !!bulkText.trim())); }, [editing, bulkOpen, bulkText, onPendingChange]);

  function commit(next: unknown[], message?: string) { onChange({ ...value, rules: next }); setSelected(new Set()); setError(""); setNotice(message ?? ""); }
  function startEdit(index: number | null) {
    if (editing || (bulkOpen && bulkText.trim())) { setError("请先应用或取消当前编辑，再编辑其他规则。"); return; }
    const source = index === null ? null : parsed[index];
    setEditing({ index, type: source?.type ?? "DOMAIN-SUFFIX", content: source?.content ?? "", policy: source?.policy || policies[0] || "DIRECT", noResolve: source?.noResolve ?? false, raw: source?.raw ?? "", rawMode: source ? !source.structured : false, atStart: true });
    setError(""); setNotice(""); setBulkOpen(false);
    window.setTimeout(() => editorRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }), 0);
  }
  function updateEdit(change: Partial<EditState>) { setEditing((current) => current ? { ...current, ...change } : current); setError(""); }
  function currentRaw(edit: EditState) { return edit.type === "MATCH" ? `MATCH,${edit.policy}` : [edit.type, edit.content.trim(), edit.policy, ...(edit.noResolve ? ["no-resolve"] : [])].join(","); }
  function toggleRaw(rawMode: boolean) {
    if (!editing) return;
    if (rawMode) updateEdit({ rawMode: true, raw: currentRaw(editing) });
    else {
      const rule = parseRule(editing.raw);
      if (!rule.structured) { setError("这条规则需要原文编辑；高级逻辑和未知类型会完整保留。"); return; }
      updateEdit({ rawMode: false, type: rule.type, content: rule.content, policy: rule.policy, noResolve: rule.noResolve });
    }
  }
  function saveRule() {
    if (!editing) return;
    const source = editing.rawMode ? editing.raw.trim() : currentRaw(editing);
    const parsedSource = parseRule(source);
    if (!parsedSource.valid) { setError("规则格式无效。普通规则为「类型,匹配内容,策略」，兜底规则为「MATCH,策略」。"); return; }
    if (!policies.includes(parsedSource.policy)) { setError(`策略「${parsedSource.policy}」不存在，请先添加策略组或选择现有策略。`); return; }
    if (!editing.rawMode && editing.type !== "MATCH" && (!editing.content.trim() || /[,\r\n]/.test(editing.content))) { setError("请填写单个匹配内容。复杂逻辑表达式请使用原文模式。"); return; }
    try {
      if (editing.index === null) commit(insertRules(rules, [source], editing.atStart), "规则已加入草稿，保存模板后生效。");
      else {
        const next = [...rules]; next[editing.index] = source;
        if (next.filter(isMatch).length > 1) throw new Error("已有 MATCH 兜底规则，请编辑现有 MATCH，或选择其他规则类型。");
        commit(parsedSource.type === "MATCH" ? keepMatchesLast(next) : next, "规则已更新到草稿。");
      }
      setEditing(null);
    } catch (reason) { setError(reason instanceof Error ? reason.message : "无法保存规则。"); }
  }
  function addBulk() {
    const incoming = readBulkRules(bulkText);
    if (!incoming.length) { setError("请粘贴至少一条规则，每行一条。"); return; }
    const invalid = incoming.findIndex((rule) => { const parsedRule = parseRule(rule); return !parsedRule.valid || !policies.includes(parsedRule.policy); });
    if (invalid >= 0) { setError(`粘贴内容第 ${invalid + 1} 条格式无效或策略不存在，请检查「${incoming[invalid].slice(0, 110)}」。`); return; }
    try { commit(insertRules(rules, incoming, bulkAtStart), `已加入 ${incoming.length.toLocaleString()} 条规则；MATCH 会留在末尾。`); setBulkText(""); setBulkOpen(false); }
    catch (reason) { setError(reason instanceof Error ? reason.message : "无法加入规则。"); }
  }
  function duplicate(index: number) {
    if (mutationDisabled) return;
    if (isMatch(rules[index])) { setError("MATCH 只需要一条，请直接编辑它的策略。"); return; }
    const next = [...rules]; next.splice(index + 1, 0, rules[index]); commit(next, `已复制第 ${index + 1} 条规则。`);
  }
  function remove(index: number) {
    if (mutationDisabled) return;
    commit(rules.filter((_, position) => position !== index), "规则已从草稿删除，可使用上方撤销恢复。");
    if (editing) setEditing(null);
  }
  function setSelectedPolicy() {
    if (!batchPolicy || !selected.size || mutationDisabled) return;
    if ([...selected].some((index) => !parsed[index]?.valid)) { setError("所选规则包含无法解析的原文，请先修正规则，再批量修改策略。"); return; }
    commit(rules.map((rule, index) => selected.has(index) ? replaceRulePolicy(rule, parseRule(rule).policy, batchPolicy) : rule), `已修改 ${selected.size} 条规则的策略。`);
  }
  function rowAction(index: number, action: string) {
    if (mutationDisabled) return;
    if (action === "delete") { remove(index); return; }
    const destination = action === "up" ? index - 1 : action === "down" ? index + 1 : action === "first" ? 0 : rules.length;
    commit(moveRule(rules, index, destination));
  }

  return <div className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3"><div><h3 className="font-semibold">分流规则</h3><p className="mt-1 text-xs leading-5 text-muted-foreground">从上到下匹配，先命中的规则决定流量去向。新增规则默认放在最前面。</p></div><div className="flex gap-2"><Button type="button" variant="secondary" disabled={mutationDisabled} onClick={() => { setBulkOpen(!bulkOpen); setEditing(null); setError(""); }}><FileInput className="h-4 w-4" />批量粘贴</Button><Button type="button" disabled={mutationDisabled} onClick={() => startEdit(null)}><Plus className="h-4 w-4" />添加规则</Button></div></div>
    {editing && <div ref={editorRef} className="space-y-4 rounded-xl border border-primary/30 bg-primary/5 p-4" aria-label={editing.index === null ? "添加规则" : "编辑规则"}>
      <div className="flex items-center justify-between gap-3"><h4 className="text-sm font-semibold">{editing.index === null ? "添加规则" : `编辑第 ${editing.index + 1} 条规则`}</h4><div className="flex items-center gap-3"><label className="flex items-center gap-2 text-xs"><input type="checkbox" className="accent-primary" checked={editing.rawMode} disabled={disabled} onChange={(event) => toggleRaw(event.target.checked)} />原文模式</label><IconButton type="button" label="关闭规则编辑" disabled={disabled} onClick={() => setEditing(null)}><X className="h-4 w-4" /></IconButton></div></div>
      {editing.rawMode ? <Field label="规则原文" hint="完整保留逻辑表达式；这里只修改当前一条规则。"><textarea autoFocus className={`${textareaClass} min-h-24 font-mono text-xs`} value={editing.raw} disabled={disabled} onChange={(event) => updateEdit({ raw: event.target.value })} spellCheck={false} /></Field> : <div className="grid gap-3 md:grid-cols-[180px_minmax(180px,1fr)_minmax(180px,1fr)]"><Field label="规则类型"><select autoFocus className={inputClass} value={editing.type} disabled={disabled} onChange={(event) => updateEdit({ type: event.target.value, ...(event.target.value === "MATCH" ? { noResolve: false } : {}) })}>{RULE_TYPES.map((type) => <option key={type} value={type}>{type}{SUBCONVERTER_RULE_TYPES.includes(type) ? "" : " · 需兼容转换器"}</option>)}</select></Field><Field label="匹配内容"><input className={inputClass} value={editing.type === "MATCH" ? "所有未匹配的流量" : editing.content} disabled={disabled || editing.type === "MATCH"} onChange={(event) => updateEdit({ content: event.target.value })} placeholder={editing.type.includes("CIDR") ? "192.168.0.0/16" : "example.com"} /></Field><Field label="目标策略"><select className={inputClass} value={editing.policy} disabled={disabled} onChange={(event) => updateEdit({ policy: event.target.value })}>{!policies.includes(editing.policy) && <option value={editing.policy}>{editing.policy}（不存在）</option>}{policies.map((name) => <option key={name}>{name}</option>)}</select></Field><label className="flex items-center gap-2 text-xs md:col-span-3"><input type="checkbox" className="accent-primary" checked={editing.noResolve} disabled={disabled || editing.type === "MATCH"} onChange={(event) => updateEdit({ noResolve: event.target.checked })} />no-resolve<span className="text-muted-foreground">匹配 IP 规则时不主动解析域名</span></label></div>}
      <div className="flex flex-wrap items-center justify-between gap-3">{editing.index === null ? <label className="flex items-center gap-2 text-xs">插入位置<select className={`${inputClass} h-9 w-auto`} value={editing.atStart ? "start" : "end"} disabled={disabled} onChange={(event) => updateEdit({ atStart: event.target.value === "start" })}><option value="start">规则最前面</option><option value="end">规则末尾（MATCH 前）</option></select></label> : <span className="text-xs text-muted-foreground">保存模板前，所有修改均为草稿。</span>}<div className="flex gap-2"><Button type="button" variant="secondary" disabled={disabled} onClick={() => setEditing(null)}>取消</Button><Button type="button" disabled={disabled} onClick={saveRule}><Check className="h-4 w-4" />{editing.index === null ? "加入规则" : "应用修改"}</Button></div></div>
    </div>}
    {bulkOpen && <div className="space-y-3 rounded-xl border border-primary/30 bg-primary/5 p-4"><Field label="批量粘贴规则" hint="每行一条，支持 Clash 的 rules: 与「- 」列表前缀。会保留粘贴顺序；策略名称须已存在。"><textarea className={`${textareaClass} h-44 font-mono text-xs`} value={bulkText} disabled={disabled} onChange={(event) => setBulkText(event.target.value)} spellCheck={false} placeholder={'DOMAIN-SUFFIX,example.com,DIRECT\nIP-CIDR,10.0.0.0/8,DIRECT,no-resolve'} /></Field><div className="flex flex-wrap items-center justify-between gap-3"><label className="flex items-center gap-2 text-xs">插入位置<select className={`${inputClass} h-9 w-auto`} value={bulkAtStart ? "start" : "end"} disabled={disabled} onChange={(event) => setBulkAtStart(event.target.value === "start")}><option value="start">规则最前面</option><option value="end">规则末尾（MATCH 前）</option></select></label><div className="flex gap-2"><Button type="button" variant="secondary" disabled={disabled} onClick={() => setBulkOpen(false)}>取消</Button><Button type="button" disabled={disabled || !bulkText.trim()} onClick={addBulk}>加入草稿</Button></div></div></div>}
    {error && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{error}</p>}
    {notice && <p role="status" className="rounded-lg bg-primary/10 p-3 text-sm">{notice}</p>}
    <div className="grid gap-2 sm:grid-cols-[minmax(200px,1fr)_180px_220px]"><div className="relative"><Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-muted-foreground" /><input aria-label="搜索规则" className={`${inputClass} pl-9`} value={search} placeholder="搜索域名、IP、进程或策略…" onChange={(event) => { setSearch(event.target.value); setPage(0); }} /></div><select aria-label="按规则类型筛选" className={inputClass} value={typeFilter} onChange={(event) => { setTypeFilter(event.target.value); setPage(0); }}><option value="">所有规则类型</option>{types.map((type) => <option key={type}>{type}</option>)}</select><select aria-label="按策略筛选" className={inputClass} value={policyFilter} onChange={(event) => { setPolicyFilter(event.target.value); setPage(0); }}><option value="">所有目标策略</option>{[...new Set([...policies, ...parsed.map((rule) => rule.policy).filter(Boolean)])].map((name) => <option key={name}>{name}</option>)}</select></div>
    {selected.size > 0 && <div className="flex flex-wrap items-center gap-2 rounded-lg border border-primary/25 bg-primary/5 p-3 text-xs"><span className="mr-2">已选 {selected.size} 条</span><select aria-label="批量目标策略" className={`${inputClass} h-9 max-w-56`} value={batchPolicy} disabled={mutationDisabled} onChange={(event) => setBatchPolicy(event.target.value)}><option value="">选择目标策略</option>{policies.map((name) => <option key={name}>{name}</option>)}</select><Button type="button" variant="secondary" disabled={mutationDisabled || !batchPolicy} onClick={setSelectedPolicy}>修改策略</Button><Button type="button" variant="ghost" disabled={mutationDisabled} onClick={() => { commit(rules.filter((_, index) => !selected.has(index)), `已从草稿删除 ${selected.size} 条规则，可撤销恢复。`); setEditing(null); }}><Trash2 className="h-4 w-4" />删除所选</Button><Button type="button" variant="ghost" onClick={() => setSelected(new Set())}>取消选择</Button></div>}
    <div className="max-h-[62vh] overflow-auto rounded-xl border border-border"><table className="w-full min-w-[850px] border-collapse text-left text-sm"><thead className="sticky top-0 z-10 bg-muted text-xs text-muted-foreground"><tr><th className="w-10 px-3 py-3"><input type="checkbox" aria-label="选择本页全部规则" className="accent-primary" checked={visible.length > 0 && visible.every((rule) => selected.has(rule.index))} disabled={mutationDisabled || !visible.length} onChange={(event) => { const next = new Set(selected); visible.forEach((rule) => event.target.checked ? next.add(rule.index) : next.delete(rule.index)); setSelected(next); }} /></th><th className="w-16 px-2 py-3 font-medium">序号</th><th className="w-40 px-3 py-3 font-medium">类型</th><th className="px-3 py-3 font-medium">匹配内容</th><th className="min-w-36 px-3 py-3 font-medium">目标策略</th><th className="w-24 px-3 py-3 font-medium">no-resolve</th><th className="w-32 px-3 py-3 font-medium">操作</th></tr></thead><tbody className="divide-y divide-border/70">{visible.map((rule) => <tr key={rule.index} className={`${selected.has(rule.index) ? "bg-primary/5" : "bg-card/50"} hover:bg-muted/30`}><td className="px-3 py-2"><input type="checkbox" aria-label={`选择第 ${rule.index + 1} 条规则`} className="accent-primary" checked={selected.has(rule.index)} disabled={mutationDisabled} onChange={(event) => { const next = new Set(selected); if (event.target.checked) next.add(rule.index); else next.delete(rule.index); setSelected(next); }} /></td><td className="px-2 py-2 font-mono text-xs text-muted-foreground">{rule.index + 1}</td><td className="px-3 py-2"><span className={`inline-flex rounded-md px-2 py-1 font-mono text-[11px] ${rule.type === "MATCH" ? "bg-primary/10 text-primary" : "bg-muted"}`}>{rule.type}</span>{!rule.structured && <span className="mt-1 block text-[10px] text-muted-foreground">原文保留</span>}</td><td className="max-w-sm break-all px-3 py-2 font-mono text-xs"><span title={rule.content}>{rule.type === "MATCH" ? <span className="font-sans text-muted-foreground">所有未匹配的流量</span> : rule.content.length > 140 ? `${rule.content.slice(0, 140)}…` : rule.content}</span></td><td className="max-w-52 break-words px-3 py-2 text-xs">{rule.policy || <span className="text-destructive">请检查原文</span>}</td><td className="px-3 py-2 text-center text-xs text-muted-foreground">{rule.noResolve ? <Check className="mx-auto h-4 w-4 text-primary" aria-label="已启用" /> : "—"}</td><td className="px-2 py-2"><div className="flex items-center gap-1"><IconButton type="button" label={`编辑第 ${rule.index + 1} 条规则`} disabled={mutationDisabled} onClick={() => startEdit(rule.index)} className="h-8 w-8"><Pencil className="h-3.5 w-3.5" /></IconButton><IconButton type="button" label={`复制第 ${rule.index + 1} 条规则`} disabled={mutationDisabled || rule.type === "MATCH"} onClick={() => duplicate(rule.index)} className="h-8 w-8"><Copy className="h-3.5 w-3.5" /></IconButton><select aria-label={`第 ${rule.index + 1} 条规则的更多操作`} title="移动或删除规则" value="" disabled={mutationDisabled} className="focus-ring h-8 w-10 cursor-pointer rounded-lg border border-border bg-background px-1 text-xs disabled:opacity-40" onChange={(event) => rowAction(rule.index, event.target.value)}><option value="" disabled>···</option><option value="up" disabled={rule.index === 0 || rule.type === "MATCH"}>上移</option><option value="down" disabled={rule.index >= rules.length - 1 || (firstMatch >= 0 && rule.index >= firstMatch - 1) || rule.type === "MATCH"}>下移</option><option value="first" disabled={rule.index === 0 || rule.type === "MATCH"}>置顶</option><option value="last" disabled={rule.index === rules.length - 1}>移到末尾（MATCH 前）</option><option value="delete">删除</option></select></div></td></tr>)}{!visible.length && <tr><td colSpan={7} className="h-32 p-6 text-center text-sm text-muted-foreground">{rules.length ? "没有匹配的规则，试试其他筛选条件。" : "还没有规则，添加一条开始分流。"}</td></tr>}</tbody></table></div>
    <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground"><span>共 {rules.length.toLocaleString()} 条{filtered.length !== rules.length ? ` · 筛选出 ${filtered.length.toLocaleString()} 条` : ""} · 每页 {PAGE_SIZE} 条</span><div className="flex items-center gap-2"><Button type="button" variant="secondary" disabled={currentPage === 0} onClick={() => setPage(currentPage - 1)}>上一页</Button><label className="flex items-center gap-2"><span className="sr-only">跳转页码</span><input aria-label="页码" type="number" min={1} max={maxPage + 1} className={`${inputClass} h-9 w-20 text-center`} value={currentPage + 1} onChange={(event) => { const next = Number(event.target.value); if (Number.isInteger(next) && next >= 1) setPage(Math.min(next - 1, maxPage)); }} /><span>/ {maxPage + 1}</span></label><Button type="button" variant="secondary" disabled={currentPage >= maxPage} onClick={() => setPage(currentPage + 1)}>下一页</Button></div></div>
  </div>;
}
