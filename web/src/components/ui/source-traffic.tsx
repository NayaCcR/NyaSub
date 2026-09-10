import { formatBytes, formatDate } from "@/lib/format";

export type SourceTraffic = { type?: string; upload?: number | null; download?: number | null; total?: number | null; remaining?: number | null; traffic_status?: string; stats_updated_at?: string | null };

export function SourceTrafficDisplay({ source }: { source: SourceTraffic }) {
  if (source.type === "manual") return <span className="text-xs text-muted-foreground">独立节点不提供流量统计</span>;
  const known = source.remaining !== null && source.remaining !== undefined;
  return <div className="space-y-1"><p className="text-sm font-medium">{known ? formatBytes(source.remaining) : "上游未提供完整流量"}</p>{source.total != null && <p className="text-xs text-muted-foreground">总量 {formatBytes(source.total)}</p>}{(source.upload != null || source.download != null) && <p className="text-xs text-muted-foreground">↑ {formatBytes(source.upload)} / ↓ {formatBytes(source.download)}</p>}{source.traffic_status === "stale" && <p className="text-xs text-amber-700 dark:text-amber-300" title={formatDate(source.stats_updated_at)}>上次上报数据</p>}{source.traffic_status === "partial" && <p className="text-xs text-muted-foreground">上游仅上报部分统计</p>}{known && source.total != null && source.total > 0 && <div role="meter" aria-label="剩余流量比例" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.max(0, Math.min(100, source.remaining! / source.total * 100))} className="h-1.5 max-w-40 overflow-hidden rounded-full bg-muted"><div className="h-full rounded-full bg-primary" style={{ width: `${Math.max(0, Math.min(100, source.remaining! / source.total * 100))}%` }} /></div>}</div>;
}
