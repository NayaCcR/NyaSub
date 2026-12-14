import { ExternalLink, KeyRound, Link2, QrCode, RefreshCw } from "lucide-react";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import QRCode from "qrcode";
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
  CopyButton,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  EmptyState,
  PageHeader,
  SegmentedControl,
  StatusBadge,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { nyaKeys } from "@/lib/queries";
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

type ImportAction = {
  label: string;
  href: string;
};

function encodeBase64UTF8(input: string): string {
  const bytes = new TextEncoder().encode(input);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i] ?? 0);
  }
  return window.btoa(binary);
}

function buildImportActions(item: Subscription): ImportAction[] {
  const url = item.short_url || item.url;
  if (!url) return [];
  const encodedURL = encodeURIComponent(url);
  const encodedName = encodeURIComponent(item.profile_name);
  const fmt = (item.target_format || "").toLowerCase();

  const actions: ImportAction[] = [];
  if (fmt.includes("clash") || fmt.includes("mihomo") || fmt === "auto") {
    actions.push({
      label: "Clash / Mihomo",
      href: `clash://install-config?url=${encodedURL}&name=${encodedName}`,
    });
  }
  if (fmt.includes("sing")) {
    actions.push({
      label: "sing-box",
      href: `sing-box://import-remote-profile?url=${encodedURL}#${encodedName}`,
    });
  }
  if (fmt.includes("surge")) {
    actions.push({
      label: "Surge",
      href: `surge:///install-config?url=${encodedURL}`,
    });
  }
  actions.push({
    label: "Shadowrocket",
    href: `sub://${encodeBase64UTF8(url)}#${encodedName}`,
  });

  if (actions.length === 1) {
    actions.unshift({
      label: "Clash",
      href: `clash://install-config?url=${encodedURL}&name=${encodedName}`,
    });
  }
  return actions;
}

