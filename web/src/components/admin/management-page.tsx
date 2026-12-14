import { FormEvent, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  Clock3,
  Globe,
  KeyRound,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import {
  Badge,
  Button,
  Card,
  Checkbox,
  ConfirmDialog,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  RollingNumberInput,
  SegmentedControl,
  SelectMenu,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  StatusBadge,
  Switch,
  Textarea,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { formatDate, titleCase } from "@/lib/format";
import { nyaKeys } from "@/lib/queries";

export type ManagementKind =
  | "sources"
  | "rules"
  | "profiles"
  | "providers"
  | "integrations"
  | "users"
  | "sync"
  | "audit";

type Row = Record<string, unknown>;
type FieldValue = string | number | boolean;

function str(value: unknown, fallback = ""): string {
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  return fallback;
}

function strOrNull(value: unknown): string | null {
  return typeof value === "string" ? value : null;
}

function numOrNull(value: unknown): number | null {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function strArray(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.filter((item): item is string => typeof item === "string");
}

type FieldSpec = {
  key: string;
  label: string;
  type?: "text" | "password" | "textarea" | "json" | "select" | "checkbox" | "number";
  required?: boolean;
  options?: { label: string; value: string }[];
  hint?: string;
  min?: number;
  max?: number;
};

type Config = {
  eyebrow: string;
  title: string;
  description: string;
  endpoint: string;
  permission: string;
  searchPlaceholder?: string;
  statusFilterKey?: string;
  fields?: FieldSpec[];
  create?: boolean;
  edit?: boolean;
  remove?: boolean;
  removeLabel?: string;
  action?: "sync" | "test" | "access";
  inspect?: boolean;
  viewMode: "cards" | "users" | "timeline";
};

const EMPTY_REFS = {
  providers: [] as Row[],
  rules: [] as Row[],
  sources: [] as Row[],
  profiles: [] as Row[],
};

const configs: Record<ManagementKind, Config> = {
  sources: {
    eyebrow: "Sources",
    title: "订阅来源",
    description: "同步、监控并授权真实订阅资源；保存后不再回显来源 URL。",
    endpoint: "/api/v1/admin/sources",
    permission: "subscription_manage",
    searchPlaceholder: "搜索来源名称或备注…",
    statusFilterKey: "status",
    create: true,
    edit: true,
    remove: true,
    action: "sync",
    viewMode: "cards",
    fields: [
      { key: "name", label: "名称", required: true },
      { key: "remark", label: "备注" },
      { key: "url", label: "订阅地址", required: true, hint: "编辑时留空保留原地址" },
      {
        key: "type",
        label: "输入类型",
        type: "select",
        options: [
          { label: "自动识别", value: "auto" },
          { label: "Clash YAML", value: "clash" },
          { label: "sing-box JSON", value: "singbox" },
          { label: "URI / Base64", value: "uri" },
        ],
      },
      { key: "enabled", label: "启用", type: "checkbox" },
    ],
  },
  rules: {
    eyebrow: "Rules",
    title: "规则模板",
    description: "定义与客户端无关的过滤、重命名、分组和逻辑 Rule Payload。",
    endpoint: "/api/v1/admin/rules",
    permission: "rule_manage",
    searchPlaceholder: "搜索模板名称…",
    create: true,
    edit: true,
    remove: true,
    viewMode: "cards",
    fields: [
      { key: "name", label: "名称", required: true },
      { key: "description", label: "说明", type: "textarea" },
      { key: "priority", label: "优先级", type: "number", min: -2147483648, max: 2147483647 },
      { key: "node_filter", label: "节点过滤 JSON", type: "json" },
      { key: "node_transform", label: "节点变换 JSON", type: "json" },
      { key: "rule_payload", label: "逻辑 Rule Payload", type: "json" },
      { key: "enabled", label: "启用", type: "checkbox" },
    ],
  },
  profiles: {
    eyebrow: "Profiles",
    title: "转换 Profile",
    description: "组合规则模板、Provider、目标格式和短链策略。",
    endpoint: "/api/v1/admin/profiles",
    permission: "profile_manage",
    searchPlaceholder: "搜索 Profile 名称或格式…",
    create: true,
    edit: true,
    remove: true,
    viewMode: "cards",
    fields: [
      { key: "name", label: "名称", required: true },
      { key: "provider_id", label: "Provider", type: "select", required: true },
      { key: "rule_template_id", label: "规则模板", type: "select", required: true },
      { key: "target_format", label: "目标格式", required: true },
      { key: "parameters", label: "转换参数 JSON", type: "json" },
      { key: "short_link_enabled", label: "启用 Shlink", type: "checkbox" },
      { key: "enabled", label: "启用", type: "checkbox" },
    ],
  },
  providers: {
    eyebrow: "Converter Engines",
    title: "转换服务",
    description: "管理外部转换后端的能力、可见性与隐私等级，支持实时连通性测试。",
    endpoint: "/api/v1/admin/providers",
    permission: "provider_manage",
    searchPlaceholder: "搜索服务名称、类型或 Endpoint…",
    statusFilterKey: "status",
    create: true,
    edit: true,
    remove: true,
    removeLabel: "停用",
    action: "test",
    viewMode: "cards",
    fields: [
      { key: "name", label: "名称", required: true },
      {
        key: "type",
        label: "类型",
        type: "select",
        options: [
          { label: "NyaSubConverter", value: "nyasub_converter" },
          { label: "SubConverter", value: "subconverter" },
          { label: "Custom HTTP", value: "custom_http" },
        ],
      },
      {
        key: "endpoint",
        label: "Endpoint",
        required: true,
        hint: "填写转换服务后端根地址，例如 http://127.0.0.1:25500",
      },
      { key: "api_key", label: "API Key", type: "password", hint: "编辑时留空保留现有密钥" },
      {
        key: "privacy_level",
        label: "隐私等级",
        type: "select",
        options: [
          { label: "Local", value: "local" },
          { label: "Trusted", value: "trusted" },
          { label: "External", value: "external" },
        ],
      },
      {
        key: "visibility",
        label: "可见范围",
        type: "select",
        options: [
          { label: "Private", value: "private" },
          { label: "Organization", value: "organization" },
          { label: "Public", value: "public" },
        ],
      },
      { key: "timeout_seconds", label: "超时秒数", type: "number", min: 1, max: 300, hint: "默认 30 秒" },
      { key: "enabled", label: "启用", type: "checkbox" },
    ],
  },
  integrations: {
    eyebrow: "Short Links",
    title: "外部集成",
    description: "配置 Shlink 短链服务；NyaSub 不保存短码逻辑或访问统计，支持编辑、测试与删除。",
    endpoint: "/api/v1/admin/shortlink-providers",
    permission: "integration_manage",
    searchPlaceholder: "搜索集成名称或 Endpoint…",
    statusFilterKey: "status",
    create: true,
    edit: true,
    remove: true,
    removeLabel: "删除",
    action: "test",
    viewMode: "cards",
    fields: [
      { key: "name", label: "名称", required: true },
      { key: "endpoint", label: "Shlink Endpoint", required: true, hint: "例如 https://sho.example.com" },
      { key: "api_key", label: "API Key", type: "password", required: true, hint: "编辑时留空保留现有密钥" },
      { key: "enabled", label: "启用", type: "checkbox" },
    ],
  },
  users: {
    eyebrow: "Members & Access",
    title: "用户与权限",
    description: "维护账户角色与状态，并为其分配节点来源与分发订阅；重置密码或停用账户会立即撤销该用户会话。",
    endpoint: "/api/v1/admin/users",
    permission: "user_manage",
    searchPlaceholder: "搜索用户名或角色…",
    statusFilterKey: "status",
    create: true,
    edit: true,
    action: "access",
    viewMode: "users",
    fields: [
      { key: "username", label: "用户名", required: true },
      { key: "password", label: "密码", type: "password", hint: "至少 8 位；编辑时留空不修改" },
      {
        key: "role",
        label: "角色",
        type: "select",
        options: [
          { label: "Admin", value: "admin" },
          { label: "Member", value: "member" },
          { label: "Guest", value: "guest" },
        ],
      },
      {
        key: "status",
        label: "状态",
        type: "select",
        options: [
          { label: "Active", value: "active" },
          { label: "Disabled", value: "disabled" },
        ],
      },
    ],
  },
  sync: {
    eyebrow: "Sync Ledger",
    title: "同步记录",
    description: "以时间轴记录每一次上游拉取的 HTTP 状态、耗时与解析结果，点击任意条目可在右侧展开完整错误信息。",
    endpoint: "/api/v1/admin/sync-logs?limit=200",
    permission: "log_view",
    searchPlaceholder: "搜索来源名称、错误码或错误信息…",
    statusFilterKey: "status",
    inspect: true,
    viewMode: "timeline",
  },
  audit: {
    eyebrow: "Audit Trail",
    title: "操作日志",
    description: "记录关键配置与授权变更，敏感字段已脱敏；点击任意条目可在右侧查看详细元数据。",
    endpoint: "/api/v1/admin/audit-logs?limit=200",
    permission: "log_view",
    searchPlaceholder: "搜索操作者、动作、资源类型或 IP…",
    inspect: true,
    viewMode: "timeline",
  },
};

function queryKeyForKind(kind: ManagementKind) {
  switch (kind) {
    case "sources":
      return nyaKeys.sources();
    case "rules":
      return nyaKeys.rules();
    case "profiles":
      return ["admin", "profiles", "list"] as const;
    case "providers":
      return nyaKeys.providers();
    case "integrations":
      return nyaKeys.shortlinks();
    case "users":
      return nyaKeys.users();
    case "sync":
      return nyaKeys.syncLogs();
    case "audit":
      return nyaKeys.auditLogs();
  }
}

export function ManagementPage({ kind }: { kind: ManagementKind }) {
  const config = configs[kind];
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const listKey = queryKeyForKind(kind);

  const mainQuery = useQuery({
    queryKey: listKey,
    queryFn: () => api<Row[]>(config.endpoint),
  });

  const refsQuery = useQuery({
    queryKey: ["admin", "management-refs", kind] as const,
    enabled: kind === "profiles" || kind === "users",
    queryFn: async () => {
      if (kind === "profiles") {
        const [providers, rules] = await Promise.all([
          api<Row[]>("/api/v1/admin/providers"),
          api<Row[]>("/api/v1/admin/rules"),
        ]);
        return { providers, rules, sources: [] as Row[], profiles: [] as Row[] };
      }
      const [sources, profiles] = await Promise.all([
        api<Row[]>("/api/v1/admin/sources"),
        api<Row[]>("/api/v1/admin/profiles"),
      ]);
      return { providers: [] as Row[], rules: [] as Row[], sources, profiles };
    },
  });

  const data = mainQuery.data;
  const loading = mainQuery.isLoading;
  const error = mainQuery.error
    ? mainQuery.error instanceof Error
      ? mainQuery.error.message
      : "读取数据失败"
    : "";

  const [editing, setEditing] = useState<Row | null | undefined>(undefined);
  const [access, setAccess] = useState<Row | null>(null);
  const [inspecting, setInspecting] = useState<Row | null>(null);
  const [removingRow, setRemovingRow] = useState<Row | null>(null);
  const [busy, setBusy] = useState("");
  const [formError, setFormError] = useState("");
  const [notice, setNotice] = useState("");
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");

  const refs = refsQuery.data ?? EMPTY_REFS;

  const fields = useMemo(
    () =>
      config.fields?.map((field) =>
        field.key === "provider_id"
          ? {
              ...field,
              options: refs.providers.map((row) => ({ label: str(row.name), value: str(row.id) })),
            }
          : field.key === "rule_template_id"
            ? {
                ...field,
                options: refs.rules.map((row) => ({ label: str(row.name), value: str(row.id) })),
              }
            : field
      ),
    [config.fields, refs]
  );

  const statusOptions = useMemo(() => {
    if (!config.statusFilterKey || !data?.length) return [];
    const set = new Set<string>();
    for (const row of data) {
      const raw = row[config.statusFilterKey];
      if (raw) set.add(String(raw));
    }
    return Array.from(set).sort();
  }, [config.statusFilterKey, data]);

  const filteredRows = useMemo(() => {
    if (!data) return [];
    const q = search.trim().toLowerCase();
    return data.filter((row) => {
      if (
        config.statusFilterKey &&
        statusFilter !== "all" &&
        str(row[config.statusFilterKey]) !== statusFilter
      ) {
        return false;
      }
      if (!q) return true;
      return Object.values(row).some((value) => {
        if (value == null) return false;
        if (typeof value === "object") return JSON.stringify(value).toLowerCase().includes(q);
        return String(value).toLowerCase().includes(q);
      });
    });
  }, [config.statusFilterKey, data, search, statusFilter]);

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: listKey });
  }

  async function runAction(row: Row) {
    if (config.action === "access") {
      setFormError("");
      setNotice("");
      setAccess(row);
      return;
    }
    const rowId = str(row.id);
    const rowName = str(row.name, rowId);
    setBusy(rowId);
    setFormError("");
    setNotice("");
    const baseEndpoint = config.endpoint.split("?")[0];
    try {
      if (config.action === "sync") {
        await api(`${baseEndpoint}/${rowId}/sync`, { method: "POST" });
        const msg = `已提交「${rowName}」同步任务。`;
        setNotice(msg);
        toast({ title: msg, variant: "success" });
      }
      if (config.action === "test") {
        await api(`${baseEndpoint}/${rowId}/test`, { method: "POST" });
        const msg = `「${rowName}」连通性测试通过。`;
        setNotice(msg);
        toast({ title: msg, variant: "success" });
      }
      await refresh();
    } catch (reason) {
      const errMsg = reason instanceof Error ? reason.message : "操作失败";
      setFormError(errMsg);
      toast({ title: "操作失败", description: errMsg, variant: "error" });
      await refresh();
    } finally {
      setBusy("");
    }
  }

  async function confirmRemove() {
    if (!removingRow) return;
    const label = config.removeLabel || "停用";
    const rowId = str(removingRow.id);
    const rowName = str(removingRow.name) || str(removingRow.username) || rowId;
    setBusy(rowId);
    setFormError("");
    setNotice("");
    const baseEndpoint = config.endpoint.split("?")[0];
    try {
      await api(`${baseEndpoint}/${rowId}`, { method: "DELETE" });
      const msg = `已${label}「${rowName}」。`;
      setNotice(msg);
      toast({ title: msg });
      setRemovingRow(null);
      await refresh();
    } catch (reason) {
      setFormError(reason instanceof Error ? reason.message : "操作失败");
      setRemovingRow(null);
    } finally {
      setBusy("");
    }
  }

  const removingName = removingRow
    ? str(removingRow.name) || str(removingRow.username) || str(removingRow.id)
    : "";

  return (
    <div className="mx-auto max-w-[1280px] space-y-6 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow={config.eyebrow}
        title={config.title}
        description={config.description}
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => void mainQuery.refetch()}
              disabled={mainQuery.isFetching}
            >
              <RefreshCw className={`h-4 w-4 ${mainQuery.isFetching ? "animate-spin" : ""}`} />
              刷新
            </Button>
            {config.create && (
              <Button
                onClick={() => {
                  setFormError("");
                  setNotice("");
                  setEditing(null);
                }}
              >
                <Plus className="h-4 w-4" />
                新增
              </Button>
            )}
          </>
        }
      />

      {formError && editing === undefined && !access && (
        <p role="alert" className="rounded-xl border border-destructive/25 bg-destructive/10 px-4 py-3 text-sm text-destructive">
          {formError}
        </p>
      )}
      {notice && (
        <p role="status" className="rounded-xl border border-primary/20 bg-primary/10 px-4 py-3 text-sm text-primary">
          {notice}
        </p>
      )}

      {(data?.length ?? 0) > 0 && (
        <div className="flex flex-wrap items-center gap-3">
          <div className="relative min-w-[220px] max-w-md flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={config.searchPlaceholder || "搜索…"}
              className="pl-9"
            />
          </div>
          {statusOptions.length > 1 && (
            <SegmentedControl
              ariaLabel="按状态筛选"
              size="sm"
              value={statusFilter}
              options={[
                { value: "all", label: "全部" },
                ...statusOptions.map((item) => ({ value: item, label: titleCase(item) })),
              ]}
              onValueChange={setStatusFilter}
            />
          )}
          <span className="ml-auto text-xs tabular-nums text-muted-foreground">
            {filteredRows.length} / {data?.length ?? 0} 项
          </span>
        </div>
      )}

      <EmptyState
        loading={loading}
        loadingLabel={`正在加载${config.title}…`}
        error={error}
        retryLabel="重试"
        onRetry={() => void mainQuery.refetch()}
        empty={!loading && !error && !data?.length}
        emptyTitle={`暂无${config.title}`}
      />

      {data?.length ? (
        filteredRows.length ? (
          config.viewMode === "users" ? (
            <div className="grid gap-4 md:grid-cols-2">
              {filteredRows.map((row, index) => {
                const rowId = str(row.id);
                const username = str(row.username, "?");
                return (
                  <Card
                    key={rowId}
                    style={{ animationDelay: `${Math.min(index * 40, 240)}ms` }}
                    className="nya-card-lift animate-nya-fade-up flex flex-col justify-between gap-4 border-border/80 bg-card/85 p-5 backdrop-blur-md"
                  >
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex min-w-0 items-center gap-3.5">
                        <span className="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-primary/12 text-lg font-semibold uppercase text-primary">
                          {username.slice(0, 1)}
                        </span>
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <h2 className="truncate font-semibold text-foreground">{username}</h2>
                            <StatusBadge status={str(row.status, "active")} />
                          </div>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {titleCase(str(row.role))} · 创建于 {formatDate(strOrNull(row.created_at))}
                          </p>
                        </div>
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border/75 pt-4">
                      <div className="flex items-center gap-2 text-xs">
                        <Badge variant="outline">{numOrNull(row.source_count) ?? 0} 个来源</Badge>
                        <Badge variant="outline">{numOrNull(row.profile_count) ?? 0} 条订阅</Badge>
                      </div>
                      <div className="flex items-center gap-2">
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={busy === rowId}
                          onClick={() => void runAction(row)}
                        >
                          <ShieldCheck className="h-3.5 w-3.5" />
                          授权
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8"
                          aria-label="编辑账户"
                          onClick={() => {
                            setFormError("");
                            setEditing(row);
                          }}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </div>
                  </Card>
                );
              })}
            </div>
          ) : config.viewMode === "timeline" ? (
            <Card className="overflow-hidden border-border/80 bg-card/85 p-2 sm:p-4">
              <ol className="relative space-y-1 before:absolute before:bottom-4 before:left-[23px] before:top-4 before:w-px before:bg-border/75">
                {filteredRows.map((row) => {
                  const rowId = str(row.id);
                  const isSync = kind === "sync";
                  const statusStr = str(row.status);
                  const dotTone = isSync
                    ? statusStr === "succeeded"
                      ? "bg-primary"
                      : statusStr === "failed"
                        ? "bg-destructive"
                        : "bg-amber-500"
                    : "bg-primary/70";
                  const httpStatus = numOrNull(row.http_status);
                  const durationMs = numOrNull(row.duration_ms);
                  const nodeCount = numOrNull(row.node_count);
                  const errorMsg = strOrNull(row.error_message);
                  const resourceId = strOrNull(row.resource_id);
                  const ipAddr = strOrNull(row.ip);

                  return (
                    <li key={rowId}>
                      <button
                        type="button"
                        onClick={() => setInspecting(row)}
                        className="group relative flex w-full items-start gap-4 rounded-xl px-3 py-3.5 text-left transition-colors hover:bg-muted/45"
                      >
                        <span className="relative z-10 mt-1.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-card ring-4 ring-card">
                          <span className={`h-2.5 w-2.5 rounded-full ${dotTone}`} />
                        </span>
                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-medium text-foreground">
                                {isSync ? str(row.source_name) : str(row.action)}
                              </span>
                              {isSync ? (
                                <StatusBadge status={statusStr} />
                              ) : (
                                <Badge variant="outline" className="text-[11px] font-normal">
                                  {str(row.actor, "system")}
                                </Badge>
                              )}
                            </div>
                            <span className="inline-flex items-center gap-1 text-xs tabular-nums text-muted-foreground">
                              <Clock3 className="h-3 w-3" />
                              {formatDate(strOrNull(row.occurred_at))}
                            </span>
                          </div>

                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                            {isSync ? (
                              <>
                                {httpStatus != null && <span className="font-mono">HTTP {httpStatus}</span>}
                                {durationMs != null && <span className="tabular-nums">{durationMs} ms</span>}
                                {nodeCount != null && <span>{nodeCount} 个节点</span>}
                                {errorMsg && <span className="truncate text-destructive">{errorMsg}</span>}
                              </>
                            ) : (
                              <>
                                <span>资源：{str(row.resource_type, "-")}</span>
                                {resourceId && <span className="font-mono text-[11px]">{resourceId}</span>}
                                {ipAddr && <span className="font-mono text-[11px]">IP {ipAddr}</span>}
                              </>
                            )}
                          </div>
                        </div>
                        <ArrowUpRight className="mt-1 h-4 w-4 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
                      </button>
                    </li>
                  );
                })}
              </ol>
            </Card>
          ) : (
            <div className="grid gap-4 md:grid-cols-2">
              {filteredRows.map((row, index) => {
                const rowId = str(row.id);
                const rowType = strOrNull(row.type);
                const privacyLevel = strOrNull(row.privacy_level);
                const visibility = strOrNull(row.visibility);
                const endpointUrl = strOrNull(row.endpoint);

                return (
                  <Card
                    key={rowId}
                    style={{ animationDelay: `${Math.min(index * 40, 240)}ms` }}
                    className="nya-card-lift animate-nya-fade-up flex flex-col justify-between gap-4 border-border/80 bg-card/85 p-5 backdrop-blur-md"
                  >
                    <div className="space-y-3">
                      <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <h2 className="truncate text-lg font-semibold text-foreground">{str(row.name)}</h2>
                            <StatusBadge
                              status={row.enabled === false ? "disabled" : str(row.status, "active")}
                            />
                          </div>
                          <div className="mt-1.5 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                            {rowType && <Badge variant="outline">{titleCase(rowType)}</Badge>}
                            {privacyLevel && <span>隐私：{titleCase(privacyLevel)}</span>}
                            {visibility && <span>可见：{titleCase(visibility)}</span>}
                          </div>
                        </div>
                      </div>

                      {endpointUrl && (
                        <div className="flex items-center gap-2 rounded-xl bg-muted/45 px-3.5 py-2.5 text-xs">
                          <Globe className="h-3.5 w-3.5 shrink-0 text-primary/75" />
                          <span className="truncate font-mono text-foreground" title={endpointUrl}>
                            {endpointUrl}
                          </span>
                        </div>
                      )}

                      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                        {"api_key_configured" in row && (
                          <span className="inline-flex items-center gap-1">
                            <KeyRound className="h-3 w-3" />
                            密钥：{row.api_key_configured ? "已配置" : "未设置"}
                          </span>
                        )}
                        {"last_tested_at" in row && (
                          <span>最近测试：{formatDate(strOrNull(row.last_tested_at))}</span>
                        )}
                      </div>
                    </div>

                    <div className="flex flex-wrap items-center justify-end gap-2 border-t border-border/75 pt-4">
                      {config.action === "test" && (
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={busy === rowId}
                          onClick={() => void runAction(row)}
                        >
                          <Play className="h-3.5 w-3.5" />
                          {busy === rowId ? "测试中…" : "测试连通"}
                        </Button>
                      )}
                      {config.edit && (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => {
                            setFormError("");
                            setEditing(row);
                          }}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          编辑
                        </Button>
                      )}
                      {config.remove && (
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8"
                          aria-label={config.removeLabel || "停用"}
                          disabled={busy === rowId}
                          onClick={() => setRemovingRow(row)}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      )}
                    </div>
                  </Card>
                );
              })}
            </div>
          )
        ) : (
          <Card className="border-border/80 bg-card/85">
            <EmptyState
              empty
              emptyTitle="没有符合当前筛选条件的记录"
              action={
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setSearch("");
                    setStatusFilter("all");
                  }}
                >
                  清除筛选
                </Button>
              }
            />
          </Card>
        )
      ) : null}

      <Sheet
        open={editing !== undefined}
        onOpenChange={(open) => {
          if (!open) {
            setEditing(undefined);
            setFormError("");
          }
        }}
      >
        <SheetContent side="right" closeLabel="关闭编辑面板">
          <SheetHeader>
            <SheetTitle>
              {editing
                ? `编辑 ${str(editing.name) || str(editing.username) || "资源"}`
                : `新增${config.title}`}
            </SheetTitle>
            <SheetDescription>{config.eyebrow}</SheetDescription>
          </SheetHeader>
          <SheetBody>
            {editing !== undefined && fields && (
              <ResourceForm
                key={str(editing?.id, "new")}
                fields={fields}
                row={editing}
                endpoint={config.endpoint}
                onCancel={() => {
                  setEditing(undefined);
                  setFormError("");
                }}
                onSaved={async (wasEditing) => {
                  setEditing(undefined);
                  const msg = wasEditing ? "更改已保存。" : "已成功创建。";
                  setNotice(msg);
                  toast({ title: msg, variant: "success" });
                  await refresh();
                }}
              />
            )}
          </SheetBody>
        </SheetContent>
      </Sheet>

      <Sheet open={!!access} onOpenChange={(open) => !open && setAccess(null)}>
        <SheetContent side="right" closeLabel="关闭授权面板">
          <SheetHeader>
            <SheetTitle>资源授权 · {str(access?.username)}</SheetTitle>
            <SheetDescription>同时勾选来源与分发订阅后用户即可使用</SheetDescription>
          </SheetHeader>
          <SheetBody>
            {access && (
              <UserAccessForm
                key={str(access.id)}
                userRow={access}
                sources={refs.sources}
                profiles={refs.profiles}
                onCancel={() => setAccess(null)}
                onSaved={async (username) => {
                  setAccess(null);
                  const msg = `已更新「${username}」的来源与分发订阅授权。`;
                  setNotice(msg);
                  toast({ title: "权限授权已保存", description: username, variant: "success" });
                  await refresh();
                }}
              />
            )}
          </SheetBody>
        </SheetContent>
      </Sheet>

      <Sheet open={!!inspecting} onOpenChange={(open) => !open && setInspecting(null)}>
        <SheetContent side="right" closeLabel="关闭详情面板">
          <SheetHeader>
            <SheetTitle>
              {kind === "sync"
                ? str(inspecting?.source_name, "同步详情")
                : str(inspecting?.action, "操作详情")}
            </SheetTitle>
            {inspecting && <SheetDescription>{formatDate(strOrNull(inspecting.occurred_at))}</SheetDescription>}
          </SheetHeader>
          <SheetBody>{inspecting && <LogDetail kind={kind} row={inspecting} />}</SheetBody>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={!!removingRow}
        onOpenChange={(open) => !open && setRemovingRow(null)}
        title={removingRow ? `确定${config.removeLabel || "停用"}「${removingName}」？` : "确认操作"}
        description={
          config.removeLabel === "删除"
            ? "删除后该外部集成配置将不可恢复。"
            : "停用后引用该资源的订阅或功能将暂停生效，可随时重新编辑启用。"
        }
        confirmLabel={`确认${config.removeLabel || "停用"}`}
        cancelLabel="取消"
        variant="destructive"
        loading={!!removingRow && busy === str(removingRow.id)}
        onConfirm={confirmRemove}
      />
    </div>
  );
}

