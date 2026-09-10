"use client";

import { KeyRound, Link2, QrCode, RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import Link from "next/link";
import QRCode from "qrcode";
import { api } from "@/lib/api";
import { Button, CopyButton, DataState, IconButton, Modal, PageHeader, StatusBadge } from "@/components/ui/core";
import { useApiData } from "@/lib/use-api-data";
import { useAuth } from "@/components/providers/auth-provider";

type Subscription = {
  profile_id: string;
  profile_name: string;
  target_format: string;
  provider_name: string;
  provider_status: string;
  rule_name: string;
  url?: string;
  short_url?: string;
  enabled: boolean;
};

export default function SubscriptionPage() {
  const { user } = useAuth();
  const admin = user?.role === "admin" || user?.role === "super_admin";
  const { data, error, loading, refresh } = useApiData<Subscription[]>("/api/v1/me/subscriptions");
  const items = data ?? [];
  const [qr, setQr] = useState<Subscription | null>(null);
  const [busy, setBusy] = useState("");
  const [actionError, setActionError] = useState("");

  async function issue(item: Subscription, rotate = false) {
    if (rotate && !window.confirm(`重新生成 ${item.profile_name} 的 Token？旧链接会立即失效。`)) return;
    setBusy(item.profile_id);
    setActionError("");
    try {
      await api(`/api/v1/me/subscription/profile/${item.profile_id}${rotate ? "/rotate" : ""}`, { method: "POST" });
      await refresh();
    } catch (reason) {
      setActionError(reason instanceof Error ? reason.message : "无法生成订阅链接，请重试");
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="container space-y-7 py-7">
      <PageHeader title="我的订阅" description="将已授权来源与独立节点聚合为一条专属链接，复制到相应客户端即可使用。" />
      <DataState loading={loading} error={error} empty={false} onRetry={refresh} />
      {!loading && !error && !items.length && <div className="border-y border-border py-10 text-center"><p className="text-sm text-muted-foreground">当前账户没有可用分发订阅</p>{admin ? <Link href="/admin/profiles" className="mt-3 inline-flex h-9 items-center rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground">创建分发订阅</Link> : <p className="mt-2 text-xs text-muted-foreground">请联系管理员完成来源与分发订阅授权</p>}</div>}
      {actionError && <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">{actionError}</p>}
      <div className="space-y-3">
        {items.map((item) => (
          <article key={item.profile_id} className="rounded-lg border border-border bg-card">
            <div className="flex flex-col gap-4 p-4 sm:flex-row sm:items-start sm:justify-between">
              <div><div className="flex items-center gap-2"><h2 className="font-medium">{item.profile_name}</h2><StatusBadge status={item.enabled ? item.provider_status : "disabled"} /></div><p className="mt-1 text-xs text-muted-foreground">{item.target_format} · {item.rule_name} · {item.provider_name}</p></div>
              <div className="flex gap-2">
                {item.url ? <><IconButton label="二维码" onClick={() => setQr(item)}><QrCode className="h-4 w-4" /></IconButton><Button variant="secondary" disabled={busy === item.profile_id} onClick={() => issue(item, true)}><RefreshCw className="h-4 w-4" />重置链接</Button></> : <Button disabled={busy === item.profile_id} onClick={() => issue(item)}><KeyRound className="h-4 w-4" />生成订阅链接</Button>}
              </div>
            </div>
            {item.url && <div className="grid gap-px border-t border-border bg-border md:grid-cols-2"><LinkRow label="订阅链接" value={item.url} /><LinkRow label="短链接" value={item.short_url || "未启用或服务不可用"} muted={!item.short_url} /></div>}
          </article>
        ))}
      </div>
      <Modal open={!!qr} title={qr?.profile_name || "订阅二维码"} onClose={() => setQr(null)}>{qr && <div className="space-y-4 text-center"><QRImage value={qr.url || ""} /><p className="break-all text-xs text-muted-foreground">{qr.url}</p></div>}</Modal>
    </div>
  );
}

function LinkRow({ label, value, muted = false }: { label: string; value: string; muted?: boolean }) {
  return <div className="flex min-w-0 items-center gap-3 bg-card px-4 py-3"><Link2 className="h-4 w-4 shrink-0 text-muted-foreground" /><div className="min-w-0 flex-1"><p className="text-xs text-muted-foreground">{label}</p><p className={muted ? "truncate text-sm text-muted-foreground" : "truncate font-mono text-xs"}>{value}</p></div>{!muted && <CopyButton value={value} />}</div>;
}

function QRImage({ value }: { value: string }) {
  const [src, setSrc] = useState("");
  useEffect(() => { let active = true; void QRCode.toDataURL(value, { width: 448, margin: 1, errorCorrectionLevel: "M", color: { dark: "#111118", light: "#ffffff" } }).then((url) => { if (active) setSrc(url); }); return () => { active = false; }; }, [value]);
  return <div className="mx-auto grid aspect-square w-64 place-items-center rounded-md border border-border bg-white p-3">{src ? <img src={src} alt="订阅二维码" className="h-full w-full" /> : <QrCode className="h-12 w-12 animate-pulse text-slate-400" />}</div>;
}
