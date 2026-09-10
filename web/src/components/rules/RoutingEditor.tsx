"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowDownToLine, Layers3, ListFilter, Redo2, Undo2 } from "lucide-react";
import { Button } from "@/components/ui/core";
import { GroupsEditor } from "./GroupsEditor";
import { RulesEditor } from "./RulesEditor";
import { getGroups, isMatch, keepMatchesLast, routingWarnings, RoutingValue } from "./routing-model";

export { validateRoutingDraft } from "./routing-model";

export function RoutingEditor({ value, onChange, disabled, onPendingChange }: { value: RoutingValue; onChange: (value: RoutingValue) => void; disabled?: boolean; onPendingChange?: (pending: boolean) => void }) {
  const [tab, setTab] = useState<"rules" | "groups">("rules");
  const [history, setHistory] = useState<RoutingValue[]>([]);
  const [future, setFuture] = useState<RoutingValue[]>([]);
  const [editVersion, setEditVersion] = useState(0);
  const [rulesPending, setRulesPending] = useState(false);
  const [groupsPending, setGroupsPending] = useState(false);
  const latestValue = useRef(value);
  const lastChange = useRef(value);
  const pending = rulesPending || groupsPending;
  const warnings = useMemo(() => value.format === "clash" ? routingWarnings(value) : [], [value]);
  const rules = Array.isArray(value.rules) ? value.rules : [];
  const matchIndex = rules.findIndex(isMatch);
  const groupsCount = getGroups(value).length;
  const matchesMisplaced = matchIndex >= 0 && matchIndex < rules.length - 1;

  useEffect(() => { onPendingChange?.(pending); }, [pending, onPendingChange]);
  useEffect(() => {
    // Applying advanced JSON in the parent invalidates row positions and drafts.
    if (value !== lastChange.current && value !== latestValue.current) {
      const previous = latestValue.current;
      setHistory((current) => [...current.slice(-19), previous]);
      setFuture([]); setEditVersion((current) => current + 1);
      setRulesPending(false); setGroupsPending(false);
    }
    latestValue.current = value;
  }, [value]);

  function commit(next: RoutingValue) {
    if (disabled) return;
    setHistory((current) => [...current.slice(-19), value]); setFuture([]);
    lastChange.current = next; onChange(next);
  }
  function undo() {
    const previous = history[history.length - 1];
    if (!previous || pending || disabled) return;
    setFuture((current) => [value, ...current]); setHistory((current) => current.slice(0, -1));
    setEditVersion((current) => current + 1); lastChange.current = previous; onChange(previous);
  }
  function redo() {
    const next = future[0];
    if (!next || pending || disabled) return;
    setHistory((current) => [...current.slice(-19), value]); setFuture((current) => current.slice(1));
    setEditVersion((current) => current + 1); lastChange.current = next; onChange(next);
  }

  if (value.format !== "clash") return <div className="space-y-3 rounded-xl border border-dashed border-border p-5"><h3 className="font-semibold">启用可视化规则编辑</h3><p className="text-sm leading-6 text-muted-foreground">这个模板尚未使用 Clash 路由结构。启用后可以用表格编辑规则和策略组，其他已有字段会保留。也可以在高级设置中继续编辑原始内容。</p><Button type="button" disabled={disabled} onClick={() => commit({ ...value, format: "clash", rules: Array.isArray(value.rules) && value.rules.length ? value.rules : ["MATCH,DIRECT"], groups: Array.isArray(value.groups) ? value.groups : [] })}>启用可视化编辑</Button></div>;

  return <section className="overflow-hidden rounded-xl border border-border bg-card/40" aria-label="可视化规则编辑器">
    <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/25 px-4 py-3"><div role="tablist" aria-label="规则编辑选项卡" className="flex gap-1 rounded-lg bg-muted/60 p-1"><button type="button" role="tab" aria-selected={tab === "rules"} aria-controls="routing-rules-panel" id="routing-rules-tab" className={`flex items-center gap-2 rounded-md px-3 py-2 text-sm transition-colors ${tab === "rules" ? "bg-background font-medium text-primary shadow-sm" : "text-muted-foreground hover:text-foreground"}`} onClick={() => setTab("rules")}><ListFilter className="h-4 w-4" />规则<span className="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">{rules.length.toLocaleString()}</span>{rulesPending && <span className="h-1.5 w-1.5 rounded-full bg-amber-500" aria-label="有未应用的编辑" />}</button><button type="button" role="tab" aria-selected={tab === "groups"} aria-controls="routing-groups-panel" id="routing-groups-tab" className={`flex items-center gap-2 rounded-md px-3 py-2 text-sm transition-colors ${tab === "groups" ? "bg-background font-medium text-primary shadow-sm" : "text-muted-foreground hover:text-foreground"}`} onClick={() => setTab("groups")}><Layers3 className="h-4 w-4" />策略组<span className="rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">{groupsCount}</span>{groupsPending && <span className="h-1.5 w-1.5 rounded-full bg-amber-500" aria-label="有未应用的编辑" />}</button></div><div className="flex items-center gap-1"><Button type="button" variant="ghost" disabled={disabled || pending || !history.length} onClick={undo} title="撤销上一步已应用的编辑"><Undo2 className="h-4 w-4" />撤销</Button><Button type="button" variant="ghost" disabled={disabled || pending || !future.length} onClick={redo} title="重做上一步编辑"><Redo2 className="h-4 w-4" />重做</Button></div></div>
    <div className="space-y-4 p-4 sm:p-5">
      {pending && <p role="status" className="rounded-lg border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-xs leading-5 text-amber-800 dark:text-amber-200">正在编辑{rulesPending ? "规则" : ""}{rulesPending && groupsPending ? "和" : ""}{groupsPending ? "策略组" : ""}，请先「应用」或「取消」当前编辑，再保存模板。切换选项卡会保留尚未应用的内容。</p>}
      {warnings.length > 0 && <div className="space-y-2 rounded-lg border border-amber-500/20 bg-amber-500/5 px-3 py-3 text-xs leading-5 text-muted-foreground">{warnings.map((warning) => <p key={warning}>{warning}</p>)}{matchesMisplaced && <Button type="button" variant="secondary" disabled={disabled || pending} onClick={() => commit({ ...value, rules: keepMatchesLast(rules) })}><ArrowDownToLine className="h-4 w-4" />将 MATCH 移至末尾</Button>}</div>}
      <div id="routing-rules-panel" role="tabpanel" aria-labelledby="routing-rules-tab" hidden={tab !== "rules"}><RulesEditor key={`rules-${editVersion}`} value={value} onChange={commit} disabled={disabled} onPendingChange={setRulesPending} /></div>
      <div id="routing-groups-panel" role="tabpanel" aria-labelledby="routing-groups-tab" hidden={tab !== "groups"}><GroupsEditor key={`groups-${editVersion}`} value={value} onChange={commit} disabled={disabled} onPendingChange={setGroupsPending} /></div>
    </div>
  </section>;
}

export default RoutingEditor;