function ResourceForm({
  fields,
  row,
  endpoint,
  onCancel,
  onSaved,
}: {
  fields: FieldSpec[];
  row: Row | null;
  endpoint: string;
  onCancel: () => void;
  onSaved: (wasEditing: boolean) => Promise<void>;
}) {
  const initialValues = useMemo(() => {
    const record: Record<string, FieldValue> = {};
    for (const field of fields) {
      const existing = row?.[field.key];
      if (field.type === "checkbox") {
        record[field.key] = existing === undefined ? true : Boolean(existing);
      } else if (field.type === "json") {
        record[field.key] = JSON.stringify(
          existing ?? (field.key.includes("filter") || field.key.includes("transform") ? [] : {}),
          null,
          2
        );
      } else if (field.type === "select") {
        record[field.key] = str(existing, field.options?.[0]?.value ?? "");
      } else if (field.type === "number") {
        record[field.key] =
          existing != null ? Number(existing) : field.key === "timeout_seconds" ? 30 : 0;
      } else if (field.type === "password") {
        record[field.key] = "";
      } else {
        record[field.key] = str(existing);
      }
    }
    return record;
  }, [fields, row]);

  const [values, setValues] = useState<Record<string, FieldValue>>(initialValues);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  function setFieldValue(key: string, next: FieldValue) {
    setValues((prev) => ({ ...prev, [key]: next }));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const payload: Record<string, unknown> = {};
    for (const field of fields) {
      const rawVal = values[field.key];
      let value: unknown = rawVal;
      if (field.type === "json") {
        const jsonText = str(rawVal);
        try {
          value = JSON.parse(
            jsonText || (field.key.includes("filter") || field.key.includes("transform") ? "[]" : "{}")
          );
        } catch {
          setError(`${field.label} 不是有效 JSON`);
          return;
        }
      } else if (field.type === "number" || field.key === "priority" || field.key === "timeout_seconds") {
        value = Number(rawVal === "" ? 0 : rawVal);
      }
      if (row && (field.key === "url" || field.key === "api_key" || field.key === "password") && !value) {
        continue;
      }
      payload[field.key] = value;
    }

    setBusy(true);
    try {
      const baseEndpoint = endpoint.split("?")[0];
      await api(row ? `${baseEndpoint}/${str(row.id)}` : baseEndpoint, {
        method: row ? "PATCH" : "POST",
        body: JSON.stringify(payload),
      });
      await onSaved(Boolean(row));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "保存失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      {fields.map((field) => {
        const val = values[field.key];
        if (field.type === "checkbox") {
          return (
            <label
              key={field.key}
              className="flex items-center justify-between gap-3 rounded-xl border border-border/80 bg-muted/25 p-3.5 text-sm font-medium"
            >
              <span>{field.label}</span>
              <Switch
                checked={Boolean(val)}
                onCheckedChange={(checked) => setFieldValue(field.key, checked)}
                aria-label={field.label}
              />
            </label>
          );
        }
        if (field.type === "textarea" || field.type === "json") {
          return (
            <FormField key={field.key} label={field.label} hint={field.hint} required={field.required}>
              <Textarea
                required={field.required}
                className={field.type === "json" ? "font-mono text-xs" : undefined}
                value={str(val)}
                onChange={(event) => setFieldValue(field.key, event.target.value)}
                spellCheck={field.type === "json" ? false : undefined}
              />
            </FormField>
          );
        }
        if (field.type === "select") {
          return (
            <FormField key={field.key} label={field.label} hint={field.hint} required={field.required}>
              <SelectMenu
                ariaLabel={field.label}
                fullWidth
                value={str(val)}
                options={(field.options ?? []).map((opt) => ({ value: opt.value, label: opt.label }))}
                onValueChange={(next) => setFieldValue(field.key, next)}
              />
            </FormField>
          );
        }
        if (field.type === "number") {
          const numVal: number | "" = typeof val === "number" ? val : val === "" ? "" : Number(val);
          return (
            <FormField key={field.key} label={field.label} hint={field.hint} required={field.required}>
              <RollingNumberInput
                ariaLabel={field.label}
                min={field.min}
                max={field.max}
                step={1}
                value={numVal}
                onValueChange={(next) => setFieldValue(field.key, next)}
              />
            </FormField>
          );
        }
        return (
          <FormField
            key={field.key}
            label={field.label}
            hint={field.hint}
            required={field.required && !row?.id}
          >
            <Input
              type={field.type === "password" ? "password" : "text"}
              required={field.required && !row?.id}
              autoComplete={field.type === "password" ? "new-password" : "off"}
              value={str(val)}
              onChange={(event) => setFieldValue(field.key, event.target.value)}
            />
          </FormField>
        );
      })}

      {error && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive">
          {error}
        </p>
      )}

      <div className="flex justify-end gap-2 border-t border-border/75 pt-4">
        <Button type="button" variant="outline" onClick={onCancel} disabled={busy}>
          取消
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? "保存中…" : "保存"}
        </Button>
      </div>
    </form>
  );
}

