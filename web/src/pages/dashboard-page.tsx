import { Activity, ArrowUpRight, Clock3, Database, HardDrive, KeyRound, Link2, RefreshCw } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Button,
  Card,
  EmptyState,
  PageHeader,
  ProgressBar,
  StatCard,
  StatusBadge,
  TiltCard,
  useToast,
} from "@nayaccr/ui";
import { api, hasPermission } from "@/lib/api";
import { formatBytes, formatDate } from "@/lib/format";
import { nyaKeys } from "@/lib/queries";
import { siteConfig } from "@/lib/site-config";
import { SourceTrafficDisplay, type SourceTraffic } from "@/components/ui/source-traffic";
import { useAuth } from "@/components/providers/auth-provider";
import { useI18n } from "@/components/providers/locale-provider";

type Profile = {
  profile_id: string;
  profile_name: string;
  target_format: string;
  provider_name: string;
  provider_status: string;
  rule_name: string;
  short_link_status: string;
  enabled: boolean;
};

type Source = SourceTraffic & {
  id: string;
  name: string;
  node_count: number;
  total: number | null;
  remaining: number | null;
  expire_at: string | null;
  last_sync_at: string | null;
  status: string;
};

type Dashboard = {
  source_count: number;
  expiring_count: number;
  sync_errors: number;
  remaining_bytes: number | null;
  unknown_traffic_source_count?: number;
  known_traffic_source_count?: number;
  profiles?: Profile[] | null;
  sources?: Source[] | null;
};

function trafficRatio(source: Source): number | null {
  if (source.total == null || source.total <= 0 || source.remaining == null) return null;
  return Math.max(0, Math.min(100, Math.round((source.remaining / source.total) * 100)));
}

