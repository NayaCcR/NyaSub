import { FormEvent, useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Pencil, Plus, RefreshCw } from "lucide-react";
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  SelectMenu,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  StatusBadge,
  Switch,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { nyaKeys } from "@/lib/queries";
import { SourceTrafficDisplay, type SourceTraffic } from "@/components/ui/source-traffic";

type Source = SourceTraffic & {
  id: string;
  name: string;
  remark: string;
  type: string;
  enabled: boolean;
  status: string;
  node_count: number;
  expire_at: string | null;
  last_sync_at: string | null;
  last_attempt_at?: string | null;
  last_error?: string;
};

type SaveResult = { removed?: boolean; id?: string; sync_status?: string; sync_error?: string };
const failure = (reason: unknown) => (reason instanceof Error ? reason.message : "操作失败，请重试");

const SOURCE_TYPE_OPTIONS = [
  { value: "auto", label: "自动识别" },
  { value: "clash", label: "Clash YAML" },
  { value: "singbox", label: "sing-box JSON" },
  { value: "uri", label: "节点 URI / Base64" },
] as const;

export function SourcesPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [editing, setEditing] = useState<Source | null | undefined>(undefined);
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [pollUntil, setPollUntil] = useState(0);
  const [pending, setPending] = useState<{ id: string; previousAttempt?: string | null } | null>(null);

  const isPolling = pollUntil > 0;
  const sourcesQuery = useQuery({
    queryKey: nyaKeys.sources(),
    queryFn: () => api<Source[]>("/api/v1/admin/sources"),
    refetchInterval: isPolling ? 3000 : false,
  });

  const data = sourcesQuery.data;
  const loading = sourcesQuery.isLoading;
  const error = sourcesQuery.error ? failure(sourcesQuery.error) : "";

  useEffect(() => {
    if (!pending || !data) return;
    const source = data.find((item) => item.id === pending.id);
    if (!source?.last_attempt_at || source.last_attempt_at === pending.previousAttempt) return;
    const failed =
      !source.last_sync_at ||
      new Date(source.last_attempt_at).getTime() > new Date(source.last_sync_at).getTime();
    setPending(null);
    setPollUntil(0);
    if (failed) {
      setNotice("");
      setActionError(`「${source.name}」同步失败，请在同步记录中查看原因。`);
    } else {
      const msg = `「${source.name}」已同步，共 ${source.node_count} 个节点。${
        source.remaining == null ? "上游未提供完整流量统计。" : "流量统计已更新。"
      }`;
      setNotice(msg);
      toast({ title: "订阅来源同步完成", description: msg, variant: "success" });
    }
  }, [data, pending, toast]);

  useEffect(() => {
    if (!pollUntil) return;
    const remainingMs = Math.max(0, pollUntil - Date.now());
    const timer = window.setTimeout(() => {
      setPollUntil(0);
      setPending(null);
      setNotice("同步仍在处理中，稍后点击刷新或在同步记录中查看结果。");
    }, remainingMs);
    return () => window.clearTimeout(timer);
  }, [pollUntil]);

  async function sync(source: Source) {
    setBusy(source.id);
    setActionError("");
    setNotice("");
    try {
      await api(`/api/v1/admin/sources/${source.id}/sync`, { method: "POST" });
      setNotice(`已提交「${source.name}」同步，节点与流量会在完成后更新。`);
      setPending({ id: source.id, previousAttempt: source.last_attempt_at });
      setPollUntil(Date.now() + 45000);
      await queryClient.invalidateQueries({ queryKey: nyaKeys.sources() });
    } catch (reason) {
      setActionError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="mx-auto max-w-[1280px] space-y-6 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow="Sources"
        title="订阅来源"
        description="导入上游订阅并自动同步节点与流量；独立节点也可作为来源参与聚合分发。"
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => void sourcesQuery.refetch()}
              disabled={sourcesQuery.isFetching}
            >
              <RefreshCw className={`h-4 w-4 ${sourcesQuery.isFetching ? "animate-spin" : ""}`} />
              刷新
            </Button>
            <Button onClick={() => setEditing(null)}>
              <Plus className="h-4 w-4" />
              导入订阅
            </Button>
          </>
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground">
        <p>流量来自上游上报的 Subscription-Userinfo，多个来源额度分别计算。</p>
        <Link className="inline-flex items-center gap-1 font-medium text-primary hover:underline" to="/nodes">
          添加独立节点
          <ArrowUpRight className="h-3.5 w-3.5" />
        </Link>
      </div>

      {actionError && (
        <p role="alert" className="rounded-xl border border-destructive/25 bg-destructive/10 px-4 py-3 text-sm text-destructive">
          {actionError}
        </p>
      )}
      {notice && (
        <p role="status" className="rounded-xl border border-primary/20 bg-primary/10 px-4 py-3 text-sm text-primary">
          {notice}
        </p>
      )}

      <EmptyState
        loading={loading && !data}
        loadingLabel="正在加载订阅来源…"
        error={error}
        retryLabel="重试"
        onRetry={() => void sourcesQuery.refetch()}
        empty={!loading && !error && !data?.length}
        emptyTitle="尚未配置订阅来源"
        emptyDescription="点击右上角「导入订阅」添加上游机场链接，或前往节点页添加独立节点。"
      />

      {data?.length ? (
        <div className="grid gap-4 lg:grid-cols-2">
          {data.map((source, index) => {
            const syncFailed =
              source.last_attempt_at &&
              (!source.last_sync_at ||
                new Date(source.last_attempt_at).getTime() > new Date(source.last_sync_at).getTime());
            return (
              <Card
                key={source.id}
                style={{ animationDelay: `${Math.min(index * 45, 240)}ms` }}
                className="nya-card-lift animate-nya-fade-up flex flex-col justify-between gap-5 border-border/80 bg-card/85 p-5 backdrop-blur-md"
              >
                <div className="space-y-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="truncate text-lg font-semibold text-foreground">{source.name}</h2>
                        <StatusBadge status={source.enabled ? source.status : "disabled"} />
                      </div>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {source.type === "manual" ? "独立节点来源" : "上游订阅"}
                        {source.remark ? ` · ${source.remark}` : ""}
                      </p>
                    </div>
                    <Link
                      to="/nodes"
                      search={{ source_id: source.id }}
                      className="shrink-0"
                    >
                      <Badge variant="default" className="cursor-pointer transition-opacity hover:opacity-85">
                        {source.node_count ?? 0} 个节点
                      </Badge>
                    </Link>
                  </div>

                  <div className="space-y-2 rounded-xl bg-muted/35 p-3.5">
                    <div className="flex items-start justify-between gap-3 text-xs">
                      <span className="text-muted-foreground">剩余流量</span>
                      <div className="text-right tabular-nums">
                        <SourceTrafficDisplay source={source} />
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-[11px] text-muted-foreground">
                      <span>到期：{source.type === "manual" ? "不适用" : formatDate(source.expire_at)}</span>
                      <span>
                        {source.type === "manual"
                          ? "在节点页直接维护"
                          : `最近同步：${formatDate(source.last_sync_at)}`}
                      </span>
                    </div>
                  </div>

                  {syncFailed && (
                    <Link className="inline-block text-xs font-medium text-destructive hover:underline" to="/admin/sync">
                      最近一次同步失败，前往同步记录排查 →
                    </Link>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border/75 pt-4">
                  <Link
                    to="/nodes"
                    search={{ source_id: source.id }}
                    className="text-xs font-medium text-primary hover:underline"
                  >
                    查看节点与分组 →
                  </Link>
                  <div className="flex items-center gap-2">
                    {source.type !== "manual" && (
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={busy === source.id || !source.enabled}
                        onClick={() => void sync(source)}
                      >
                        <RefreshCw className={`h-3.5 w-3.5 ${busy === source.id ? "animate-spin" : ""}`} />
                        同步
                      </Button>
                    )}
                    <Button variant="outline" size="sm" onClick={() => setEditing(source)}>
                      <Pencil className="h-3.5 w-3.5" />
                      编辑
                    </Button>
                  </div>
                </div>
              </Card>
            );
          })}
        </div>
      ) : null}

      <Sheet open={editing !== undefined} onOpenChange={(open) => !open && setEditing(undefined)}>
        <SheetContent side="right" closeLabel="关闭来源面板">
          <SheetHeader>
            <SheetTitle>{editing ? `编辑来源 · ${editing.name}` : "导入订阅来源"}</SheetTitle>
            <SheetDescription>
              {editing?.type === "manual" ? "独立节点来源" : "远程订阅链接保存后只写不回显"}
            </SheetDescription>
          </SheetHeader>
          <SheetBody>
            {editing !== undefined && (
              <SourceEditor
                key={editing?.id ?? "new"}
                source={editing}
                onClose={() => setEditing(undefined)}
                onSaved={async (result) => {
                  setEditing(undefined);
                  setActionError("");
                  if (result?.sync_status === "pending") {
                    setNotice("来源已保存，正在自动同步。节点与流量将在完成后出现。");
                    if (result.id) setPending({ id: result.id });
                    setPollUntil(Date.now() + 45000);
                  } else if (result?.sync_status === "failed") {
                    setActionError(`来源已保存，但自动同步未启动：${result.sync_error || "请重试同步"}`);
                  } else {
                    const msg = result?.removed ? "来源已移除。" : "来源已保存。";
                    setNotice(msg);
                    toast({ title: msg, variant: result?.removed ? "default" : "success" });
                  }
                  await queryClient.invalidateQueries({ queryKey: nyaKeys.sources() });
                }}
              />
            )}
          </SheetBody>
        </SheetContent>
      </Sheet>
    </div>
  );
}

function SourceEditor({
  source,
  onClose,
  onSaved,
}: {
  source: Source | null;
  onClose: () => void;
  onSaved: (result?: SaveResult) => Promise<void>;
}) {
  const [name, setName] = useState(source?.name ?? "");
  const [remark, setRemark] = useState(source?.remark ?? "");
  const [url, setURL] = useState("");
  const [type, setType] = useState(source?.type && source.type !== "manual" ? source.type : "auto");
  const [enabled, setEnabled] = useState(source?.enabled ?? true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmRemoveOpen, setConfirmRemoveOpen] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const payload: Record<string, unknown> = {
      name: name.trim(),
      remark,
      enabled,
    };
    if (source?.type !== "manual") {
      payload.type = type;
      if (url.trim()) payload.url = url.trim();
    }
    setBusy(true);
    try {
      const result = await api<SaveResult | undefined>(`/api/v1/admin/sources${source ? `/${source.id}` : ""}`, {
        method: source ? "PATCH" : "POST",
        body: JSON.stringify(payload),
      });
      await onSaved(result);
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!source) return;
    setBusy(true);
    setError("");
    try {
      await api(`/api/v1/admin/sources/${source.id}`, { method: "DELETE" });
      setConfirmRemoveOpen(false);
      await onSaved({ removed: true });
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <form onSubmit={submit} className="space-y-4">
        <FormField label="来源名称" required>
          <Input
            required
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="例如：主力订阅"
          />
        </FormField>
        <FormField label="备注">
          <Input value={remark} onChange={(event) => setRemark(event.target.value)} />
        </FormField>
        {source?.type !== "manual" && (
          <>
            <FormField
              label="订阅地址"
              required={!source}
              hint={
                source
                  ? "留空保留现有地址。保存后可点击同步更新节点。"
                  : "保存后自动同步，支持订阅地址提供的流量信息。"
              }
            >
              <Input
                required={!source}
                type="url"
                value={url}
                onChange={(event) => setURL(event.target.value)}
                autoComplete="off"
                placeholder={source ? "已保存，输入新地址以替换" : "https://…"}
              />
            </FormField>
            <FormField label="输入格式">
              <SelectMenu
                ariaLabel="输入格式"
                fullWidth
                searchable={false}
                value={type}
                options={SOURCE_TYPE_OPTIONS}
                onValueChange={setType}
              />
            </FormField>
          </>
        )}
        <label className="flex items-center justify-between gap-3 rounded-xl border border-border/80 bg-muted/25 p-3.5 text-sm font-medium">
          <span>启用此来源</span>
          <Switch checked={enabled} onCheckedChange={setEnabled} aria-label="启用此来源" />
        </label>
        <p className="text-xs leading-5 text-muted-foreground">
          停用来源后，其中的节点会从用户订阅中移除。分发给其他用户前，请在「用户与权限」中授予来源和订阅权限。
        </p>
        {error && (
          <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive">
            {error}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2 border-t border-border/75 pt-4">
          {source && (
            <Button
              type="button"
              variant="destructive"
              className="mr-auto"
              disabled={busy}
              onClick={() => setConfirmRemoveOpen(true)}
            >
              移除来源
            </Button>
          )}
          <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button type="submit" disabled={busy}>
            {busy ? "保存中…" : "保存来源"}
          </Button>
        </div>
      </form>

      <ConfirmDialog
        open={confirmRemoveOpen}
        onOpenChange={setConfirmRemoveOpen}
        title={source ? `移除来源「${source.name}」？` : "移除订阅来源"}
        description="将同时移除该来源及其分发授权，其下节点将不再出现在订阅中。"
        confirmLabel="确认移除"
        cancelLabel="取消"
        variant="destructive"
        loading={busy}
        onConfirm={remove}
      />
    </>
  );
}

export default SourcesPage;