function UserAccessForm({
  userRow,
  sources,
  profiles,
  onCancel,
  onSaved,
}: {
  userRow: Row;
  sources: Row[];
  profiles: Row[];
  onCancel: () => void;
  onSaved: (username: string) => Promise<void>;
}) {
  const [sourceIds, setSourceIds] = useState<string[]>(strArray(userRow.source_ids));
  const [profileIds, setProfileIds] = useState<string[]>(strArray(userRow.profile_ids));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    const userId = str(userRow.id);
    try {
      await Promise.all([
        api(`/api/v1/admin/users/${userId}/sources`, {
          method: "PUT",
          body: JSON.stringify({ ids: sourceIds }),
        }),
        api(`/api/v1/admin/users/${userId}/profiles`, {
          method: "PUT",
          body: JSON.stringify({ ids: profileIds }),
        }),
      ]);
      await onSaved(str(userRow.username));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "授权失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-5">
      <p className="rounded-xl bg-primary/5 p-3.5 text-xs leading-5 text-muted-foreground">
        用户只能获得已授权来源中、符合订阅来源与分组条件的节点；未勾选来源或订阅时，该用户无法使用对应资源。
      </p>
      <AccessGroup
        label="可用节点来源（含独立节点）"
        items={sources}
        checked={sourceIds}
        onChange={setSourceIds}
      />
      <AccessGroup
        label="可使用的分发订阅"
        items={profiles}
        checked={profileIds}
        onChange={setProfileIds}
      />
      {error && <p className="text-sm text-destructive">{error}</p>}
      <div className="flex justify-end gap-2 border-t border-border/75 pt-4">
        <Button type="button" variant="outline" onClick={onCancel} disabled={busy}>
          取消
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? "保存中…" : "保存授权"}
        </Button>
      </div>
    </form>
  );
}

