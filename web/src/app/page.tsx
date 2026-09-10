"use client";

import { Activity, Clock3, Database, HardDrive, Link2 } from "lucide-react";
import Link from "next/link";
import { DataState, PageHeader, StatCard, StatusBadge } from "@/components/ui/core";
import { SourceTrafficDisplay, SourceTraffic } from "@/components/ui/source-traffic";
import { formatBytes } from "@/lib/format";
import { useApiData } from "@/lib/use-api-data";
import { useAuth } from "@/components/providers/auth-provider";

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

export default function DashboardPage() {
  const { user } = useAuth();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const { data, error, loading, refresh } = useApiData<Dashboard>("/api/v1/dashboard");
  const profiles = data?.profiles ?? [];
  const sources = data?.sources ?? [];

  return (
    <div className="container space-y-7 py-7">
      <PageHeader title="分发总览" description="管理订阅来源与独立节点，整理分组，为用户提供统一订阅链接。" actions={<Link href="/nodes" className="focus-ring inline-flex h-9 items-center rounded-md border border-border bg-background px-3 text-sm font-medium hover:bg-muted">浏览节点</Link>} />
      <DataState loading={loading} error={error} empty={!data} onRetry={refresh} />
      {data && (
        <>
          <section className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label="订阅来源" value={data.source_count} detail="当前已授权并启用" icon={<Database className="h-4 w-4" />} />
            <StatCard label={data.unknown_traffic_source_count ? "已知来源剩余流量" : "来源剩余流量"} value={formatBytes(data.remaining_bytes)} detail={data.unknown_traffic_source_count ? `${data.unknown_traffic_source_count} 个来源未提供完整流量；额度不可互用` : "各上游来源额度分别计算"} icon={<HardDrive className="h-4 w-4" />} />
            <StatCard label="即将过期" value={data.expiring_count} detail="未来 7 天" icon={<Clock3 className="h-4 w-4" />} />
            <StatCard label="同步异常" value={data.sync_errors} detail={data.sync_errors ? "需要管理员处理" : "所有来源同步正常"} icon={<Activity className="h-4 w-4" />} />
          </section>

          <section>
            <h2 className="mb-3 font-semibold">订阅资源状态</h2>
            <div className="overflow-hidden rounded-lg border border-border bg-card">
              {sources.length ? (
                <div className="divide-y divide-border">
                  {sources.map((source) => (
                    <div key={source.id} className="grid gap-3 p-4 sm:grid-cols-[minmax(180px,1fr)_120px_150px_100px] sm:items-center">
                      <div>
                        <div className="flex items-center gap-2"><h3 className="font-medium">{source.name}</h3><StatusBadge status={source.status} /></div>
                        <p className="mt-1 text-xs text-muted-foreground">{source.node_count} 个节点</p>
                      </div>
                      <div><p className="text-xs text-muted-foreground">剩余流量</p><div className="mt-1"><SourceTrafficDisplay source={source} /></div></div>
                      <div><p className="text-xs text-muted-foreground">到期</p><p className="mt-1 text-sm">{source.expire_at ? new Date(source.expire_at).toLocaleDateString() : "未知"}</p></div>
                      <div><p className="text-xs text-muted-foreground">同步</p><p className="mt-1 text-sm">{source.type === "manual" ? "独立节点" : source.last_sync_at ? new Date(source.last_sync_at).toLocaleDateString() : "未同步"}</p></div>
                    </div>
                  ))}
                </div>
              ) : <p className="p-8 text-center text-sm text-muted-foreground">尚未分配订阅来源</p>}
            </div>
          </section>

          <section>
            <div className="mb-3"><h2 className="font-semibold">我的分发订阅</h2><p className="text-sm text-muted-foreground">每条订阅自动聚合已授权来源中符合分组条件的节点。</p></div>
            <div className="grid gap-3 lg:grid-cols-2">
              {profiles.length ? profiles.map((profile) => (
                <article key={profile.profile_id} className="rounded-lg border border-border bg-card p-4">
                  <div className="flex items-start justify-between gap-3"><div><h3 className="font-medium">{profile.profile_name}</h3><p className="mt-1 text-xs text-muted-foreground">{profile.target_format} · {profile.rule_name}</p></div><StatusBadge status={profile.enabled ? profile.provider_status : "disabled"} /></div>
                  <div className="mt-4 grid grid-cols-2 gap-3 border-t border-border pt-3 text-sm"><div><p className="text-xs text-muted-foreground">转换服务</p><p className="mt-1">{profile.provider_name}</p></div><div><p className="text-xs text-muted-foreground">短链</p><div className="mt-1 flex items-center gap-1.5"><Link2 className="h-3.5 w-3.5 text-muted-foreground" /><span>{profile.short_link_status}</span></div></div></div>
                </article>
              )) : <div className="rounded-lg border border-dashed border-border p-8 text-center text-sm text-muted-foreground lg:col-span-2"><p>当前账户没有可用分发订阅</p>{admin ? <Link className="mt-3 inline-flex h-9 items-center rounded-md bg-primary px-3 font-medium text-primary-foreground" href="/admin/profiles">创建分发订阅</Link> : <p className="mt-2 text-xs">请联系管理员分配来源和分发订阅</p>}</div>}
            </div>
          </section>
        </>
      )}
    </div>
  );
}
