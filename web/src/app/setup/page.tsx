"use client";

import { FormEvent, useState } from "react";
import { Button, Field, PageHeader, inputClass } from "@/components/ui/core";

export default function SetupPage() {
  const [driver, setDriver] = useState("postgres");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    const form = new FormData(event.currentTarget);
    const payload = Object.fromEntries(form.entries());
    payload.redis_enabled = String(form.get("redis_enabled") === "on");
    try {
      const response = await fetch("/api/v1/setup/apply", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...payload, driver }) });
      const text = await response.text();
      let body: { data?: { error?: string } } = {};
      try { body = JSON.parse(text); } catch { throw new Error(response.status === 404 ? "初始化服务未运行，或前端代理未连接到 NyaSub 后端（默认地址 127.0.0.1:8080）。" : `初始化服务返回了无效响应（HTTP ${response.status}）`); }
      if (response.status === 410) throw new Error("NyaSub 已经完成初始化，请返回登录页面；后续配置请使用管理面板的系统设置。");
      if (!response.ok) throw new Error(body.data?.error || `初始化失败（HTTP ${response.status}）`);
      setMessage("配置已保存并完成初始化。请重启 NyaSub 服务后登录。");
    } catch (reason) { setError(reason instanceof Error ? reason.message : "配置失败"); }
    finally { setBusy(false); }
  }

  return <main className="mx-auto flex min-h-screen w-full max-w-3xl items-center px-5 py-10"><div className="w-full space-y-7 rounded-lg border border-border bg-card p-6 shadow-sm sm:p-8"><PageHeader title="初始化 NyaSub" description="选择主数据库并完成首次启动配置。Redis 为可选组件。"/><form onSubmit={submit} className="space-y-5"><Field label="关系数据库"><select className={inputClass} value={driver} onChange={e => setDriver(e.target.value)}><option value="postgres">PostgreSQL</option><option value="mysql">MySQL</option><option value="sqlite">SQLite</option></select></Field><Field label={driver === "sqlite" ? "SQLite 文件路径" : "数据库连接地址"} hint={driver === "sqlite" ? "默认使用 ./data/nyasub.db，目录不存在时会自动创建" : "由部署环境提供的 SQL DSN"}><input key={driver} required name="url" defaultValue={driver === "sqlite" ? "sqlite://./data/nyasub.db" : undefined} className={inputClass} placeholder={driver === "sqlite" ? "sqlite://./data/nyasub.db" : "postgres://user:password@host:5432/nyasub"}/></Field><div className="grid gap-5 sm:grid-cols-2"><Field label="管理员用户名"><input required name="username" className={inputClass}/></Field><Field label="管理员密码" hint="至少 8 个字符"><input required minLength={8} type="password" name="password" className={inputClass}/></Field></div><Field label="公开访问地址"><input name="public_base_url" className={inputClass} defaultValue="http://127.0.0.1:8080"/></Field><div className="rounded-md border border-border p-4"><label className="flex items-center gap-2 text-sm font-medium"><input type="checkbox" name="redis_enabled"/>启用 Redis</label><input name="redis_url" className={`${inputClass} mt-3`} placeholder="redis://127.0.0.1:6379/0"/></div>{error && <p className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</p>}{message && <p className="rounded-md bg-emerald-500/10 px-3 py-2 text-sm text-emerald-700">{message}</p>}<div className="flex justify-end"><Button disabled={busy}>{busy ? "正在初始化..." : "保存并初始化"}</Button></div></form></div></main>;
}
