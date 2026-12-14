import { Badge, ProgressBar } from "@nayaccr/ui";
import { formatBytes, formatDate } from "@/lib/format";

export type SourceTraffic = {
  type?: string;
  upload?: number | null;
  download?: number | null;
  total?: number | null;
  remaining?: number | null;
  traffic_status?: string;
  stats_updated_at?: string | null;
};

export function SourceTrafficDisplay({ source }: { source: SourceTraffic }) {
  if (source.type === "manual") {
    return <span className="text-xs text-muted-foreground">独立节点不提供流量统计</span>;
  }
  const known = source.remaining !== null && source.remaining !== undefined;
  const pct =
    known && source.total != null && source.total > 0
      ? Math.max(0, Math.min(100, (source.remaining! / source.total) * 100))
      : null;

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-1.5">
        <p className="text-sm font-medium tabular-nums">
          {known ? formatBytes(source.remaining) : "上游未提供完整流量"}
        </p>
        {source.traffic_status === "stale" && (
          <Badge variant="warning" title={formatDate(source.stats_updated_at)}>
            上次上报
          </Badge>
        )}
        {source.traffic_status === "partial" && <Badge variant="outline">部分统计</Badge>}
      </div>
      {source.total != null && (
        <p className="text-xs tabular-nums text-muted-foreground">总量 {formatBytes(source.total)}</p>
      )}
      {(source.upload != null || source.download != null) && (
        <p className="text-xs tabular-nums text-muted-foreground">
          ↑ {formatBytes(source.upload)} / ↓ {formatBytes(source.download)}
        </p>
      )}
      {pct !== null && (
        <ProgressBar
          value={pct}
          max={100}
          ariaLabel="剩余流量比例"
          variant={pct < 15 ? "warning" : "primary"}
          className="h-1.5 max-w-40"
        />
      )}
    </div>
  );
}