function AccessGroup({
  label,
  items,
  checked,
  onChange,
}: {
  label: string;
  items: Row[];
  checked: string[];
  onChange: (next: string[]) => void;
}) {
  function toggle(id: string, next: boolean) {
    onChange(next ? Array.from(new Set([...checked, id])) : checked.filter((item) => item !== id));
  }

  return (
    <fieldset>
      <legend className="mb-2 flex w-full items-center justify-between gap-3 text-sm font-medium">
        <span>{label}</span>
        <span className="flex items-center gap-2 text-xs font-normal text-muted-foreground">
          <span className="tabular-nums">
            已选 {checked.length} / {items.length}
          </span>
          {items.length > 0 && (
            <>
              <button
                type="button"
                className="text-primary hover:underline"
                onClick={() => onChange(items.map((item) => str(item.id)))}
              >
                全选
              </button>
              <button type="button" className="hover:underline" onClick={() => onChange([])}>
                清空
              </button>
            </>
          )}
        </span>
      </legend>
      <div className="max-h-52 space-y-1 overflow-y-auto rounded-xl border border-border/80 bg-muted/20 p-2">
        {items.length ? (
          items.map((item) => {
            const itemId = str(item.id);
            return (
              <label
                key={itemId}
                className="flex items-center gap-3 rounded-lg px-2.5 py-2 text-sm transition-colors hover:bg-card"
              >
                <Checkbox
                  checked={checked.includes(itemId)}
                  onChange={(event) => toggle(itemId, event.target.checked)}
                />
                <span className="min-w-0 flex-1 truncate">{str(item.name)}</span>
                {item.enabled === false && <Badge variant="outline">已停用</Badge>}
              </label>
            );
          })
        ) : (
          <p className="p-4 text-center text-xs text-muted-foreground">暂无可授权资源</p>
        )}
      </div>
    </fieldset>
  );
}