export function SubscriptionPage() {
  const { user } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const admin = user?.role === "admin" || user?.role === "super_admin";

  const { data, error, isPending, refetch } = useQuery({
    queryKey: nyaKeys.subscriptions(),
    queryFn: () => api<Subscription[]>("/api/v1/me/subscriptions"),
  });

  const items = data ?? [];
  const [qr, setQr] = useState<Subscription | null>(null);
  const [qrMode, setQrMode] = useState<"full" | "short">("full");
  const [confirmRotate, setConfirmRotate] = useState<Subscription | null>(null);

  const issueMutation = useMutation({
    mutationFn: ({ item, rotate }: { item: Subscription; rotate: boolean }) =>
      api(`/api/v1/me/subscription/profile/${item.profile_id}${rotate ? "/rotate" : ""}`, {
        method: "POST",
      }),
    onSuccess: (_res, { item, rotate }) => {
      setConfirmRotate(null);
      toast({
        title: rotate ? "订阅链接已重置" : "已生成订阅链接",
        description: rotate
          ? `「${item.profile_name}」的旧链接已立即失效。`
          : `「${item.profile_name}」的专属链接已就绪。`,
        variant: "success",
      });
      void queryClient.invalidateQueries({ queryKey: nyaKeys.subscriptions() });
      void queryClient.invalidateQueries({ queryKey: nyaKeys.dashboard() });
    },
    onError: (reason) => {
      toast({
        title: "操作失败",
        description: reason instanceof Error ? reason.message : "无法生成订阅链接，请重试",
        variant: "error",
      });
    },
  });

  function openQR(item: Subscription) {
    setQr(item);
    setQrMode(item.short_url ? "short" : "full");
  }

  const qrValue = qr ? (qrMode === "short" && qr.short_url ? qr.short_url : qr.url || "") : "";

  return (
    <div className="container space-y-7 py-7">
      <PageHeader
        eyebrow="Subscriptions"
        title="我的订阅"
        description="将已授权来源与独立节点聚合为专属链接，支持复制、二维码扫描或一键拉起客户端导入。"
      />

      <EmptyState
        loading={isPending}
        loadingLabel="正在读取订阅列表…"
        error={error instanceof Error ? error.message : ""}
        retryLabel="重试"
        onRetry={() => void refetch()}
        empty={!isPending && !error && items.length === 0}
        emptyTitle="当前账户没有可用分发订阅"
        emptyDescription={admin ? undefined : "请联系管理员完成来源与分发订阅授权"}
        action={
          admin ? (
            <Button asChild size="sm">
              <Link to="/admin/profiles">创建分发订阅</Link>
            </Button>
          ) : undefined
        }
      />

      <div className="space-y-4">
        {items.map((item, index) => {
          const imports = buildImportActions(item);
          const busyThis =
            issueMutation.isPending && issueMutation.variables?.item.profile_id === item.profile_id;
          return (
            <Card
              key={item.profile_id}
              style={{ animationDelay: `${Math.min(index * 45, 240)}ms` }}
              className="nya-card-lift animate-nya-fade-up overflow-hidden bg-card/85 backdrop-blur-md"
            >
              <div className="flex flex-col gap-4 p-5 sm:flex-row sm:items-start sm:justify-between">
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-lg font-semibold">{item.profile_name}</h2>
                    <StatusBadge status={item.enabled ? item.provider_status : "disabled"} />
                  </div>
                  <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                    <Badge variant="primary">{item.target_format}</Badge>
                    <span>规则：{item.rule_name}</span>
                    <span>·</span>
                    <span>转换：{item.provider_name}</span>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  {item.url ? (
                    <>
                      <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        aria-label="二维码"
                        title="二维码"
                        onClick={() => openQR(item)}
                      >
                        <QrCode className="h-4 w-4" />
                      </Button>
                      <Button
                        type="button"
                        variant="secondary"
                        disabled={busyThis}
                        onClick={() => setConfirmRotate(item)}
                      >
                        <RefreshCw className="h-4 w-4" />
                        重置链接
                      </Button>
                    </>
                  ) : (
                    <Button
                      type="button"
                      disabled={busyThis || !item.enabled}
                      onClick={() => issueMutation.mutate({ item, rotate: false })}
                    >
                      <KeyRound className="h-4 w-4" />
                      生成订阅链接
                    </Button>
                  )}
                </div>
              </div>

              {item.url && (
                <>
                  <div className="grid gap-px border-t border-border/80 bg-border/80 md:grid-cols-2">
                    <LinkRow
                      label="订阅链接"
                      value={item.url}
                      onCopied={() =>
                        toast({ title: "订阅链接已复制到剪贴板", variant: "success" })
                      }
                    />
                    <LinkRow
                      label="短链接"
                      value={item.short_url || "未启用或服务不可用"}
                      muted={!item.short_url}
                      onCopied={() => toast({ title: "短链接已复制到剪贴板", variant: "success" })}
                    />
                  </div>
                  {imports.length > 0 && (
                    <div className="flex flex-wrap items-center gap-2 border-t border-border/80 bg-muted/25 px-5 py-3">
                      <span className="text-xs text-muted-foreground">一键导入：</span>
                      {imports.map((action) => (
                        <Button key={action.label} asChild variant="outline" size="sm">
                          <a href={action.href}>
                            <ExternalLink className="h-3.5 w-3.5" />
                            {action.label}
                          </a>
                        </Button>
                      ))}
                    </div>
                  )}
                </>
              )}
            </Card>
          );
        })}
      </div>

      <Dialog open={!!qr} onOpenChange={(open) => !open && setQr(null)}>
        <DialogContent closeLabel="关闭">
          <DialogHeader>
            <DialogTitle>{qr?.profile_name || "订阅二维码"}</DialogTitle>
          </DialogHeader>
          {qr && (
            <div className="space-y-4 text-center">
              {qr.short_url && (
                <div className="flex justify-center">
                  <SegmentedControl
                    ariaLabel="二维码链接类型"
                    size="sm"
                    value={qrMode}
                    onValueChange={setQrMode}
                    options={[
                      { value: "short", label: "短链接" },
                      { value: "full", label: "完整链接" },
                    ]}
                  />
                </div>
              )}
              <QRImage value={qrValue} />
              <p className="break-all rounded-lg bg-muted/50 p-2.5 font-mono text-xs text-muted-foreground">
                {qrValue}
              </p>
            </div>
          )}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={!!confirmRotate}
        onOpenChange={(open) => !open && setConfirmRotate(null)}
        title={`重置「${confirmRotate?.profile_name || ""}」的订阅链接？`}
        description="重新生成 Token 后，旧的订阅链接与关联短链将立即失效，客户端需使用新链接重新导入。"
        confirmLabel="确认重置"
        cancelLabel="取消"
        closeLabel="关闭"
        variant="destructive"
        loading={issueMutation.isPending}
        onConfirm={() => {
          if (confirmRotate) {
            issueMutation.mutate({ item: confirmRotate, rotate: true });
          }
        }}
      />
    </div>
  );
}

function LinkRow({
  label,
  value,
  muted = false,
  onCopied,
}: {
  label: string;
  value: string;
  muted?: boolean;
  onCopied?: () => void;
}) {
  return (
    <div className="flex min-w-0 items-center gap-3 bg-card px-5 py-3.5">
      <Link2 className="h-4 w-4 shrink-0 text-primary/80" />
      <div className="min-w-0 flex-1">
        <p className="text-xs text-muted-foreground">{label}</p>
        <p
          className={
            muted ? "truncate text-xs text-muted-foreground" : "truncate font-mono text-xs text-foreground"
          }
          title={value}
        >
          {value}
        </p>
      </div>
      {!muted && <CopyButton value={value} label="复制链接" copiedLabel="已复制" onCopied={onCopied} />}
    </div>
  );
}

function QRImage({ value }: { value: string }) {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let active = true;
    void QRCode.toDataURL(value, {
      width: 448,
      margin: 1,
      errorCorrectionLevel: "M",
      color: { dark: "#111827", light: "#ffffff" },
    }).then((url) => {
      if (active) setSrc(url);
    });
    return () => {
      active = false;
    };
  }, [value]);
  return (
    <div className="mx-auto grid aspect-square w-64 place-items-center rounded-xl border border-border bg-white p-3 shadow-sm">
      {src ? (
        <img src={src} alt="订阅二维码" className="h-full w-full rounded-md" />
      ) : (
        <QrCode className="h-12 w-12 animate-pulse text-slate-400" />
      )}
    </div>
  );
}
