import { FormEvent, useEffect, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Pencil, Plus, RefreshCw, Search, Tag, Trash2, Undo2, X } from "lucide-react";
import {
  Badge,
  Button,
  Card,
  Checkbox,
  Collapsible,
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
  SheetHeader,
  SheetTitle,
  Switch,
  Textarea,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { nyaKeys } from "@/lib/queries";
import { useAuth } from "@/components/providers/auth-provider";
import { ProbePanel, ProbeResultSummary } from "@/components/nodes/ProbePanel";
import { useNodeProbes } from "@/components/nodes/use-node-probes";
import {
  isProbeActive,
  jobLabels,
  maxProbeNodes,
  toggleProbeTargets,
  type ProbeTarget,
} from "@/components/nodes/probe-model";

export interface NodesSearchParams {
  search?: string;
  source_id?: string;
  group?: string;
  protocol?: string;
  region?: string;
  tag?: string;
  offset?: number;
}

type NodeTag = { key: string; value: string; color?: string };
type NodeItem = {
  id: string;
  source_id: string;
  source_name: string;
  source_type: string;
  name: string;
  protocol: string;
  server: string;
  port: number;
  region_name: string;
  tags: NodeTag[];
  groups: string[];
  enabled: boolean;
  overridden: boolean;
  last_sync_at: string | null;
};
type NodeConfig = {
  name: string;
  protocol: string;
  server: string;
  port: number;
  options?: Record<string, unknown>;
};
type NodeDetail = {
  id: string;
  source_id: string;
  source_name: string;
  source_type: string;
  node: NodeConfig;
  groups: string[];
  enabled: boolean;
  overridden: boolean;
  source_version: number;
};
type Facet = { value: string; label: string; count: number };
type Group = { name: string; node_count: number };
type Source = { id: string; name: string; type: string; enabled: boolean };
type NodePage = {
  items: NodeItem[];
  total: number;
  protocols: Facet[];
  regions: Facet[];
  sources: Facet[];
  tags: Facet[];
  groups?: Facet[];
};

const ALL_VALUE = "__all__";
const failure = (reason: unknown) => (reason instanceof Error ? reason.message : "操作失败，请重试");

export function NodesPage({
  searchParams,
  onSearchParamsChange,
}: {
  searchParams: NodesSearchParams;
  onSearchParamsChange: (next: NodesSearchParams) => void;
}) {
  const { user } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const endpoint = admin ? "/api/v1/admin/nodes" : "/api/v1/nodes";

  const [searchDraft, setSearchDraft] = useState(searchParams.search ?? "");
  const [actionError, setActionError] = useState("");
  const [editing, setEditing] = useState<NodeDetail | null | undefined>(undefined);
  const [tagNode, setTagNode] = useState<NodeItem | null>(null);
  const [tags, setTags] = useState<NodeTag[]>([]);
  const [busy, setBusy] = useState("");
  const [selected, setSelected] = useState<Map<string, string>>(new Map());
  const [probeOpen, setProbeOpen] = useState(false);
  const [probeTargets, setProbeTargets] = useState<ProbeTarget[]>([]);

  useEffect(() => {
    setSearchDraft(searchParams.search ?? "");
  }, [searchParams.search]);

  const offset = searchParams.offset ?? 0;

  const queryString = useMemo(() => {
    const q = new URLSearchParams({ limit: "50", offset: String(offset) });
    if (searchParams.search) q.set("search", searchParams.search);
    if (searchParams.source_id) q.set("source_id", searchParams.source_id);
    if (searchParams.group) q.set("group", searchParams.group);
    if (searchParams.protocol) q.set("protocol", searchParams.protocol);
    if (searchParams.region) q.set("region", searchParams.region);
    if (searchParams.tag) q.set("tag", searchParams.tag);
    return q.toString();
  }, [offset, searchParams]);

  const { data, error, isPending, refetch } = useQuery({
    queryKey: nyaKeys.nodes(endpoint, { ...searchParams, offset }),
    queryFn: () => api<NodePage>(`${endpoint}?${queryString}`),
  });

  const groupsQuery = useQuery({
    queryKey: nyaKeys.nodeGroups(),
    queryFn: () => api<Group[]>("/api/v1/admin/node-groups"),
    enabled: admin,
  });

  const sourcesQuery = useQuery({
    queryKey: nyaKeys.sources(),
    queryFn: () => api<Source[]>("/api/v1/admin/sources"),
    enabled: admin,
  });

  const groups = groupsQuery.data ?? [];
  const sources = sourcesQuery.data ?? [];

  const probes = useNodeProbes(admin && user ? user.id : null);
  const probeResults = useMemo(
    () => new Map((probes.job?.results ?? []).map((result) => [result.node_id, result])),
    [probes.job]
  );

  function updateFilter(key: keyof Omit<NodesSearchParams, "offset">, value: string) {
    onSearchParamsChange({
      ...searchParams,
      [key]: value || undefined,
      offset: undefined,
    });
  }

  async function openDetail(node: NodeItem) {
    setBusy(node.id);
    setActionError("");
    try {
      setEditing(await api<NodeDetail>(`${endpoint}/${node.id}`));
    } catch (reason) {
      setActionError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  async function saveTags(event: FormEvent) {
    event.preventDefault();
    if (!tagNode) return;
    setBusy("tags");
    setActionError("");
    try {
      await api(`/api/v1/admin/nodes/${tagNode.id}/tags`, {
        method: "PUT",
        body: JSON.stringify({
          tags: tags.filter((item) => item.key.trim() && item.value.trim()),
        }),
      });
      setTagNode(null);
      toast({ title: "节点标签已更新", variant: "success" });
      await refetch();
    } catch (reason) {
      setActionError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  const items = data?.items ?? [];
  const probeItems = items.filter((node) => node.enabled !== false);
  const pageSelected = !!probeItems.length && probeItems.every((node) => selected.has(node.id));
  const pageIndeterminate = !pageSelected && probeItems.some((node) => selected.has(node.id));

  function selectTargets(targets: ProbeTarget[], checked: boolean) {
    try {
      setSelected(toggleProbeTargets(selected, targets, checked));
      setActionError("");
    } catch (reason) {
      setActionError(failure(reason));
    }
  }

  function openProbe(targets: ProbeTarget[]) {
    setProbeTargets(targets);
    setProbeOpen(true);
  }

  const facets: {
    key: "source_id" | "group" | "region" | "protocol" | "tag";
    label: string;
    items: Facet[];
  }[] = [
    { key: "source_id", label: "全部来源", items: data?.sources ?? [] },
    {
      key: "group",
      label: "全部分组",
      items: admin
        ? groups.map((g) => ({ value: g.name, label: g.name, count: g.node_count }))
        : (data?.groups ?? []),
    },
    { key: "region", label: "全部地区", items: data?.regions ?? [] },
    { key: "protocol", label: "全部协议", items: data?.protocols ?? [] },
    { key: "tag", label: "全部标签", items: data?.tags ?? [] },
  ];

  const hasFilters = Boolean(
    searchParams.search ||
      searchParams.source_id ||
      searchParams.group ||
      searchParams.protocol ||
      searchParams.region ||
      searchParams.tag
  );

  return (
    <div className="container space-y-6 py-7">
      <PageHeader
        eyebrow="Node Explorer"
        title={admin ? "节点与分组" : "可用节点"}
        description={
          admin
            ? "浏览规范化节点、编辑连接参数或添加独立节点，并支持实时连通性与下载测速。"
            : "浏览管理员分配给你的可用节点与分组。"
        }
        actions={
          <>
            <Button variant="outline" onClick={() => void refetch()}>
              <RefreshCw className="h-4 w-4" />
              刷新
            </Button>
            {admin && (
              <Button
                onClick={() => {
                  setActionError("");
                  setEditing(null);
                }}
              >
                <Plus className="h-4 w-4" />
                添加节点
              </Button>
            )}
          </>
        }
      />

      {actionError && !tagNode && (
        <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          {actionError}
        </p>
      )}

      <section className="space-y-3 border-b border-border/80 pb-5">
        <form
          onSubmit={(event) => {
            event.preventDefault();
            updateFilter("search", searchDraft.trim());
          }}
          className="flex gap-2"
        >
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              aria-label="搜索节点"
              value={searchDraft}
              onChange={(event) => setSearchDraft(event.target.value)}
              className="pl-9"
              placeholder="搜索节点名称、来源或服务器地址…"
            />
          </div>
          <Button type="submit">搜索</Button>
        </form>

        <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-5">
          {facets.map(({ key, label, items: options }) => {
            const currentVal = searchParams[key] || ALL_VALUE;
            const selectOptions = [
              { value: ALL_VALUE, label },
              ...(searchParams[key] && !options.some((o) => o.value === searchParams[key])
                ? [{ value: searchParams[key]!, label: searchParams[key]! }]
                : []),
              ...options.map((item) => ({
                value: item.value,
                label: `${item.label} (${item.count})`,
              })),
            ];
            return (
              <SelectMenu
                key={key}
                ariaLabel={label}
                fullWidth
                value={currentVal}
                onValueChange={(val) => updateFilter(key, val === ALL_VALUE ? "" : val)}
                searchPlaceholder="筛选…"
                options={selectOptions}
              />
            );
          })}
        </div>

        {hasFilters && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setSearchDraft("");
              onSearchParamsChange({});
            }}
          >
            清除筛选
          </Button>
        )}
      </section>

      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        <p>
          共 <strong className="tabular-nums">{data?.total ?? 0}</strong> 个节点
        </p>
        {admin && (
          <Link className="text-xs font-medium text-primary hover:underline" to="/admin/profiles">
            按分组创建分发订阅 →
          </Link>
        )}
      </div>

      {admin && (
        <Card className="space-y-3 p-4" aria-label="节点批量检测">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-3 text-sm">
              <label className="flex cursor-pointer items-center gap-2">
                <Checkbox
                  aria-label="选择本页全部可检测节点"
                  checked={pageSelected}
                  indeterminate={pageIndeterminate}
                  disabled={!probeItems.length || isPending}
                  onChange={(event) => selectTargets(probeItems, event.target.checked)}
                />
                <span>选择本页</span>
              </label>
              <span className="text-muted-foreground">
                已选 <strong className="tabular-nums text-foreground">{selected.size}</strong> /{" "}
                {maxProbeNodes}
              </span>
              {selected.size > 0 && (
                <Button variant="ghost" size="sm" onClick={() => setSelected(new Map())}>
                  清除选择
                </Button>
              )}
            </div>
            <Button
              variant="secondary"
              disabled={!selected.size || isProbeActive(probes.job) || probes.restoring}
              onClick={() =>
                openProbe(Array.from(selected, ([id, name]) => ({ id, name })))
              }
            >
              <Activity className="h-4 w-4" />
              批量检测
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">
            选择会跨分页和筛选保留；每次最多 {maxProbeNodes} 个节点。已停用节点需先启用后再参与检测。
          </p>
          {(probes.job || probes.restoring || probes.error) && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border/80 pt-3 text-sm">
              <p className="break-words">
                {probes.job
                  ? `${jobLabels[probes.job.status]} · ${probes.job.completed} / ${probes.job.total}`
                  : probes.restoring
                    ? "正在恢复上次检测…"
                    : probes.error}
              </p>
              <Button variant="outline" size="sm" onClick={() => setProbeOpen(true)}>
                查看检测结果
              </Button>
            </div>
          )}
        </Card>
      )}

      <Card className="overflow-hidden">
        <EmptyState
          loading={isPending}
          loadingLabel="正在读取节点…"
          error={error instanceof Error ? error.message : ""}
          retryLabel="重试"
          onRetry={() => void refetch()}
          empty={!isPending && !error && items.length === 0}
          emptyTitle="没有符合条件的节点"
        />

        {items.length > 0 && (
          <div className="divide-y divide-border/80">
            {items.map((node) => (
              <article
                key={node.id}
                className="grid gap-3 p-4 transition-colors hover:bg-muted/20 xl:grid-cols-[minmax(180px,1.5fr)_minmax(120px,1fr)_minmax(130px,1fr)_auto] xl:items-center"
              >
                <div className="min-w-0">
                  <div className="flex items-start gap-2.5">
                    {admin && (
                      <Checkbox
                        className="mt-1"
                        aria-label={`选择节点 ${node.name}`}
                        title={node.enabled === false ? "启用节点后可检测" : undefined}
                        disabled={node.enabled === false && !selected.has(node.id)}
                        checked={selected.has(node.id)}
                        onChange={(event) => selectTargets([node], event.target.checked)}
                      />
                    )}
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="break-words font-medium">{node.name}</h2>
                        {node.enabled === false && <Badge variant="destructive">已停用</Badge>}
                        {node.overridden && <Badge variant="primary">自定义配置</Badge>}
                      </div>
                      <p className="mt-1 break-all font-mono text-xs text-muted-foreground">
                        {node.server}:{node.port}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {node.region_name || "未识别地区"} ·{" "}
                        <span className="uppercase">{node.protocol}</span>
                      </p>
                      {admin && <ProbeResultSummary result={probeResults.get(node.id)} compact />}
                    </div>
                  </div>
                </div>

                <div className="text-sm">
                  <p>{node.source_name}</p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {node.source_type === "manual"
                      ? "独立节点"
                      : `同步 ${formatDate(node.last_sync_at)}`}
                  </p>
                </div>

                <div className="space-y-2">
                  <div className="flex flex-wrap gap-1.5">
                    {node.groups?.length ? (
                      node.groups.map((group) => (
                        <button
                          key={group}
                          type="button"
                          onClick={() => updateFilter("group", group)}
                          className="rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary transition-colors hover:bg-primary/20"
                        >
                          {group}
                        </button>
                      ))
                    ) : (
                      <span className="text-xs text-muted-foreground">未分组</span>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {(node.tags ?? [])
                      .filter((tag) => tag.key !== "group")
                      .map((tag) => (
                        <Badge key={`${tag.key}:${tag.value}`} variant="outline">
                          {tag.key}:{tag.value}
                        </Badge>
                      ))}
                  </div>
                </div>

                {admin && (
                  <div className="flex flex-wrap gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={
                        node.enabled === false || isProbeActive(probes.job) || probes.restoring
                      }
                      title={node.enabled === false ? "启用节点后可检测" : undefined}
                      onClick={() => openProbe([node])}
                    >
                      <Activity className="h-3.5 w-3.5" />
                      检测
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy === node.id}
                      onClick={() => void openDetail(node)}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                      详情 / 编辑
                    </Button>
                    <Button
                      variant="outline"
                      size="icon"
                      className="h-8 w-8"
                      aria-label="编辑标签"
                      title="编辑标签"
                      onClick={() => {
                        setActionError("");
                        setTagNode(node);
                        setTags(
                          (node.tags ?? [])
                            .filter((tag) => tag.key !== "group")
                            .map(({ key, value, color }) => ({ key, value, color: color || "" }))
                        );
                      }}
                    >
                      <Tag className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                )}
              </article>
            ))}
          </div>
        )}
      </Card>

      {(offset > 0 || offset + 50 < (data?.total ?? 0)) && (
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            disabled={!offset}
            onClick={() =>
              onSearchParamsChange({
                ...searchParams,
                offset: Math.max(0, offset - 50) || undefined,
              })
            }
          >
            上一页
          </Button>
          <Button
            variant="outline"
            disabled={offset + 50 >= (data?.total ?? 0)}
            onClick={() =>
              onSearchParamsChange({
                ...searchParams,
                offset: offset + 50,
              })
            }
          >
            下一页
          </Button>
        </div>
      )}

      {admin && (
        <ProbePanel
          open={probeOpen}
          targets={probeTargets}
          probes={probes}
          onClose={() => setProbeOpen(false)}
        />
      )}

      <Sheet open={editing !== undefined} onOpenChange={(open) => !open && setEditing(undefined)}>
        <SheetContent closeLabel="关闭">
          <SheetHeader>
            <SheetTitle>
              {editing ? `节点详情 · ${editing.node.name}` : "添加独立节点"}
            </SheetTitle>
          </SheetHeader>
          <SheetBody>
            {editing !== undefined && (
              <NodeEditor
                key={editing?.id ?? "new"}
                detail={editing}
                groups={groups}
                sources={sources}
                onClose={() => setEditing(undefined)}
                onSaved={async (msg) => {
                  setEditing(undefined);
                  toast({ title: msg || "节点已保存", variant: "success" });
                  await Promise.all([
                    refetch(),
                    queryClient.invalidateQueries({ queryKey: nyaKeys.nodeGroups() }),
                    queryClient.invalidateQueries({ queryKey: nyaKeys.sources() }),
                  ]);
                }}
              />
            )}
          </SheetBody>
        </SheetContent>
      </Sheet>

      <Sheet open={!!tagNode} onOpenChange={(open) => !open && setTagNode(null)}>
        <SheetContent closeLabel="关闭">
          <SheetHeader>
            <SheetTitle>节点标签 · {tagNode?.name ?? ""}</SheetTitle>
          </SheetHeader>
          <SheetBody>
            <form onSubmit={saveTags} className="space-y-4">
              <div className="space-y-2">
                {tags.map((item, index) => (
                  <div key={index} className="grid grid-cols-[1fr_1fr_36px] gap-2">
                    <Input
                      aria-label="标签分类"
                      value={item.key}
                      placeholder="用途"
                      onChange={(event) =>
                        setTags((values) =>
                          values.map((tag, pos) =>
                            pos === index ? { ...tag, key: event.target.value } : tag
                          )
                        )
                      }
                    />
                    <Input
                      aria-label="标签值"
                      value={item.value}
                      placeholder="AI"
                      onChange={(event) =>
                        setTags((values) =>
                          values.map((tag, pos) =>
                            pos === index ? { ...tag, value: event.target.value } : tag
                          )
                        )
                      }
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label="移除标签"
                      onClick={() => setTags((values) => values.filter((_, pos) => pos !== index))}
                    >
                      <X className="h-4 w-4" />
                    </Button>
                  </div>
                ))}
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setTags((values) => [...values, { key: "", value: "" }])}
              >
                <Plus className="h-3.5 w-3.5" />
                添加标签
              </Button>
              {actionError && (
                <p role="alert" className="text-sm text-destructive">
                  {actionError}
                </p>
              )}
              <div className="flex justify-end gap-2 border-t border-border/80 pt-4">
                <Button type="button" variant="outline" onClick={() => setTagNode(null)}>
                  取消
                </Button>
                <Button type="submit" disabled={busy === "tags"}>
                  保存标签
                </Button>
              </div>
            </form>
          </SheetBody>
        </SheetContent>
      </Sheet>
    </div>
  );
}