function LogDetail({ kind, row }: { kind: ManagementKind; row: Row }) {
  if (kind === "sync") {
    const httpStatus = numOrNull(row.http_status);
    const durationMs = numOrNull(row.duration_ms);
    const nodeCount = numOrNull(row.node_count);
    const errorMsg = strOrNull(row.error_message);
    return (
      <dl className="space-y-4 text-sm">
        <div className="grid grid-cols-2 gap-3 rounded-xl bg-muted/35 p-4">
          <div>
            <dt className="text-[11px] text-muted-foreground">状态</dt>
            <dd className="mt-1">
              <StatusBadge status={str(row.status)} />
            </dd>
          </div>
          <div>
            <dt className="text-[11px] text-muted-foreground">HTTP 状态码</dt>
            <dd className="mt-1 font-mono text-xs">{httpStatus ?? "-"}</dd>
          </div>
          <div>
            <dt className="text-[11px] text-muted-foreground">响应耗时</dt>
            <dd className="mt-1 tabular-nums">{durationMs != null ? `${durationMs} ms` : "-"}</dd>
          </div>
          <div>
            <dt className="text-[11px] text-muted-foreground">解析节点数</dt>
            <dd className="mt-1 tabular-nums">{nodeCount ?? 0} 个</dd>
          </div>
          <div className="col-span-2">
            <dt className="text-[11px] text-muted-foreground">错误码</dt>
            <dd className="mt-1 font-mono text-xs">{str(row.error_code, "无")}</dd>
          </div>
        </div>
        {errorMsg && (
          <div>
            <dt className="text-xs font-medium text-muted-foreground">完整错误信息</dt>
            <dd className="mt-2 whitespace-pre-wrap break-all rounded-xl border border-destructive/20 bg-destructive/10 p-4 font-mono text-xs leading-5 text-destructive">
              {errorMsg}
            </dd>
          </div>
        )}
      </dl>
    );
  }

  return (
    <dl className="space-y-4 text-sm">
      <div className="grid grid-cols-2 gap-3 rounded-xl bg-muted/35 p-4">
        <div>
          <dt className="text-[11px] text-muted-foreground">操作者</dt>
          <dd className="mt-1 font-medium">{str(row.actor, "system")}</dd>
        </div>
        <div>
          <dt className="text-[11px] text-muted-foreground">来源 IP</dt>
          <dd className="mt-1 font-mono text-xs">{str(row.ip, "-")}</dd>
        </div>
        <div>
          <dt className="text-[11px] text-muted-foreground">资源类型</dt>
          <dd className="mt-1">{str(row.resource_type, "-")}</dd>
        </div>
        <div>
          <dt className="text-[11px] text-muted-foreground">动作</dt>
          <dd className="mt-1 font-mono text-xs">{str(row.action)}</dd>
        </div>
        <div className="col-span-2">
          <dt className="text-[11px] text-muted-foreground">资源 ID</dt>
          <dd className="mt-1 break-all font-mono text-xs">{str(row.resource_id, "-")}</dd>
        </div>
      </div>
      <div>
        <dt className="text-xs font-medium text-muted-foreground">脱敏元数据</dt>
        <dd className="mt-2 overflow-x-auto rounded-xl border border-border/75 bg-muted/40 p-4 font-mono text-xs leading-5">
          <pre>{JSON.stringify(row.metadata ?? null, null, 2)}</pre>
        </dd>
      </div>
    </dl>
  );
}
