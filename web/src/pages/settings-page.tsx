import { FormEvent, useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, Database, RefreshCw, Server, Shield } from "lucide-react";
import {
  Button,
  Card,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  RollingNumberInput,
  StatCard,
  StatusBadge,
  Switch,
  TiltCard,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { nyaKeys } from "@/lib/queries";

type Settings = {
  database: { driver: string; configured: boolean };
  redis: {
    enabled: boolean;
    configured: boolean;
    host?: string;
    port?: number;
    db?: number;
    has_password?: boolean;
  };
  http: { public_base_url: string };
  security?: { secure_cookies: boolean };
  sync: { cron: string; timezone: string; concurrent: number };
  cache: { fresh_for: string; stale_for: string };
  probe?: { core_path: string; work_dir: string };
  restart_required: string[];
};

const failure = (reason: unknown) => (reason instanceof Error ? reason.message : "操作失败，请重试");

export function SettingsPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const settingsQuery = useQuery({
    queryKey: nyaKeys.settings(),
    queryFn: () => api<Settings>("/api/v1/admin/settings"),
  });

  const data = settingsQuery.data;
  const loading = settingsQuery.isLoading;
  const loadError = settingsQuery.error ? failure(settingsQuery.error) : "";

  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [saveError, setSaveError] = useState("");

  const [publicBaseURL, setPublicBaseURL] = useState("");
  const [freshFor, setFreshFor] = useState("");
  const [staleFor, setStaleFor] = useState("");
  const [redisEnabled, setRedisEnabled] = useState(false);
  const [redisHost, setRedisHost] = useState("127.0.0.1");
  const [redisPort, setRedisPort] = useState("6379");
  const [redisDB, setRedisDB] = useState("0");
  const [redisPassword, setRedisPassword] = useState("");
  const [secureCookies, setSecureCookies] = useState(false);
  const [cron, setCron] = useState("");
  const [timezone, setTimezone] = useState("");
  const [concurrent, setConcurrent] = useState<number | "">(2);

  useEffect(() => {
    if (!data) return;
    setPublicBaseURL(data.http.public_base_url || "");
    setFreshFor(data.cache.fresh_for || "");
    setStaleFor(data.cache.stale_for || "");
    setRedisEnabled(Boolean(data.redis.enabled));
    setRedisHost(data.redis.host || "127.0.0.1");
    setRedisPort(String(data.redis.port ?? 6379));
    setRedisDB(String(data.redis.db ?? 0));
    setRedisPassword("");
    setSecureCookies(Boolean(data.security?.secure_cookies));
    setCron(data.sync.cron || "");
    setTimezone(data.sync.timezone || "UTC");
    setConcurrent(data.sync.concurrent ?? 2);
  }, [data]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setMessage("");
    setSaveError("");

    const parsedConcurrent = Number(concurrent);
    if (concurrent === "" || !Number.isInteger(parsedConcurrent) || parsedConcurrent < 1 || parsedConcurrent > 32) {
      setSaveError("并发 worker 数必须为 1 到 32 之间的整数。");
      return;
    }

    const payload: Record<string, unknown> = {
      public_base_url: publicBaseURL.trim(),
      fresh_for: freshFor.trim(),
      stale_for: staleFor.trim(),
      redis_enabled: redisEnabled,
      secure_cookies: secureCookies,
      cron: cron.trim(),
      timezone: timezone.trim(),
      concurrent: parsedConcurrent,
    };
    if (redisEnabled) {
      payload.redis_host = redisHost.trim() || "127.0.0.1";
      payload.redis_port = Number(redisPort) || 6379;
      payload.redis_db = Number(redisDB) || 0;
      if (redisPassword) {
        payload.redis_password = redisPassword;
      }
    }

    setBusy(true);
    try {
      await api("/api/v1/admin/settings", {
        method: "PATCH",
        body: JSON.stringify(payload),
      });
      const msg =
        "设置已保存。公开地址、缓存 TTL、Redis 与 Cookie 安全项已即时生效；同步调度项将在重启服务后生效。";
      setMessage(msg);
      toast({ title: "系统设置已保存", description: "热更新项已即时生效。", variant: "success" });
      await queryClient.invalidateQueries({ queryKey: nyaKeys.settings() });
    } catch (reason) {
      setSaveError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-[1280px] space-y-6 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow="Runtime & Security"
        title="系统设置"
        description="管理公开访问地址、缓存策略、Redis、Cookie 安全以及后台同步调度参数。"
        actions={
          <Button
            variant="outline"
            onClick={() => void settingsQuery.refetch()}
            disabled={settingsQuery.isFetching || busy}
          >
            <RefreshCw className={`h-4 w-4 ${settingsQuery.isFetching ? "animate-spin" : ""}`} />
            刷新
          </Button>
        }
      />

      <EmptyState
        loading={loading && !data}
        loadingLabel="正在读取系统设置…"
        error={loadError}
        retryLabel="重试"
        onRetry={() => void settingsQuery.refetch()}
        empty={!loading && !loadError && !data}
        emptyTitle="无法读取系统设置"
      />

      {data && (
        <>
          <section className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <TiltCard maxTilt={5} className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none">
              <StatCard
                className="h-full"
                label="主数据库"
                value={<span className="uppercase">{data.database.driver}</span>}
                icon={<Database className="h-4 w-4" />}
                detail={<StatusBadge status={data.database.configured ? "healthy" : "disabled"} />}
              />
            </TiltCard>

            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "45ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label="Redis 扩展"
                value={data.redis.enabled ? "已启用" : "未启用"}
                icon={<Server className="h-4 w-4" />}
                detail={<StatusBadge status={data.redis.enabled && data.redis.configured ? "healthy" : "disabled"} />}
              />
            </TiltCard>

            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "90ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label="Cookie 安全策略"
                value={data.security?.secure_cookies ? "HTTPS Secure" : "本地 / HTTP 允许"}
                icon={<Shield className="h-4 w-4" />}
                detail={<StatusBadge status={data.security?.secure_cookies ? "healthy" : "warning"} />}
              />
            </TiltCard>

            <TiltCard
              maxTilt={5}
              style={{ animationDelay: "135ms" }}
              className="animate-nya-fade-up border-0 bg-transparent p-0 shadow-none"
            >
              <StatCard
                className="h-full"
                label="节点检测核心"
                value={
                  <span className="block truncate text-base" title={data.probe?.core_path || "自动探测"}>
                    {data.probe?.core_path || "自动探测 Mihomo"}
                  </span>
                }
                icon={<Activity className="h-4 w-4" />}
                detail={`工作目录：${data.probe?.work_dir || "data/probes"}`}
              />
            </TiltCard>
          </section>

          <form onSubmit={save} className="max-w-3xl space-y-6">
            <Card className="space-y-4 border-border/80 bg-card/85 p-6">
              <div className="border-b border-border/80 pb-3">
                <h2 className="font-semibold">热更新配置</h2>
                <p className="mt-0.5 text-xs text-muted-foreground">保存后立即生效，无需重启服务。</p>
              </div>

              <FormField
                label="公开访问地址"
                required
                hint="用于生成用户订阅链接和 SubConverter 回调地址，例如 https://sub.example.com"
              >
                <Input
                  required
                  type="url"
                  value={publicBaseURL}
                  onChange={(event) => setPublicBaseURL(event.target.value)}
                  placeholder="https://sub.example.com"
                />
              </FormField>

              <div className="grid gap-4 sm:grid-cols-2">
                <FormField label="缓存新鲜期" required hint="Go 时长格式，例如 10m、30m">
                  <Input
                    required
                    value={freshFor}
                    onChange={(event) => setFreshFor(event.target.value)}
                    placeholder="10m"
                  />
                </FormField>
                <FormField label="陈旧缓存兜底时长" required hint="上游转换服务故障时回退窗口，例如 72h">
                  <Input
                    required
                    value={staleFor}
                    onChange={(event) => setStaleFor(event.target.value)}
                    placeholder="72h"
                  />
                </FormField>
              </div>

              <div className="space-y-3 rounded-xl border border-border/80 bg-muted/20 p-4">
                <label className="flex items-center justify-between gap-3 text-sm font-medium">
                  <span>启用 Redis（可选辅助服务）</span>
                  <Switch
                    checked={redisEnabled}
                    onCheckedChange={setRedisEnabled}
                    aria-label="启用 Redis"
                  />
                </label>
                {redisEnabled && (
                  <div className="grid gap-3 pt-1 sm:grid-cols-4">
                    <div className="sm:col-span-2">
                      <FormField label="Redis 主机" required>
                        <Input
                          required
                          value={redisHost}
                          onChange={(event) => setRedisHost(event.target.value)}
                          placeholder="127.0.0.1"
                        />
                      </FormField>
                    </div>
                    <FormField label="端口" required>
                      <Input
                        required
                        type="number"
                        min={1}
                        max={65535}
                        value={redisPort}
                        onChange={(event) => setRedisPort(event.target.value)}
                        placeholder="6379"
                      />
                    </FormField>
                    <FormField label="DB 序号" required>
                      <Input
                        required
                        type="number"
                        min={0}
                        max={15}
                        value={redisDB}
                        onChange={(event) => setRedisDB(event.target.value)}
                        placeholder="0"
                      />
                    </FormField>
                    <div className="sm:col-span-4">
                      <FormField
                        label="Redis 密码（可选）"
                        hint={
                          data.redis.has_password
                            ? "已保存密码；留空保持原密码不变，填写新密码可覆盖。"
                            : "无密码可留空。"
                        }
                      >
                        <Input
                          type="password"
                          autoComplete="off"
                          showPasswordLabel="显示密码"
                          hidePasswordLabel="隐藏密码"
                          value={redisPassword}
                          onChange={(event) => setRedisPassword(event.target.value)}
                          placeholder={data.redis.has_password ? "已设置密码，留空保持不变" : "无密码留空"}
                        />
                      </FormField>
                    </div>
                  </div>
                )}
              </div>

              <div className="flex items-start justify-between gap-4 rounded-xl border border-border/80 bg-muted/20 p-4 text-sm">
                <div>
                  <div className="font-medium">启用 Secure Cookies</div>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    生产 HTTPS 环境建议开启；本地 HTTP 调试时请保持关闭，否则浏览器不会发送会话 Cookie。
                  </p>
                </div>
                <Switch
                  checked={secureCookies}
                  onCheckedChange={setSecureCookies}
                  aria-label="启用 Secure Cookies"
                />
              </div>
            </Card>

            <Card className="space-y-4 border-border/80 bg-card/85 p-6">
              <div className="border-b border-border/80 pb-3">
                <h2 className="font-semibold">后台调度配置（重启后生效）</h2>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  变更会写入配置文件，需重启 NyaSub 进程后由调度器和 worker 载入。
                </p>
              </div>

              <div className="grid gap-4 sm:grid-cols-3">
                <FormField label="定时同步 Cron" required hint="每日计划，例如 0 0 * * *">
                  <Input required value={cron} onChange={(event) => setCron(event.target.value)} />
                </FormField>
                <FormField label="时区" required hint="IANA 时区，例如 Asia/Shanghai 或 UTC">
                  <Input required value={timezone} onChange={(event) => setTimezone(event.target.value)} />
                </FormField>
                <FormField label="并发 Worker 数" required hint="范围 1 – 32">
                  <RollingNumberInput
                    ariaLabel="并发 Worker 数"
                    min={1}
                    max={32}
                    step={1}
                    value={concurrent}
                    onValueChange={setConcurrent}
                  />
                </FormField>
              </div>
            </Card>

            {saveError && (
              <p role="alert" className="rounded-xl border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
                {saveError}
              </p>
            )}
            {message && (
              <p
                role="status"
                className="rounded-xl border border-emerald-500/25 bg-emerald-500/10 p-3 text-sm text-emerald-700 dark:text-emerald-300"
              >
                {message}
              </p>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="text-xs text-muted-foreground">
                数据库驱动、连接地址、监听端口、加密密钥和检测核心路径属于部署级配置，请通过 YAML 或环境变量调整后重启服务。
              </p>
              <Button type="submit" disabled={busy}>
                {busy ? "保存中…" : "保存设置"}
              </Button>
            </div>
          </form>
        </>
      )}
    </div>
  );
}

export default SettingsPage;
