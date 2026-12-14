import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowDown, ArrowUp, Check, Globe2, Pencil, Plus, Trash2, X } from "lucide-react";
import {
  Button,
  Card,
  Collapsible,
  FormField,
  Input,
  RollingNumberInput,
  SelectMenu,
} from "@nayaccr/ui";
import {
  BUILTIN_POLICIES,
  countGroupReferences,
  getGroups,
  parseRule,
  renameGroup,
  replaceRulePolicy,
  type RoutingGroup,
  type RoutingValue,
  validateRoutingDraft,
} from "./routing-model";

const GROUP_TYPES = [
  { value: "select", name: "手动选择", hint: "在客户端手动切换候选节点或策略。" },
  { value: "url-test", name: "自动测速", hint: "根据测速结果自动选择低延迟节点。" },
  { value: "fallback", name: "故障转移", hint: "依次使用第一个可用候选，顺序决定优先级。" },
  { value: "load-balance", name: "负载均衡", hint: "把连接分配给多个可用候选。" },
];

const REGIONS = [
  { code: "HK", name: "香港" },
  { code: "TW", name: "台湾" },
  { code: "JP", name: "日本" },
  { code: "SG", name: "新加坡" },
  { code: "US", name: "美国" },
  { code: "KR", name: "韩国" },
  { code: "GB", name: "英国" },
  { code: "DE", name: "德国" },
];

type GroupDraft = {
  originalName: string | null;
  original: RoutingGroup | null;
  name: string;
  type: string;
  proxies: string[];
  nodeMode: string;
  regions: string;
  nodesPosition: number;
  url: string;
  interval: number | "";
  tolerance: number | "";
  addPolicy: string;
};

