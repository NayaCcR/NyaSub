import { FormEvent, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { KeyRound, LoaderCircle } from "lucide-react";
import {
  AmbientNetwork,
  Button,
  Card,
  CursorAura,
  FormField,
  Input,
  ThemePopover,
} from "@nayaccr/ui";
import { useThemePopoverLabels } from "@/components/layout/nya-shell";
import { api, type User } from "@/lib/api";
import { useAuth } from "@/components/providers/auth-provider";

export function LoginPage() {
  const { refresh } = useAuth();
  const themeLabels = useThemePopoverLabels();
  const navigate = useNavigate();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api<{ user: User }>("/api/v1/auth/login", {
        method: "POST",
        body: JSON.stringify({ username, password }),
      });
      await refresh();
      await navigate({ to: "/" });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "登录失败，请检查用户名或密码");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="relative flex min-h-screen items-center justify-center px-4 py-10">
      <CursorAura />
      <div className="fixed right-4 top-4 z-20 flex items-center gap-1.5 rounded-xl border border-border/80 bg-card/80 p-1 shadow-sm backdrop-blur-md">
        <ThemePopover labels={themeLabels} />
      </div>

      <Card className="nya-page-enter relative z-10 grid w-full max-w-4xl overflow-hidden bg-card/90 shadow-2xl backdrop-blur-xl lg:grid-cols-[1.12fr_0.88fr]">
        <section className="relative hidden flex-col justify-between overflow-hidden border-r border-border/80 bg-muted/35 p-10 lg:flex">
          <AmbientNetwork className="absolute inset-0 opacity-85" nodeCount={30} connectDistance={145} />

          <div className="relative z-10 flex items-center gap-3">
            <span className="grid h-10 w-10 place-items-center rounded-xl bg-primary text-base font-bold text-primary-foreground shadow-sm shadow-primary/30">
              N
            </span>
            <div>
              <p className="text-lg font-semibold leading-tight text-foreground">NyaSub</p>
              <p className="text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
                Private Subscription Hub
              </p>
            </div>
          </div>

          <div className="relative z-10 space-y-4">
            <p className="inline-flex items-center gap-2 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-medium text-primary">
              <span className="h-1.5 w-1.5 rounded-full bg-primary" />
              来源整合 · 规则编排 · 私有分发
            </p>
            <h1 className="text-3xl font-semibold leading-snug tracking-tight text-foreground">
              多条订阅与独立节点，
              <br />
              编排为一条专属链接。
            </h1>
            <p className="max-w-md text-sm leading-6 text-muted-foreground">
              NyaSub 仅负责上游订阅同步、分流规则与转换服务编排，不转发用户网络流量。
            </p>
          </div>

          <p className="relative z-10 text-xs text-muted-foreground">
            Powered by NyaStack · Lightweight private subscription hub
          </p>
        </section>

        <section className="flex items-center justify-center p-7 sm:p-10">
          <form onSubmit={submit} className="w-full max-w-sm space-y-6">
            <div>
              <div className="mb-5 grid h-11 w-11 place-items-center rounded-xl bg-primary/12 text-primary lg:hidden">
                <KeyRound className="h-5 w-5" />
              </div>
              <h2 className="text-2xl font-semibold tracking-tight text-foreground">登录 NyaSub</h2>
              <p className="mt-1.5 text-sm text-muted-foreground">使用管理员分配的私有账户进入工作区。</p>
            </div>

            <div className="space-y-4">
              <FormField label="用户名" required>
                <Input
                  name="username"
                  autoComplete="username"
                  required
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                />
              </FormField>
              <FormField label="密码" required>
                <Input
                  type="password"
                  name="password"
                  autoComplete="current-password"
                  showPasswordLabel="显示密码"
                  hidePasswordLabel="隐藏密码"
                  required
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                />
              </FormField>
            </div>

            {error && (
              <p role="alert" className="rounded-lg bg-destructive/10 px-3.5 py-2.5 text-sm text-destructive">
                {error}
              </p>
            )}

            <Button type="submit" size="lg" className="w-full" disabled={busy}>
              {busy && <LoaderCircle className="h-4 w-4 animate-spin" />}
              登录
            </Button>
          </form>
        </section>
      </Card>
    </main>
  );
}