export function DashboardPage() {
  const { user } = useAuth();
  const { t } = useI18n();
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const canRefresh = hasPermission(user, "sync_execute");

  const { data, error, isPending, refetch } = useQuery({
    queryKey: nyaKeys.dashboard(),
    queryFn: () => api<Dashboard>("/api/v1/dashboard"),
  });

  const refreshSourceMutation = useMutation({
    mutationFn: (source: Source) =>
      api(`/api/v1/me/sources/${source.id}/refresh`, { method: "POST" }),
    onSuccess: (_res, source) => {
      toast({
        title: `已提交「${source.name}」同步请求`,
        description: "后台同步完成后，节点与流量统计将自动更新。",
        variant: "success",
      });
      void queryClient.invalidateQueries({ queryKey: nyaKeys.dashboard() });
    },
    onError: (reason) => {
      toast({
        title: "无法提交刷新请求",
        description: reason instanceof Error ? reason.message : "请稍后重试",
        variant: "error",
      });
    },
  });

  const profiles = data?.profiles ?? [];
  const sources = data?.sources ?? [];

  const quickLinks = siteConfig.navGroups
    .flatMap((group) => group.items)
    .filter((item) => item.href !== "/" && hasPermission(user, item.permission));

  return (
    <div className="container space-y-7 py-7">
      <PageHeader
        eyebrow="Overview"
        title="分发总览"
        description="集中管理上游订阅来源与独立节点，按规则模板输出统一专属订阅链接。"
        actions={
          <>
            <Button variant="outline" onClick={() => void refetch()}>
              <RefreshCw className="h-4 w-4" />
              刷新
            </Button>
            <Button asChild>
              <Link to="/subscription">
                <KeyRound className="h-4 w-4" />
                我的订阅
              </Link>
            </Button>
          </>
        }
      />

      <EmptyState
        loading={isPending}
        loadingLabel="正在读取总览数据…"
        error={error instanceof Error ? error.message : ""}
        retryLabel="重试"
        onRetry={() => void refetch()}
      />

      {data && (
        <>
          <section className="grid gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
            <TiltCard maxTilt={5} className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none">
              <StatCard
                className="h-full"
                label="订阅来源"
                value={data.source_count}
                detail="当前已授权并启用"
                icon={<Database className="h-4 w-4" />}
              />
            </TiltCard>
            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "45ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label={data.unknown_traffic_source_count ? "已知来源剩余流量" : "来源剩余流量"}
                value={formatBytes(data.remaining_bytes)}
                detail={
                  data.unknown_traffic_source_count
                    ? `${data.unknown_traffic_source_count} 个来源未上报完整流量；额度独立计算`
                    : "各上游来源额度分别计算"
                }
                icon={<HardDrive className="h-4 w-4" />}
              />
            </TiltCard>
            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "90ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label="7 日内到期"
                value={data.expiring_count}
                detail="即将到期的上游来源"
                icon={<Clock3 className="h-4 w-4" />}
              />
            </TiltCard>
            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "135ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label="同步异常"
                value={data.sync_errors}
                detail={data.sync_errors ? "需要检查同步记录" : "所有来源同步正常"}
                icon={<Activity className="h-4 w-4" />}
              />
            </TiltCard>
          </section>

          <div className="grid gap-6 xl:grid-cols-[minmax(0,1.45fr)_minmax(320px,0.95fr)] xl:items-start">
            <section className="space-y-3">
              <div className="flex items-center justify-between">
                <h2 className="text-base font-semibold">订阅资源状态</h2>
                <Link to="/nodes" className="text-xs font-medium text-primary hover:underline">
                  浏览全部节点 →
                </Link>
              </div>
              <Card className="overflow-hidden">
                {sources.length ? (
                  <div className="divide-y divide-border/80">
                    {sources.map((source) => {
                      const ratio = trafficRatio(source);
                      const syncingThis =
                        refreshSourceMutation.isPending &&
                        refreshSourceMutation.variables?.id === source.id;
                      return (
                        <article
                          key={source.id}
                          className="flex flex-col gap-4 p-4 transition-colors hover:bg-muted/25 sm:flex-row sm:items-center sm:justify-between"
                        >
                          <div className="min-w-0 flex-1 space-y-2">
                            <div className="flex flex-wrap items-center gap-2">
                              <h3 className="font-medium text-foreground">{source.name}</h3>
                              <StatusBadge status={source.status} />
                            </div>
                            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                              <Link
                                to="/nodes"
                                search={{ source_id: source.id }}
                                className="font-medium text-primary hover:underline"
                              >
                                {source.node_count} 个节点
                              </Link>
                              <span>到期：{source.type === "manual" ? "不适用" : formatDate(source.expire_at)}</span>
                              <span>同步：{source.type === "manual" ? "独立节点" : formatDate(source.last_sync_at)}</span>
                            </div>
                            {ratio !== null && (
                              <ProgressBar
                                ariaLabel={`${source.name} 剩余流量占比`}
                                value={ratio}
                                max={100}
                                className="max-w-xs"
                              />
                            )}
                          </div>

                          <div className="flex items-center justify-between gap-4 sm:justify-end">
                            <div className="text-left sm:text-right">
                              <p className="text-[11px] text-muted-foreground">剩余流量</p>
                              <div className="mt-0.5 tabular-nums">
                                <SourceTrafficDisplay source={source} />
                              </div>
                            </div>
                            {canRefresh && source.type !== "manual" && (
                              <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                disabled={syncingThis}
                                onClick={() => refreshSourceMutation.mutate(source)}
                              >
                                <RefreshCw className={`h-3.5 w-3.5 ${syncingThis ? "animate-spin" : ""}`} />
                                {syncingThis ? "排队中" : "同步"}
                              </Button>
                            )}
                          </div>
                        </article>
                      );
                    })}
                  </div>
                ) : (
                  <EmptyState empty emptyTitle="尚未分配订阅来源" />
                )}
              </Card>
            </section>

            <aside className="space-y-6">
              <section className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-base font-semibold">我的分发订阅</h2>
                  {profiles.length > 0 && (
                    <Link to="/subscription" className="text-xs font-medium text-primary hover:underline">
                      管理链接 →
                    </Link>
                  )}
                </div>

                <div className="space-y-3">
                  {profiles.length ? (
                    profiles.map((profile) => (
                      <Link key={profile.profile_id} to="/subscription" className="block">
                        <TiltCard maxTilt={5} className="p-4">
                          <div className="flex items-start justify-between gap-3">
                            <div className="min-w-0">
                              <h3 className="truncate font-medium">{profile.profile_name}</h3>
                              <p className="mt-1 truncate text-xs text-muted-foreground">
                                {profile.target_format} · {profile.rule_name}
                              </p>
                            </div>
                            <StatusBadge status={profile.enabled ? profile.provider_status : "disabled"} />
                          </div>
                          <div className="mt-3.5 flex items-center justify-between border-t border-border/75 pt-3 text-xs text-muted-foreground">
                            <span className="truncate">{profile.provider_name}</span>
                            <span className="inline-flex shrink-0 items-center gap-1">
                              <Link2 className="h-3.5 w-3.5" />
                              {profile.short_link_status}
                            </span>
                          </div>
                        </TiltCard>
                      </Link>
                    ))
                  ) : (
                    <Card className="border-dashed p-7 text-center text-sm text-muted-foreground">
                      <p>当前账户没有可用分发订阅</p>
                      {admin ? (
                        <Button asChild size="sm" className="mt-3">
                          <Link to="/admin/profiles">创建分发订阅</Link>
                        </Button>
                      ) : (
                        <p className="mt-2 text-xs">请联系管理员分配来源与分发订阅</p>
                      )}
                    </Card>
                  )}
                </div>
              </section>

              <section className="space-y-3">
                <h2 className="text-base font-semibold">快捷入口</h2>
                <div className="grid grid-cols-2 gap-2">
                  {quickLinks.map((item) => {
                    const Icon = item.icon;
                    return (
                      <Link
                        key={item.href}
                        to={item.href}
                        className="nya-card-lift group flex items-center gap-2.5 rounded-xl border border-border/80 bg-card/85 p-3 text-xs font-medium transition-all"
                      >
                        <span className="grid h-7 w-7 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary">
                          <Icon className="h-3.5 w-3.5" />
                        </span>
                        <span className="min-w-0 flex-1 truncate">{t(item.labelKey)}</span>
                        <ArrowUpRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
                      </Link>
                    );
                  })}
                </div>
              </section>
            </aside>
          </div>
        </>
      )}
    </div>
  );
}
