import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Copy, FileInput, Pencil, Plus, Search, Trash2, X } from "lucide-react";
import {
  Badge,
  Button,
  Checkbox,
  FormField,
  Input,
  RollingNumberInput,
  SelectMenu,
  Switch,
  Textarea,
} from "@nayaccr/ui";
import {
  BUILTIN_POLICIES,
  getGroups,
  insertRules,
  isMatch,
  keepMatchesLast,
  moveRule,
  parseRule,
  readBulkRules,
  replaceRulePolicy,
  type RoutingValue,
  RULE_TYPES,
  SUBCONVERTER_RULE_TYPES,
} from "./routing-model";

const PAGE_SIZE = 50;
const ALL_VALUE = "__all__";

type EditState = {
  index: number | null;
  type: string;
  content: string;
  policy: string;
  noResolve: boolean;
  raw: string;
  rawMode: boolean;
  atStart: boolean;
};

export function RulesEditor({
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
  const rules = useMemo(() => (Array.isArray(value.rules) ? value.rules : []), [value.rules]);
  const parsed = useMemo(() => rules.map(parseRule), [rules]);
  const policies = useMemo(
    () => [...new Set([...getGroups(value).map((group) => group.name), ...BUILTIN_POLICIES])],
    [value]
  );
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
    return parsed
      .map((rule, index) => ({ ...rule, index }))
      .filter(
        (rule) =>
          (!query || rule.raw.toLocaleLowerCase().includes(query)) &&
          (!typeFilter || rule.type === typeFilter) &&
          (!policyFilter || rule.policy === policyFilter)
      );
  }, [parsed, search, typeFilter, policyFilter]);

  const maxPage = Math.max(0, Math.ceil(filtered.length / PAGE_SIZE) - 1);
  const currentPage = Math.min(page, maxPage);
  const visible = filtered.slice(currentPage * PAGE_SIZE, (currentPage + 1) * PAGE_SIZE);
  const types = useMemo(() => [...new Set(parsed.map((rule) => rule.type))].sort(), [parsed]);
  const firstMatch = parsed.findIndex((rule) => rule.type === "MATCH");
  const mutationDisabled = disabled || editing !== null || (bulkOpen && !!bulkText.trim());

  useEffect(() => {
    onPendingChange?.(editing !== null || (bulkOpen && !!bulkText.trim()));
  }, [editing, bulkOpen, bulkText, onPendingChange]);

  function commit(next: unknown[], message?: string) {
    onChange({ ...value, rules: next });
    setSelected(new Set());
    setError("");
    setNotice(message ?? "");
  }

  function startEdit(index: number | null) {
    if (editing || (bulkOpen && bulkText.trim())) {
      setError("请先应用或取消当前编辑，再编辑其他规则。");
      return;
    }
    const source = index === null ? null : parsed[index];
    setEditing({
      index,
      type: source?.type ?? "DOMAIN-SUFFIX",
      content: source?.content ?? "",
      policy: source?.policy || policies[0] || "DIRECT",
      noResolve: source?.noResolve ?? false,
      raw: source?.raw ?? "",
      rawMode: source ? !source.structured : false,
      atStart: true,
    });
    setError("");
    setNotice("");
    setBulkOpen(false);
    window.setTimeout(() => editorRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" }), 0);
  }

  function updateEdit(change: Partial<EditState>) {
    setEditing((current) => (current ? { ...current, ...change } : current));
    setError("");
  }

  function currentRaw(edit: EditState) {
    return edit.type === "MATCH"
      ? `MATCH,${edit.policy}`
      : [edit.type, edit.content.trim(), edit.policy, ...(edit.noResolve ? ["no-resolve"] : [])].join(",");
  }

  function toggleRaw(rawMode: boolean) {
    if (!editing) return;
    if (rawMode) {
      updateEdit({ rawMode: true, raw: currentRaw(editing) });
    } else {
      const rule = parseRule(editing.raw);
      if (!rule.structured) {
        setError("这条规则需要原文编辑；高级逻辑和未知类型会完整保留。");
        return;
      }
      updateEdit({
        rawMode: false,
        type: rule.type,
        content: rule.content,
        policy: rule.policy,
        noResolve: rule.noResolve,
      });
    }
  }

  function saveRule() {
    if (!editing) return;
    const source = editing.rawMode ? editing.raw.trim() : currentRaw(editing);
    const parsedSource = parseRule(source);
    if (!parsedSource.valid) {
      setError("规则格式无效。普通规则为「类型,匹配内容,策略」，兜底规则为「MATCH,策略」。");
      return;
    }
    if (!policies.includes(parsedSource.policy)) {
      setError(`策略「${parsedSource.policy}」不存在，请先添加策略组或选择现有策略。`);
      return;
    }
    if (
      !editing.rawMode &&
      editing.type !== "MATCH" &&
      (!editing.content.trim() || /[,\r\n]/.test(editing.content))
    ) {
      setError("请填写单个匹配内容。复杂逻辑表达式请使用原文模式。");
      return;
    }
    try {
      if (editing.index === null) {
        commit(insertRules(rules, [source], editing.atStart), "规则已加入草稿，保存模板后生效。");
      } else {
        const next = [...rules];
        next[editing.index] = source;
        if (next.filter(isMatch).length > 1) {
          throw new Error("已有 MATCH 兜底规则，请编辑现有 MATCH，或选择其他规则类型。");
        }
        commit(parsedSource.type === "MATCH" ? keepMatchesLast(next) : next, "规则已更新到草稿。");
      }
      setEditing(null);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "无法保存规则。");
    }
  }

  function addBulk() {
    const incoming = readBulkRules(bulkText);
    if (!incoming.length) {
      setError("请粘贴至少一条规则，每行一条。");
      return;
    }
    const invalid = incoming.findIndex((rule) => {
      const parsedRule = parseRule(rule);
      return !parsedRule.valid || !policies.includes(parsedRule.policy);
    });
    if (invalid >= 0) {
      setError(`粘贴内容第 ${invalid + 1} 条格式无效或策略不存在，请检查「${incoming[invalid].slice(0, 110)}」。`);
      return;
    }
    try {
      commit(
        insertRules(rules, incoming, bulkAtStart),
        `已加入 ${incoming.length.toLocaleString()} 条规则；MATCH 会留在末尾。`
      );
      setBulkText("");
      setBulkOpen(false);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "无法加入规则。");
    }
  }

  function duplicate(index: number) {
    if (mutationDisabled) return;
    if (isMatch(rules[index])) {
      setError("MATCH 只需要一条，请直接编辑它的策略。");
      return;
    }
    const next = [...rules];
    next.splice(index + 1, 0, rules[index]);
    commit(next, `已复制第 ${index + 1} 条规则。`);
  }

  function remove(index: number) {
    if (mutationDisabled) return;
    commit(
      rules.filter((_, position) => position !== index),
      "规则已从草稿删除，可使用上方撤销恢复。"
    );
    if (editing) setEditing(null);
  }

  function setSelectedPolicy() {
    if (!batchPolicy || !selected.size || mutationDisabled) return;
    if ([...selected].some((index) => !parsed[index]?.valid)) {
      setError("所选规则包含无法解析的原文，请先修正规则，再批量修改策略。");
      return;
    }
    commit(
      rules.map((rule, index) =>
        selected.has(index) ? replaceRulePolicy(rule, parseRule(rule).policy, batchPolicy) : rule
      ),
      `已修改 ${selected.size} 条规则的策略。`
    );
  }

  function rowAction(index: number, action: string) {
    if (mutationDisabled || !action) return;
    if (action === "delete") {
      remove(index);
      return;
    }
    const destination =
      action === "up" ? index - 1 : action === "down" ? index + 1 : action === "first" ? 0 : rules.length;
    commit(moveRule(rules, index, destination));
  }

  const ruleTypeOptions = useMemo(
    () =>
      RULE_TYPES.map((type) => ({
        value: type,
        label: type,
        description: SUBCONVERTER_RULE_TYPES.includes(type) ? undefined : "需兼容转换器",
      })),
    []
  );

  const editPolicyOptions = useMemo(() => {
    const items = policies.map((name) => ({ value: name, label: name }));
    if (editing && editing.policy && !policies.includes(editing.policy)) {
      return [{ value: editing.policy, label: `${editing.policy}（不存在）` }, ...items];
    }
    return items;
  }, [editing, policies]);

  const insertPosOptions = useMemo(
    () => [
      { value: "start", label: "规则最前面" },
      { value: "end", label: "规则末尾（MATCH 前）" },
    ],
    []
  );

  const typeFilterOptions = useMemo(
    () => [{ value: ALL_VALUE, label: "所有规则类型" }, ...types.map((type) => ({ value: type, label: type }))],
    [types]
  );

  const policyFilterOptions = useMemo(() => {
    const allPolicies = [...new Set([...policies, ...parsed.map((rule) => rule.policy).filter(Boolean)])];
    return [
      { value: ALL_VALUE, label: "所有目标策略" },
      ...allPolicies.map((name) => ({ value: name, label: name })),
    ];
  }, [parsed, policies]);

  const batchPolicyOptions = useMemo(
    () => policies.map((name) => ({ value: name, label: name })),
    [policies]
  );

  const allVisibleSelected = visible.length > 0 && visible.every((rule) => selected.has(rule.index));
  const someVisibleSelected = !allVisibleSelected && visible.some((rule) => selected.has(rule.index));

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h3 className="font-semibold">分流规则</h3>
          <p className="mt-1 text-xs leading-5 text-muted-foreground">
            从上到下匹配，先命中的规则决定流量去向。新增规则默认放在最前面。
          </p>
        </div>
        <div className="flex gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={mutationDisabled}
            onClick={() => {
              setBulkOpen(!bulkOpen);
              setEditing(null);
              setError("");
            }}
          >
            <FileInput className="h-4 w-4" />
            批量粘贴
          </Button>
          <Button type="button" disabled={mutationDisabled} onClick={() => startEdit(null)}>
            <Plus className="h-4 w-4" />
            添加规则
          </Button>
        </div>
      </div>

      {editing && (
        <div
          ref={editorRef}
          className="space-y-4 rounded-xl border border-primary/30 bg-primary/5 p-4"
          aria-label={editing.index === null ? "添加规则" : "编辑规则"}
        >
          <div className="flex items-center justify-between gap-3">
            <h4 className="text-sm font-semibold">
              {editing.index === null ? "添加规则" : `编辑第 ${editing.index + 1} 条规则`}
            </h4>
            <div className="flex items-center gap-3">
              <label className="flex items-center gap-2 text-xs font-medium">
                <Switch
                  checked={editing.rawMode}
                  disabled={disabled}
                  onCheckedChange={toggleRaw}
                  aria-label="原文模式"
                />
                <span>原文模式</span>
              </label>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="关闭规则编辑"
                disabled={disabled}
                onClick={() => setEditing(null)}
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
          </div>

          {editing.rawMode ? (
            <FormField label="规则原文" hint="完整保留逻辑表达式；这里只修改当前一条规则。">
              <Textarea
                autoFocus
                className="min-h-24 font-mono text-xs"
                value={editing.raw}
                disabled={disabled}
                onChange={(event) => updateEdit({ raw: event.target.value })}
                spellCheck={false}
              />
            </FormField>
          ) : (
            <div className="grid gap-3 md:grid-cols-[190px_minmax(180px,1fr)_minmax(190px,1fr)]">
              <FormField label="规则类型">
                <SelectMenu
                  ariaLabel="规则类型"
                  fullWidth
                  value={editing.type}
                  disabled={disabled}
                  options={ruleTypeOptions}
                  onValueChange={(nextType) =>
                    updateEdit({
                      type: nextType,
                      ...(nextType === "MATCH" ? { noResolve: false } : {}),
                    })
                  }
                />
              </FormField>
              <FormField label="匹配内容">
                <Input
                  value={editing.type === "MATCH" ? "所有未匹配的流量" : editing.content}
                  disabled={disabled || editing.type === "MATCH"}
                  onChange={(event) => updateEdit({ content: event.target.value })}
                  placeholder={editing.type.includes("CIDR") ? "192.168.0.0/16" : "example.com"}
                />
              </FormField>
              <FormField label="目标策略">
                <SelectMenu
                  ariaLabel="目标策略"
                  fullWidth
                  value={editing.policy}
                  disabled={disabled}
                  options={editPolicyOptions}
                  onValueChange={(policy) => updateEdit({ policy })}
                />
              </FormField>
              <label className="flex items-center gap-2 text-xs md:col-span-3">
                <Checkbox
                  checked={editing.noResolve}
                  disabled={disabled || editing.type === "MATCH"}
                  onChange={(event) => updateEdit({ noResolve: event.target.checked })}
                />
                <span className="font-mono">no-resolve</span>
                <span className="text-muted-foreground">匹配 IP 规则时不主动解析域名</span>
              </label>
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3">
            {editing.index === null ? (
              <div className="flex items-center gap-2 text-xs">
                <span className="text-muted-foreground">插入位置</span>
                <SelectMenu
                  ariaLabel="插入位置"
                  size="sm"
                  searchable={false}
                  value={editing.atStart ? "start" : "end"}
                  disabled={disabled}
                  options={insertPosOptions}
                  onValueChange={(pos) => updateEdit({ atStart: pos === "start" })}
                />
              </div>
            ) : (
              <span className="text-xs text-muted-foreground">保存模板前，所有修改均为草稿。</span>
            )}
            <div className="flex gap-2">
              <Button type="button" variant="outline" disabled={disabled} onClick={() => setEditing(null)}>
                取消
              </Button>
              <Button type="button" disabled={disabled} onClick={saveRule}>
                <Check className="h-4 w-4" />
                {editing.index === null ? "加入规则" : "应用修改"}
              </Button>
            </div>
          </div>
        </div>
      )}

      {bulkOpen && (
        <div className="space-y-3 rounded-xl border border-primary/30 bg-primary/5 p-4">
          <FormField
            label="批量粘贴规则"
            hint="每行一条，支持 Clash 的 rules: 与「- 」列表前缀。会保留粘贴顺序；策略名称须已存在。"
          >
            <Textarea
              className="h-44 font-mono text-xs"
              value={bulkText}
              disabled={disabled}
              onChange={(event) => setBulkText(event.target.value)}
              spellCheck={false}
              placeholder={"DOMAIN-SUFFIX,example.com,DIRECT\nIP-CIDR,10.0.0.0/8,DIRECT,no-resolve"}
            />
          </FormField>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-xs">
              <span className="text-muted-foreground">插入位置</span>
              <SelectMenu
                ariaLabel="批量插入位置"
                size="sm"
                searchable={false}
                value={bulkAtStart ? "start" : "end"}
                disabled={disabled}
                options={insertPosOptions}
                onValueChange={(pos) => setBulkAtStart(pos === "start")}
              />
            </div>
            <div className="flex gap-2">
              <Button type="button" variant="outline" disabled={disabled} onClick={() => setBulkOpen(false)}>
                取消
              </Button>
              <Button type="button" disabled={disabled || !bulkText.trim()} onClick={addBulk}>
                加入草稿
              </Button>
            </div>
          </div>
        </div>
      )}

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

      <div className="grid gap-2 sm:grid-cols-[minmax(200px,1fr)_185px_220px]">
        <div className="relative">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            aria-label="搜索规则"
            className="pl-9"
            value={search}
            placeholder="搜索域名、IP、进程或策略…"
            onChange={(event) => {
              setSearch(event.target.value);
              setPage(0);
            }}
          />
        </div>
        <SelectMenu
          ariaLabel="按规则类型筛选"
          fullWidth
          value={typeFilter || ALL_VALUE}
          options={typeFilterOptions}
          onValueChange={(val) => {
            setTypeFilter(val === ALL_VALUE ? "" : val);
            setPage(0);
          }}
        />
        <SelectMenu
          ariaLabel="按策略筛选"
          fullWidth
          value={policyFilter || ALL_VALUE}
          options={policyFilterOptions}
          onValueChange={(val) => {
            setPolicyFilter(val === ALL_VALUE ? "" : val);
            setPage(0);
          }}
        />
      </div>

      {selected.size > 0 && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-primary/25 bg-primary/5 p-3 text-xs">
          <span className="mr-2 font-medium">已选 {selected.size} 条</span>
          <SelectMenu
            ariaLabel="批量目标策略"
            size="sm"
            placeholder="选择目标策略"
            value={batchPolicy}
            disabled={mutationDisabled}
            options={batchPolicyOptions}
            onValueChange={setBatchPolicy}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={mutationDisabled || !batchPolicy}
            onClick={setSelectedPolicy}
          >
            修改策略
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={mutationDisabled}
            onClick={() => {
              commit(
                rules.filter((_, index) => !selected.has(index)),
                `已从草稿删除 ${selected.size} 条规则，可撤销恢复。`
              );
              setEditing(null);
            }}
          >
            <Trash2 className="h-4 w-4" />
            删除所选
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={() => setSelected(new Set())}>
            取消选择
          </Button>
        </div>
      )}

      <div className="max-h-[62vh] overflow-auto rounded-xl border border-border/80">
        <table className="w-full min-w-[850px] border-collapse text-left text-sm">
          <thead className="sticky top-0 z-10 bg-muted/95 text-xs text-muted-foreground backdrop-blur">
            <tr>
              <th className="w-10 px-3 py-3">
                <Checkbox
                  aria-label="选择本页全部规则"
                  checked={allVisibleSelected}
                  indeterminate={someVisibleSelected}
                  disabled={mutationDisabled || !visible.length}
                  onChange={(event) => {
                    const next = new Set(selected);
                    visible.forEach((rule) =>
                      event.target.checked ? next.add(rule.index) : next.delete(rule.index)
                    );
                    setSelected(next);
                  }}
                />
              </th>
              <th className="w-16 px-2 py-3 font-medium">序号</th>
              <th className="w-40 px-3 py-3 font-medium">类型</th>
              <th className="px-3 py-3 font-medium">匹配内容</th>
              <th className="min-w-36 px-3 py-3 font-medium">目标策略</th>
              <th className="w-24 px-3 py-3 text-center font-medium">no-resolve</th>
              <th className="w-36 px-3 py-3 font-medium">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/70">
            {visible.map((rule) => (
              <tr
                key={rule.index}
                className={`${selected.has(rule.index) ? "bg-primary/5" : "bg-card/45"} transition-colors hover:bg-muted/30`}
              >
                <td className="px-3 py-2">
                  <Checkbox
                    aria-label={`选择第 ${rule.index + 1} 条规则`}
                    checked={selected.has(rule.index)}
                    disabled={mutationDisabled}
                    onChange={(event) => {
                      const next = new Set(selected);
                      if (event.target.checked) next.add(rule.index);
                      else next.delete(rule.index);
                      setSelected(next);
                    }}
                  />
                </td>
                <td className="px-2 py-2 font-mono text-xs tabular-nums text-muted-foreground">
                  {rule.index + 1}
                </td>
                <td className="px-3 py-2">
                  <Badge variant={rule.type === "MATCH" ? "default" : "outline"} className="font-mono text-[11px]">
                    {rule.type}
                  </Badge>
                  {!rule.structured && (
                    <span className="mt-1 block text-[10px] text-muted-foreground">原文保留</span>
                  )}
                </td>
                <td className="max-w-sm break-all px-3 py-2 font-mono text-xs">
                  <span title={rule.content}>
                    {rule.type === "MATCH" ? (
                      <span className="font-sans text-muted-foreground">所有未匹配的流量</span>
                    ) : rule.content.length > 140 ? (
                      `${rule.content.slice(0, 140)}…`
                    ) : (
                      rule.content
                    )}
                  </span>
                </td>
                <td className="max-w-52 break-words px-3 py-2 text-xs">
                  {rule.policy || <span className="text-destructive">请检查原文</span>}
                </td>
                <td className="px-3 py-2 text-center text-xs text-muted-foreground">
                  {rule.noResolve ? <Check className="mx-auto h-4 w-4 text-primary" aria-label="已启用" /> : "—"}
                </td>
                <td className="px-2 py-2">
                  <div className="flex items-center gap-1">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8"
                      aria-label={`编辑第 ${rule.index + 1} 条规则`}
                      disabled={mutationDisabled}
                      onClick={() => startEdit(rule.index)}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8"
                      aria-label={`复制第 ${rule.index + 1} 条规则`}
                      disabled={mutationDisabled || rule.type === "MATCH"}
                      onClick={() => duplicate(rule.index)}
                    >
                      <Copy className="h-3.5 w-3.5" />
                    </Button>
                    <SelectMenu
                      ariaLabel={`第 ${rule.index + 1} 条规则的更多操作`}
                      size="sm"
                      align="end"
                      searchable={false}
                      placeholder="···"
                      value=""
                      disabled={mutationDisabled}
                      triggerClassName="px-2"
                      options={[
                        {
                          value: "up",
                          label: "上移",
                          disabled: rule.index === 0 || rule.type === "MATCH",
                        },
                        {
                          value: "down",
                          label: "下移",
                          disabled:
                            rule.index >= rules.length - 1 ||
                            (firstMatch >= 0 && rule.index >= firstMatch - 1) ||
                            rule.type === "MATCH",
                        },
                        {
                          value: "first",
                          label: "置顶",
                          disabled: rule.index === 0 || rule.type === "MATCH",
                        },
                        {
                          value: "last",
                          label: "移到末尾（MATCH 前）",
                          disabled: rule.index === rules.length - 1,
                        },
                        { value: "delete", label: "删除" },
                      ]}
                      onValueChange={(action) => rowAction(rule.index, action)}
                    />
                  </div>
                </td>
              </tr>
            ))}
            {!visible.length && (
              <tr>
                <td colSpan={7} className="h-32 p-6 text-center text-sm text-muted-foreground">
                  {rules.length ? "没有匹配的规则，试试其他筛选条件。" : "还没有规则，添加一条开始分流。"}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground">
        <span>
          共 {rules.length.toLocaleString()} 条
          {filtered.length !== rules.length ? ` · 筛选出 ${filtered.length.toLocaleString()} 条` : ""} · 每页 {PAGE_SIZE} 条
        </span>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={currentPage === 0}
            onClick={() => setPage(currentPage - 1)}
          >
            上一页
          </Button>
          <div className="flex items-center gap-2">
            <RollingNumberInput
              ariaLabel="页码"
              min={1}
              max={maxPage + 1}
              step={1}
              value={currentPage + 1}
              className="w-24"
              onValueChange={(next) => {
                if (typeof next === "number" && Number.isInteger(next) && next >= 1) {
                  setPage(Math.min(next - 1, maxPage));
                }
              }}
            />
            <span className="tabular-nums">/ {maxPage + 1}</span>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={currentPage >= maxPage}
            onClick={() => setPage(currentPage + 1)}
          >
            下一页
          </Button>
        </div>
      </div>
    </div>
  );
}
