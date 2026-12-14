import { FormEvent, useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  AmbientNetwork,
  Button,
  Card,
  CardContent,
  CursorAura,
  FormField,
  Input,
  PageHeader,
  SegmentedControl,
  SelectMenu,
  Switch,
  ThemePopover,
  useToast,
} from "@nayaccr/ui";
import { useThemePopoverLabels } from "@/components/layout/nya-shell";

type DbDriver = "postgres" | "mysql" | "sqlite";

export function SetupPage() {
  const { toast } = useToast();
  const themeLabels = useThemePopoverLabels();
  const [driver, setDriver] = useState<DbDriver>("sqlite");
  const [dbPath, setDbPath] = useState("./data/nyasub.db");
  const [dbHost, setDbHost] = useState("127.0.0.1");
  const [dbPort, setDbPort] = useState("5432");
  const [dbName, setDbName] = useState("nyasub");
  const [dbUser, setDbUser] = useState("nyasub");
  const [dbPassword, setDbPassword] = useState("");
  const [dbSslMode, setDbSslMode] = useState("disable");

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [publicBaseUrl, setPublicBaseUrl] = useState("http://127.0.0.1:8080");

  const [redisEnabled, setRedisEnabled] = useState(false);
  const [redisHost, setRedisHost] = useState("127.0.0.1");
  const [redisPort, setRedisPort] = useState("6379");
  const [redisDb, setRedisDb] = useState("0");
  const [redisPassword, setRedisPassword] = useState("");

  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState(false);
  const [completed, setCompleted] = useState(false);
  const [error, setError] = useState("");

  function handleDriverChange(next: DbDriver) {
    setDriver(next);
    if (next === "postgres" && dbPort === "3306") {
      setDbPort("5432");
    } else if (next === "mysql" && dbPort === "5432") {
      setDbPort("3306");
    }
  }

  function buildDatabasePayload() {
    if (driver === "sqlite") {
      return {
        driver,
        db_path: dbPath.trim() || "./data/nyasub.db",
      };
    }
    return {
      driver,
      db_host: dbHost.trim() || "127.0.0.1",
      db_port: Number(dbPort) || (driver === "mysql" ? 3306 : 5432),
      db_name: dbName.trim(),
      db_user: dbUser.trim(),
      db_password: dbPassword,
      db_ssl_mode: driver === "postgres" ? dbSslMode : "",
    };
  }

  const canTestConnection =
    driver === "sqlite" ? Boolean(dbPath.trim()) : Boolean(dbHost.trim() && dbName.trim());

  async function testConnection() {
    setTesting(true);
    setError("");
    try {
      const response = await fetch("/api/v1/setup/test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(buildDatabasePayload()),
      });
      const payload = (await response.json().catch(() => ({}))) as { data?: { error?: string } };
      if (!response.ok) {
        throw new Error(payload.data?.error || `数据库连接测试失败（HTTP ${response.status}）`);
      }
      toast({
        title: "数据库连接正常",
        description: `已成功验证 ${driver.toUpperCase()} 连接配置。`,
        variant: "success",
      });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "数据库连接测试失败");
    } finally {
      setTesting(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const response = await fetch("/api/v1/setup/apply", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...buildDatabasePayload(),
          username: username.trim(),
          password,
          public_base_url: publicBaseUrl.trim(),
          redis_enabled: redisEnabled,
          redis_host: redisHost.trim() || "127.0.0.1",
          redis_port: Number(redisPort) || 6379,
          redis_db: Number(redisDb) || 0,
          redis_password: redisPassword,
        }),
      });
      const text = await response.text();
      let body: { data?: { error?: string } } = {};
      try {
        body = JSON.parse(text);
      } catch {
        throw new Error(
          response.status === 404
            ? "初始化服务未运行，或前端代理未连接到 NyaSub 后端。"
            : `初始化服务返回了无效响应（HTTP ${response.status}）`
        );
      }
      if (response.status === 410) {
        throw new Error("NyaSub 已经完成初始化，请前往登录页面；后续配置请使用管理面板的系统设置。");
      }
      if (!response.ok) {
        throw new Error(body.data?.error || `初始化失败（HTTP ${response.status}）`);
      }
      setCompleted(true);
      toast({
        title: "初始化配置已保存",
        description: "请重启 NyaSub 后端进程以进入正式运行模式。",
        variant: "success",
      });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "配置失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center overflow-hidden px-4 py-10">
      <CursorAura />
      <AmbientNetwork className="pointer-events-none absolute inset-0 opacity-65" nodeCount={24} />
      <div className="fixed right-4 top-4 z-20 flex items-center gap-1.5 rounded-xl border border-border/80 bg-card/80 p-1 shadow-sm backdrop-blur-md">
        <ThemePopover labels={themeLabels} />
      </div>

      <Card className="nya-page-enter relative z-10 w-full max-w-2xl bg-card/90 backdrop-blur-xl">
        <CardContent className="space-y-6 p-6 sm:p-8">
          <PageHeader
            eyebrow="First-Time Setup"
            title="初始化 NyaSub"
            description="选择主关系数据库并创建首个超级管理员账户。保存后将生成结构化分行 config.yaml。"
          />

          <form onSubmit={submit} className="space-y-5">
            <FormField label="关系数据库驱动" required>
              <SegmentedControl
                ariaLabel="关系数据库驱动"
                fullWidth
                value={driver}
                onValueChange={handleDriverChange}
                options={[
                  { value: "sqlite", label: "SQLite（轻量首选）" },
                  { value: "postgres", label: "PostgreSQL" },
                  { value: "mysql", label: "MySQL" },
                ]}
              />
            </FormField>

            {driver === "sqlite" ? (
              <FormField
                label="SQLite 文件路径"
                hint="默认使用 ./data/nyasub.db，父目录不存在时会自动创建"
                required
              >
                <div className="flex flex-col gap-2 sm:flex-row">
                  <Input
                    required
                    value={dbPath}
                    onChange={(event) => setDbPath(event.target.value)}
                    placeholder="./data/nyasub.db"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    disabled={testing || busy || !canTestConnection}
                    onClick={() => void testConnection()}
                  >
                    {testing ? "测试中…" : "测试连接"}
                  </Button>
                </div>
              </FormField>
            ) : (
              <div className="space-y-3 rounded-xl border border-border/80 bg-muted/25 p-4">
                <div className="grid gap-3 sm:grid-cols-3">
                  <div className="sm:col-span-2">
                    <FormField label="数据库主机 (Host)" required>
                      <Input
                        required
                        value={dbHost}
                        onChange={(event) => setDbHost(event.target.value)}
                        placeholder="127.0.0.1"
                      />
                    </FormField>
                  </div>
                  <FormField label="端口 (Port)" required>
                    <Input
                      required
                      type="number"
                      min={1}
                      max={65535}
                      value={dbPort}
                      onChange={(event) => setDbPort(event.target.value)}
                      placeholder={driver === "mysql" ? "3306" : "5432"}
                    />
                  </FormField>
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <FormField label="数据库名称 (Database)" required>
                    <Input
                      required
                      value={dbName}
                      onChange={(event) => setDbName(event.target.value)}
                      placeholder="nyasub"
                    />
                  </FormField>
                  <FormField label="数据库用户名 (User)" required>
                    <Input
                      required
                      value={dbUser}
                      onChange={(event) => setDbUser(event.target.value)}
                      placeholder="nyasub"
                    />
                  </FormField>
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  <FormField label="数据库密码 (Password)">
                    <Input
                      type="password"
                      autoComplete="off"
                      showPasswordLabel="显示密码"
                      hidePasswordLabel="隐藏密码"
                      value={dbPassword}
                      onChange={(event) => setDbPassword(event.target.value)}
                      placeholder="支持特殊字符，自动安全编码"
                    />
                  </FormField>
                  {driver === "postgres" ? (
                    <FormField label="SSL 模式">
                      <SelectMenu
                        ariaLabel="PostgreSQL SSL 模式"
                        value={dbSslMode}
                        onValueChange={setDbSslMode}
                        options={[
                          { value: "disable", label: "disable（本机 / 内网无 TLS）" },
                          { value: "require", label: "require（加密连接）" },
                          { value: "verify-full", label: "verify-full（严格证书校验）" },
                        ]}
                      />
                    </FormField>
                  ) : (
                    <div className="flex items-end">
                      <Button
                        type="button"
                        variant="outline"
                        className="w-full"
                        disabled={testing || busy || !canTestConnection}
                        onClick={() => void testConnection()}
                      >
                        {testing ? "测试中…" : "测试数据库连接"}
                      </Button>
                    </div>
                  )}
                </div>

                {driver === "postgres" && (
                  <div className="flex justify-end">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={testing || busy || !canTestConnection}
                      onClick={() => void testConnection()}
                    >
                      {testing ? "测试中…" : "测试数据库连接"}
                    </Button>
                  </div>
                )}
              </div>
            )}

            <div className="grid gap-4 sm:grid-cols-2">
              <FormField label="超级管理员用户名" required>
                <Input
                  required
                  autoComplete="username"
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                  placeholder="admin"
                />
              </FormField>
              <FormField label="管理员密码" hint="至少 8 个字符" required>
                <Input
                  required
                  minLength={8}
                  type="password"
                  autoComplete="new-password"
                  showPasswordLabel="显示密码"
                  hidePasswordLabel="隐藏密码"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                />
              </FormField>
            </div>

            <FormField
              label="公开访问地址"
              hint="用于生成客户端订阅链接及转换器回调地址"
              required
            >
              <Input
                required
                type="url"
                value={publicBaseUrl}
                onChange={(event) => setPublicBaseUrl(event.target.value)}
              />
            </FormField>

            <div className="space-y-3 rounded-xl border border-border/80 bg-muted/30 p-4">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <p className="text-sm font-medium">启用 Redis（可选）</p>
                  <p className="text-xs text-muted-foreground">仅用于辅助缓存与限流协调，非主数据库</p>
                </div>
                <Switch
                  aria-label="启用 Redis"
                  checked={redisEnabled}
                  onCheckedChange={setRedisEnabled}
                />
              </div>
              {redisEnabled && (
                <div className="grid gap-3 sm:grid-cols-4">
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
                      value={redisDb}
                      onChange={(event) => setRedisDb(event.target.value)}
                      placeholder="0"
                    />
                  </FormField>
                  <div className="sm:col-span-4">
                    <FormField label="Redis 密码（可选）">
                      <Input
                        type="password"
                        autoComplete="off"
                        showPasswordLabel="显示密码"
                        hidePasswordLabel="隐藏密码"
                        value={redisPassword}
                        onChange={(event) => setRedisPassword(event.target.value)}
                        placeholder="无密码可留空"
                      />
                    </FormField>
                  </div>
                </div>
              )}
            </div>

            {error && (
              <p role="alert" className="rounded-lg bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive">
                {error}
              </p>
            )}

            {completed && (
              <div
                role="status"
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3.5 py-2.5 text-sm text-emerald-700 dark:text-emerald-300"
              >
                <span>配置已保存并完成初始化，重启 NyaSub 服务后即可登录。</span>
                <Button asChild size="sm" variant="outline">
                  <Link to="/login">前往登录</Link>
                </Button>
              </div>
            )}

            <div className="flex justify-end">
              <Button type="submit" disabled={busy || completed}>
                {busy ? "正在初始化…" : "保存并初始化"}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </main>
  );
}