export function GroupsEditor({
  value,
  onChange,
  disabled,
  onPendingChange,
}: {
  value: RoutingValue;
  onChange: (value: RoutingValue) => void;
  disabled?: boolean;
  onPendingChange?: (pending: boolean) => void;
}) {
  const groups = useMemo(() => getGroups(value), [value]);
  const [editing, setEditing] = useState<GroupDraft | null>(null);
  const [deleting, setDeleting] = useState<string | null>(null);
  const [replacement, setReplacement] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const editorRef = useRef<HTMLDivElement>(null);
  const mutationDisabled = disabled || editing !== null || deleting !== null;
  const candidates = [...groups.map((group) => group.name), ...BUILTIN_POLICIES].filter(
    (name) => name !== editing?.originalName && name !== editing?.name
  );

  const referenceCounts = useMemo(() => {
    const counts = new Map(groups.map((group) => [group.name, { rules: 0, groups: 0 }]));
    for (const rule of Array.isArray(value.rules) ? value.rules : []) {
      const count = counts.get(parseRule(rule).policy);
      if (count) count.rules++;
    }
    for (const group of groups) {
      for (const candidate of new Set(Array.isArray(group.proxies) ? group.proxies : [])) {
        const count = counts.get(candidate);
        if (count && candidate !== group.name) count.groups++;
      }
    }
    return counts;
  }, [groups, value.rules]);

  useEffect(() => {
    onPendingChange?.(editing !== null || deleting !== null);
  }, [editing, deleting, onPendingChange]);

  function startEdit(group: RoutingGroup | null) {
    if (editing || deleting) {
      setError("请先应用或取消当前策略组编辑。");
      return;
    }
    const proxies = Array.isArray(group?.proxies) ? [...group.proxies] : [];
    setEditing({
      originalName: group?.name ?? null,
      original: group,
      name: group?.name ?? "",
      type: group?.type ?? "select",
      proxies,
      nodeMode: group?.include_all_nodes
        ? "all"
        : Array.isArray(group?.regions) && group.regions.length
          ? "regions"
          : group
            ? "none"
            : "all",
      regions: Array.isArray(group?.regions) ? group.regions.join(", ") : "",
      nodesPosition: typeof group?.nodes_position === "number" ? group.nodes_position : proxies.length,
      url: typeof group?.url === "string" ? group.url : "",
      interval: group?.interval == null ? "" : Number(group.interval),
      tolerance: group?.tolerance == null ? "" : Number(group.tolerance),
      addPolicy: "",
    });
    setDeleting(null);
    setError("");
    setNotice("");
    window.setTimeout(() => editorRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }), 0);
  }

  function update(change: Partial<GroupDraft>) {
    setEditing((current) => (current ? { ...current, ...change } : current));
    setError("");
  }

  function changeType(type: string) {
    if (!editing) return;
    update({
      type,
      ...(type !== "select" && !editing.url ? { url: "https://www.gstatic.com/generate_204" } : {}),
      ...(type !== "select" && editing.interval === "" ? { interval: 300 } : {}),
    });
  }

  function updateProxies(proxies: string[]) {
    if (editing) update({ proxies, nodesPosition: Math.min(editing.nodesPosition, proxies.length) });
  }

  function groupErrors(candidate: RoutingValue) {
    return validateRoutingDraft({ ...candidate, format: "clash", rules: ["MATCH,DIRECT"] });
  }

  function save() {
    if (!editing) return;
    const name = editing.name.trim();
    if (!name || /[,`\r\n]/.test(name) || BUILTIN_POLICIES.includes(name)) {
      setError("请填写策略组名称，不可使用内置策略名、逗号、换行或反引号。");
      return;
    }
    if (groups.some((group) => group.name === name && group.name !== editing.originalName)) {
      setError("已有同名策略组，请使用其他名称。");
      return;
    }
    const regions = [
      ...new Set(
        editing.regions
          .split(/[\s,，]+/)
          .filter(Boolean)
          .map((region) => region.toUpperCase())
      ),
    ];
    if (editing.nodeMode === "regions" && (!regions.length || regions.some((region) => !/^[A-Z]{2}$/.test(region)))) {
      setError("请选择至少一个地区，地区代码须为两位字母，如 HK、TW、JP。");
      return;
    }
    for (const [label, amount] of [
      ["测速间隔", editing.interval],
      ["容差", editing.tolerance],
    ] as const) {
      if (amount !== "" && (!Number.isSafeInteger(Number(amount)) || Number(amount) < 0)) {
        setError(`${label}必须为非负整数。`);
        return;
      }
    }
    if (!editing.proxies.length && editing.nodeMode === "none") {
      setError("请添加候选策略，或选择动态节点范围。");
      return;
    }
    const group: RoutingGroup = {
      ...editing.original,
      name,
      type: editing.type,
      proxies: editing.proxies,
      include_all_nodes: editing.nodeMode === "all",
      regions: editing.nodeMode === "regions" ? regions : [],
      nodes_position: editing.nodesPosition,
      url: editing.url.trim(),
      interval: editing.interval !== "" ? Number(editing.interval) : 0,
      tolerance: editing.tolerance !== "" ? Number(editing.tolerance) : 0,
    };
    let next =
      editing.originalName && editing.originalName !== name
        ? renameGroup(value, editing.originalName, name)
        : { ...value };
    // Preserve nonstandard group records and every field not edited here.
    const existing = Array.isArray(next.groups) ? next.groups : [];
    next = {
      ...next,
      groups: editing.originalName
        ? existing.map((item) => (item && typeof item === "object" && item.name === name ? group : item))
        : [...existing, group],
    };
    const errors = groupErrors(next);
    if (errors.length) {
      setError(errors[0]);
      return;
    }
    onChange(next);
    setEditing(null);
    setError("");
    setNotice(
      editing.originalName && editing.originalName !== name
        ? "策略组已改名，关联规则与其他策略组的引用已同步更新。"
        : "策略组已更新到草稿，保存模板后生效。"
    );
  }

  function remove() {
    if (!deleting) return;
    const references = countGroupReferences(value, deleting);
    if ((references.rules || references.groups) && !replacement) {
      setError("这个策略组仍被引用，请先选择替代策略。");
      return;
    }
    const next = {
      ...value,
      rules: Array.isArray(value.rules)
        ? value.rules.map((rule) => (replacement ? replaceRulePolicy(rule, deleting, replacement) : rule))
        : value.rules,
      groups: Array.isArray(value.groups)
        ? value.groups
            .filter((item) => !(item && typeof item === "object" && item.name === deleting))
            .map((item) => {
              if (!item || typeof item !== "object" || !Array.isArray(item.proxies)) return item;
              return { ...item, proxies: item.proxies.map((name: unknown) => (name === deleting ? replacement : name)) };
            })
        : value.groups,
    };
    const errors = groupErrors(next);
    if (errors.length) {
      setError(errors[0]);
      return;
    }
    onChange(next);
    setDeleting(null);
    setEditing(null);
    setError("");
    setNotice(
      references.rules || references.groups
        ? `已删除策略组，并将引用切换为「${replacement}」。`
        : "策略组已从草稿删除，可使用撤销恢复。"
    );
  }

  const groupTypeOptions = useMemo(() => {
    const base = GROUP_TYPES.map((type) => ({
      value: type.value,
      label: `${type.name} · ${type.value}`,
      description: type.hint,
    }));
    if (editing && !GROUP_TYPES.some((type) => type.value === editing.type)) {
      return [{ value: editing.type, label: `${editing.type}（暂不支持）` }, ...base];
    }
    return base;
  }, [editing]);

  const nodeModeOptions = useMemo(
    () => [
      { value: "all", label: "全部授权节点" },
      { value: "regions", label: "指定地区的授权节点" },
      { value: "none", label: "仅使用左侧候选策略" },
    ],
    []
  );

  return (
    <div ref={editorRef} className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="font-semibold">策略组</h3>
          <p className="mt-1 text-xs leading-5 text-muted-foreground">
            用策略组决定如何选择节点。候选策略按顺序显示，动态节点来自当前分发订阅的授权节点池。
          </p>
        </div>
        <Button type="button" disabled={mutationDisabled} onClick={() => startEdit(null)}>
          <Plus className="h-4 w-4" />
          添加策略组
        </Button>
      </div>

      {editing && (
        <div className="space-y-4 rounded-xl border border-primary/30 bg-primary/5 p-4" aria-label="编辑策略组">
          <div className="flex items-center justify-between">
            <h4 className="font-semibold">
              {editing.originalName ? `编辑 · ${editing.originalName}` : "添加策略组"}
            </h4>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="关闭策略组编辑"
              disabled={disabled}
              onClick={() => setEditing(null)}
            >
              <X className="h-4 w-4" />
            </Button>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <FormField
              label="策略组名称"
              hint={
                editing.originalName
                  ? "改名时会同步更新规则与其他策略组中的引用。"
                  : "在规则的「目标策略」中使用这个名称。"
              }
            >
              <Input
                autoFocus
                value={editing.name}
                disabled={disabled}
                onChange={(event) => update({ name: event.target.value })}
                placeholder="例如：流媒体 / 日本节点"
              />
            </FormField>
            <FormField label="选择方式" hint={GROUP_TYPES.find((type) => type.value === editing.type)?.hint}>
              <SelectMenu
                ariaLabel="选择方式"
                fullWidth
                searchable={false}
                value={editing.type}
                disabled={disabled}
                options={groupTypeOptions}
                onValueChange={changeType}
              />
            </FormField>
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <div className="space-y-3 rounded-lg border border-border/80 bg-background/60 p-3">
              <h5 className="text-sm font-medium">候选策略</h5>
              <p className="text-xs leading-5 text-muted-foreground">
                添加 DIRECT、REJECT 或其他策略组；顺序决定客户端默认选择。
              </p>
              <div className="flex gap-2">
                <div className="min-w-0 flex-1">
                  <SelectMenu
                    ariaLabel="添加候选策略"
                    fullWidth
                    placeholder="选择候选策略…"
                    value={editing.addPolicy}
                    disabled={disabled}
                    options={candidates
                      .filter((name) => !editing.proxies.includes(name))
                      .map((name) => ({ value: name, label: name }))}
                    onValueChange={(addPolicy) => update({ addPolicy })}
                  />
                </div>
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled || !editing.addPolicy}
                  onClick={() => update({ proxies: [...editing.proxies, editing.addPolicy], addPolicy: "" })}
                >
                  <Plus className="h-4 w-4" />
                  <span className="sr-only">加入候选</span>
                </Button>
              </div>
              <ol className="max-h-64 space-y-1 overflow-y-auto">
                {editing.proxies.map((policy, index) => (
                  <li key={`${policy}-${index}`} className="flex items-center gap-2 rounded-lg bg-muted/50 p-2">
                    <span className="w-5 shrink-0 font-mono text-xs text-muted-foreground">{index + 1}</span>
                    <span className="min-w-0 flex-1 break-words text-xs">{policy}</span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`上移 ${policy}`}
                      className="h-7 w-7 shrink-0"
                      disabled={disabled || index === 0}
                      onClick={() => {
                        const next = [...editing.proxies];
                        [next[index - 1], next[index]] = [next[index], next[index - 1]];
                        updateProxies(next);
                      }}
                    >
                      <ArrowUp className="h-3 w-3" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`下移 ${policy}`}
                      className="h-7 w-7 shrink-0"
                      disabled={disabled || index === editing.proxies.length - 1}
                      onClick={() => {
                        const next = [...editing.proxies];
                        [next[index + 1], next[index]] = [next[index], next[index + 1]];
                        updateProxies(next);
                      }}
                    >
                      <ArrowDown className="h-3 w-3" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`移除候选 ${policy}`}
                      className="h-7 w-7 shrink-0"
                      disabled={disabled}
                      onClick={() => updateProxies(editing.proxies.filter((_, position) => position !== index))}
                    >
                      <X className="h-3 w-3" />
                    </Button>
                  </li>
                ))}
              </ol>
              {!editing.proxies.length && (
                <p className="py-2 text-xs text-muted-foreground">尚未添加固定候选，可只使用动态节点。</p>
              )}
            </div>

            <div className="space-y-3 rounded-lg border border-border/80 bg-background/60 p-3">
              <FormField label="动态节点范围">
                <SelectMenu
                  ariaLabel="动态节点范围"
                  fullWidth
                  searchable={false}
                  value={editing.nodeMode}
                  disabled={disabled}
                  options={nodeModeOptions}
                  onValueChange={(nodeMode) => update({ nodeMode })}
                />
              </FormField>

              {editing.nodeMode === "regions" && (
                <>
                  <FormField label="地区代码" hint="使用两位代码，用逗号分隔；也可手动填写其他地区。">
                    <Input
                      value={editing.regions}
                      disabled={disabled}
                      onChange={(event) => update({ regions: event.target.value })}
                      placeholder="HK, TW, JP"
                    />
                  </FormField>
                  <div className="flex flex-wrap gap-1.5">
                    {REGIONS.map((region) => {
                      const codes = editing.regions
                        .toUpperCase()
                        .split(/[\s,，]+/)
                        .filter(Boolean);
                      const active = codes.includes(region.code);
                      return (
                        <button
                          key={region.code}
                          type="button"
                          disabled={disabled}
                          aria-pressed={active}
                          className={`rounded-md border px-2 py-1 text-xs transition-colors ${
                            active
                              ? "border-primary/40 bg-primary/10 text-primary"
                              : "border-border bg-background hover:bg-muted"
                          }`}
                          onClick={() =>
                            update({
                              regions: (active
                                ? codes.filter((code) => code !== region.code)
                                : [...codes, region.code]
                              ).join(", "),
                            })
                          }
                        >
                          {region.name} · {region.code}
                        </button>
                      );
                    })}
                  </div>
                </>
              )}

              {editing.nodeMode !== "none" && (
                <FormField label="动态节点插入位置" hint="客户端通常默认选中第一个候选。节点排序沿用当前分发订阅。">
                  <SelectMenu
                    ariaLabel="动态节点插入位置"
                    fullWidth
                    searchable={false}
                    value={String(Math.min(editing.nodesPosition, editing.proxies.length))}
                    disabled={disabled}
                    options={Array.from({ length: editing.proxies.length + 1 }, (_, index) => ({
                      value: String(index),
                      label: index === 0 ? "放在所有候选之前" : `放在「${editing.proxies[index - 1]}」之后`,
                    }))}
                    onValueChange={(pos) => update({ nodesPosition: Number(pos) })}
                  />
                </FormField>
              )}

              <p className="text-xs leading-5 text-muted-foreground">
                地区没有可用节点时，保留固定候选；如果两者都为空则使用 REJECT。可添加 DIRECT 或其他策略组作为后备。
              </p>
            </div>
          </div>

          <Collapsible title="测速设置" defaultOpen={editing.type !== "select"} className="bg-background/60">
            <div className="grid gap-3 sm:grid-cols-[minmax(220px,1fr)_165px_165px]">
              <FormField label="测速 URL">
                <Input
                  type="url"
                  value={editing.url}
                  disabled={disabled}
                  onChange={(event) => update({ url: event.target.value })}
                  placeholder="https://www.gstatic.com/generate_204"
                />
              </FormField>
              <FormField label="测速间隔（秒）">
                <RollingNumberInput
                  ariaLabel="测速间隔（秒）"
                  min={0}
                  step={1}
                  allowEmpty
                  value={editing.interval}
                  disabled={disabled}
                  placeholder="300"
                  onValueChange={(interval) => update({ interval })}
                />
              </FormField>
              <FormField label="切换容差（毫秒）">
                <RollingNumberInput
                  ariaLabel="切换容差（毫秒）"
                  min={0}
                  step={1}
                  allowEmpty
                  value={editing.tolerance}
                  disabled={disabled}
                  placeholder="50"
                  onValueChange={(tolerance) => update({ tolerance })}
                />
              </FormField>
            </div>
          </Collapsible>

          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" disabled={disabled} onClick={() => setEditing(null)}>
              取消
            </Button>
            <Button type="button" disabled={disabled} onClick={save}>
              <Check className="h-4 w-4" />
              应用策略组
            </Button>
          </div>
        </div>
      )}

      {deleting &&
        (() => {
          const references = countGroupReferences(value, deleting);
          return (
            <div className="space-y-3 rounded-lg border border-destructive/30 bg-destructive/5 p-4">
              <h4 className="text-sm font-semibold">删除「{deleting}」</h4>
              <p className="text-xs leading-5 text-muted-foreground">
                {references.rules || references.groups
                  ? `仍有 ${references.rules.toLocaleString()} 条规则和 ${references.groups} 个策略组引用它。选择替代策略后，引用会一并更新。`
                  : "此组没有被其他规则或策略组引用。删除后可以撤销恢复。"}
              </p>
              {(references.rules > 0 || references.groups > 0) && (
                <FormField label="替代策略" className="max-w-sm">
                  <SelectMenu
                    ariaLabel="替代策略"
                    fullWidth
                    placeholder="选择替代策略…"
                    value={replacement}
                    disabled={disabled}
                    options={[...groups.map((group) => group.name), ...BUILTIN_POLICIES]
                      .filter((name) => name !== deleting)
                      .map((name) => ({ value: name, label: name }))}
                    onValueChange={setReplacement}
                  />
                </FormField>
              )}
              <div className="flex justify-end gap-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={disabled}
                  onClick={() => {
                    setDeleting(null);
                    setError("");
                  }}
                >
                  取消
                </Button>
                <Button
                  type="button"
                  variant="destructive"
                  disabled={disabled || (!!(references.rules || references.groups) && !replacement)}
                  onClick={remove}
                >
                  <Trash2 className="h-4 w-4" />
                  删除策略组
                </Button>
              </div>
            </div>
          );
        })()}

      {error && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="rounded-lg border border-primary/20 bg-primary/10 p-3 text-sm text-primary">
          {notice}
        </p>
      )}

      <div className="grid gap-3 lg:grid-cols-2">
        {groups.map((group, index) => {
          const refs = referenceCounts.get(group.name) ?? { rules: 0, groups: 0 };
          const proxies = Array.isArray(group.proxies) ? group.proxies : [];
          const dynamic = group.include_all_nodes || (Array.isArray(group.regions) && group.regions.length);
          const position = typeof group.nodes_position === "number" ? group.nodes_position : proxies.length;
          const choices: { text: string; dynamic?: boolean }[] = proxies.map((text) => ({ text }));
          if (dynamic) {
            choices.splice(position, 0, {
              text: group.include_all_nodes ? "全部授权节点" : `地区节点 · ${group.regions?.join(" / ")}`,
              dynamic: true,
            });
          }
          return (
            <Card key={`${group.name}-${index}`} className="space-y-3 border-border/80 bg-card/65 p-4">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <h4 className="break-words font-medium">{group.name}</h4>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {GROUP_TYPES.find((type) => type.value === group.type)?.name ?? group.type} ·{" "}
                    {refs.rules.toLocaleString()} 条规则引用
                    {refs.groups > 0 ? ` · ${refs.groups} 个策略组引用` : ""}
                  </p>
                </div>
                <div className="flex gap-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`编辑策略组 ${group.name}`}
                    className="h-8 w-8"
                    disabled={mutationDisabled}
                    onClick={() => startEdit(group)}
                  >
                    <Pencil className="h-3.5 w-3.5" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={`删除策略组 ${group.name}`}
                    className="h-8 w-8"
                    disabled={mutationDisabled}
                    onClick={() => {
                      setDeleting(group.name);
                      setReplacement("");
                      setEditing(null);
                      setError("");
                      setNotice("");
                      window.setTimeout(
                        () => editorRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }),
                        0
                      );
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {choices.map((choice, cIdx) => (
                  <span
                    key={`${choice.text}-${cIdx}`}
                    className={`inline-flex max-w-full items-center gap-1 break-words rounded-md border px-2 py-1 text-xs ${
                      choice.dynamic
                        ? "border-primary/20 bg-primary/5 text-primary"
                        : "border-border bg-muted/40"
                    }`}
                  >
                    {choice.dynamic && <Globe2 className="h-3 w-3 shrink-0" />}
                    <span className="text-[10px] opacity-60">{cIdx + 1}.</span>
                    {choice.text}
                  </span>
                ))}
              </div>
              {!choices.length && <p className="text-xs text-amber-700 dark:text-amber-300">当前没有候选策略。</p>}
            </Card>
          );
        })}
      </div>
      {!groups.length && (
        <div className="rounded-xl border border-dashed border-border p-10 text-center text-sm text-muted-foreground">
          添加策略组，将当前节点池按地区或用途组织起来。
        </div>
      )}
    </div>
  );
}