const PROTOCOLS = ["hysteria2", "vless", "vmess", "ss", "trojan", "tuic"] as const;
const NEW_MANUAL_SOURCE = "__new_manual__";

function NodeEditor({
  detail,
  groups,
  sources,
  onClose,
  onSaved,
}: {
  detail: NodeDetail | null;
  groups: Group[];
  sources: Source[];
  onClose: () => void;
  onSaved: (message?: string) => Promise<void>;
}) {
  const [mode, setMode] = useState<"uri" | "form">(detail ? "form" : "uri");
  const [node, setNode] = useState<NodeConfig>(
    detail?.node ?? { name: "", protocol: "hysteria2", server: "", port: 443 }
  );
  const [options, setOptions] = useState(JSON.stringify(detail?.node.options ?? {}, null, 2));
  const [groupText, setGroupText] = useState((detail?.groups ?? []).join(", "));
  const [enabled, setEnabled] = useState(detail?.enabled ?? true);
  const [uri, setUri] = useState("");
  const [sourceID, setSourceID] = useState(NEW_MANUAL_SOURCE);
  const [sourceName, setSourceName] = useState("独立节点");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmAction, setConfirmAction] = useState<"delete" | "restore" | null>(null);

  const selectedGroups = Array.from(
    new Set(
      groupText
        .split(/[,，\n]/)
        .map((value) => value.trim())
        .filter(Boolean)
    )
  );

  function optionValue(key: string) {
    try {
      const value = (JSON.parse(options) as Record<string, unknown>)[key];
      return typeof value === "string" || typeof value === "number" ? String(value) : "";
    } catch {
      return "";
    }
  }

  function setOption(key: string, value: string) {
    try {
      const parsed = JSON.parse(options) as Record<string, unknown>;
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error();
      if (value) parsed[key] = value;
      else delete parsed[key];
      setOptions(JSON.stringify(parsed, null, 2));
      setError("");
    } catch {
      setError("请先修正高级参数 JSON，再编辑常用参数");
    }
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    setError("");
    const payload: Record<string, unknown> = { groups: selectedGroups, enabled };
    if (mode === "uri") {
      payload.uri = uri.trim();
    } else {
      try {
        const parsed = JSON.parse(options) as unknown;
        if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error();
        payload.node = {
          ...node,
          name: node.name.trim(),
          server: node.server.trim(),
          options: parsed,
        };
      } catch {
        setError("高级参数必须是有效的 JSON 对象");
        return;
      }
    }
    if (!detail) {
      if (sourceID !== NEW_MANUAL_SOURCE) payload.source_id = sourceID;
      else payload.source_name = sourceName.trim();
    }
    setBusy(true);
    try {
      await api(`/api/v1/admin/nodes${detail ? `/${detail.id}` : ""}`, {
        method: detail ? "PATCH" : "POST",
        body: JSON.stringify(payload),
      });
      await onSaved(detail ? "节点配置已保存" : "独立节点已创建");
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  async function executeRemove(restore: boolean) {
    if (!detail) return;
    setBusy(true);
    setError("");
    try {
      await api(`/api/v1/admin/nodes/${detail.id}${restore ? "/override" : ""}`, {
        method: "DELETE",
      });
      setConfirmAction(null);
      await onSaved(restore ? "已恢复上游节点配置" : "独立节点已删除");
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <form onSubmit={save} className="space-y-4">
        {detail && (
          <div className="rounded-lg bg-muted/50 p-3 text-sm">
            <p className="font-medium">
              {detail.source_name} · {detail.source_type === "manual" ? "独立节点" : "上游订阅节点"}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {detail.source_type === "manual"
                ? "保存后将参与该来源的订阅分发。"
                : "编辑作为本地覆盖保留；同一上游节点再次同步时不会覆盖你的修改。"}
            </p>
          </div>
        )}

        <SegmentedControl
          ariaLabel="节点编辑方式"
          fullWidth
          value={mode}
          onValueChange={setMode}
          options={[
            { value: "uri", label: detail ? "替换为节点链接" : "粘贴节点链接" },
            { value: "form", label: "手动配置参数" },
          ]}
        />

        {mode === "uri" ? (
          <FormField
            label="节点 URI"
            hint="一次添加一个节点。支持 hysteria2://、hy2://、vless://、vmess://、ss://、trojan://、tuic://。"
            required
          >
            <Textarea
              required
              className="font-mono text-xs"
              value={uri}
              onChange={(event) => setUri(event.target.value)}
              placeholder="hysteria2://password@server.example:443?sni=example.com#我的节点"
              autoComplete="off"
              spellCheck={false}
            />
          </FormField>
        ) : (
          <>
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="节点名称" required>
                <Input
                  required
                  value={node.name}
                  onChange={(event) => setNode({ ...node, name: event.target.value })}
                />
              </FormField>
              <FormField label="协议">
                <SelectMenu
                  ariaLabel="节点协议"
                  fullWidth
                  value={node.protocol}
                  onValueChange={(val) => setNode({ ...node, protocol: val })}
                  options={PROTOCOLS.map((p) => ({ value: p, label: p.toUpperCase() }))}
                />
              </FormField>
              <FormField label="服务器地址" required>
                <Input
                  required
                  value={node.server}
                  onChange={(event) => setNode({ ...node, server: event.target.value })}
                  placeholder="server.example.com"
                />
              </FormField>
              <FormField label="端口" required>
                <RollingNumberInput
                  ariaLabel="服务器端口"
                  min={1}
                  max={65535}
                  value={node.port || 443}
                  onValueChange={(val) => setNode({ ...node, port: Number(val) || 443 })}
                />
              </FormField>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              {["vless", "vmess", "tuic"].includes(node.protocol) && (
                <FormField label="UUID">
                  <Input
                    value={optionValue("uuid")}
                    onChange={(event) => setOption("uuid", event.target.value)}
                    autoComplete="off"
                  />
                </FormField>
              )}
              {["hysteria2", "ss", "trojan", "tuic"].includes(node.protocol) && (
                <FormField label="密码">
                  <Input
                    type="password"
                    showPasswordLabel="显示节点密码"
                    hidePasswordLabel="隐藏节点密码"
                    value={optionValue("password")}
                    onChange={(event) => setOption("password", event.target.value)}
                    autoComplete="off"
                  />
                </FormField>
              )}
              <FormField label="SNI">
                <Input
                  value={optionValue("sni")}
                  onChange={(event) => setOption("sni", event.target.value)}
                  placeholder="可选"
                />
              </FormField>
              {node.protocol === "ss" && (
                <FormField label="加密方式">
                  <Input
                    value={optionValue("cipher")}
                    onChange={(event) => setOption("cipher", event.target.value)}
                    placeholder="aes-128-gcm"
                  />
                </FormField>
              )}
            </div>

            <Collapsible title="完整协议参数（高级 JSON）">
              <FormField
                label="options"
                hint="包含全部协议参数，可编辑 Reality、TLS、传输、混淆等配置。"
              >
                <Textarea
                  className="min-h-40 font-mono text-xs"
                  value={options}
                  onChange={(event) => setOptions(event.target.value)}
                  spellCheck={false}
                />
              </FormField>
            </Collapsible>
          </>
        )}

        {!detail && (
          <div className="space-y-3">
            <FormField
              label="归属来源"
              hint="用户需要该来源的授权，才能通过分发订阅使用这些节点。"
            >
              <SelectMenu
                ariaLabel="归属来源"
                fullWidth
                value={sourceID}
                onValueChange={setSourceID}
                options={[
                  { value: NEW_MANUAL_SOURCE, label: "新建独立节点来源" },
                  ...sources
                    .filter((source) => source.type === "manual" && source.enabled)
                    .map((source) => ({ value: source.id, label: source.name })),
                ]}
              />
            </FormField>
            {sourceID === NEW_MANUAL_SOURCE && (
              <FormField label="独立节点来源名称" required>
                <Input
                  required
                  value={sourceName}
                  onChange={(event) => setSourceName(event.target.value)}
                />
              </FormField>
            )}
          </div>
        )}

        <FormField label="分组" hint="用逗号分隔多个分组；输入新名称即可创建分组。">
          <Input
            value={groupText}
            onChange={(event) => setGroupText(event.target.value)}
            placeholder="自建, 香港, AI"
          />
        </FormField>

        {groups.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {groups.map((group) => {
              const active = selectedGroups.includes(group.name);
              return (
                <button
                  type="button"
                  key={group.name}
                  className={`rounded-full border px-2.5 py-0.5 text-xs transition-colors ${
                    active
                      ? "border-primary bg-primary/10 text-primary"
                      : "border-border hover:bg-muted"
                  }`}
                  onClick={() =>
                    setGroupText(
                      (active
                        ? selectedGroups.filter((value) => value !== group.name)
                        : [...selectedGroups, group.name]
                      ).join(", ")
                    )
                  }
                >
                  {group.name}
                </button>
              );
            })}
          </div>
        )}

        <div className="flex items-center justify-between rounded-lg border border-border/80 bg-muted/25 p-3 text-sm">
          <span className="font-medium">启用节点并加入分发</span>
          <Switch aria-label="启用节点" checked={enabled} onCheckedChange={setEnabled} />
        </div>

        {error && (
          <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-between gap-2 border-t border-border/80 pt-4">
          <div>
            {detail?.source_type === "manual" ? (
              <Button
                type="button"
                variant="destructive"
                disabled={busy}
                onClick={() => setConfirmAction("delete")}
              >
                <Trash2 className="h-4 w-4" />
                删除
              </Button>
            ) : (
              detail?.overridden && (
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() => setConfirmAction("restore")}
                >
                  <Undo2 className="h-4 w-4" />
                  恢复上游
                </Button>
              )
            )}
          </div>
          <div className="flex gap-2">
            <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
              取消
            </Button>
            <Button type="submit" disabled={busy}>
              {busy ? "保存中…" : "保存节点"}
            </Button>
          </div>
        </div>
      </form>

      <ConfirmDialog
        open={confirmAction !== null}
        onOpenChange={(open) => !open && setConfirmAction(null)}
        title={
          confirmAction === "restore"
            ? "恢复上游配置？"
            : `删除独立节点「${detail?.node.name || ""}」？`
        }
        description={
          confirmAction === "restore"
            ? "本地自定义参数、启用状态与分组覆盖将被移除，恢复为上游订阅原始配置。"
            : "删除后该独立节点将从所有关联分发订阅中移除。"
        }
        confirmLabel={confirmAction === "restore" ? "确认恢复" : "确认删除"}
        cancelLabel="取消"
        variant={confirmAction === "delete" ? "destructive" : "default"}
        loading={busy}
        onConfirm={() => executeRemove(confirmAction === "restore")}
      />
    </>
  );
}
