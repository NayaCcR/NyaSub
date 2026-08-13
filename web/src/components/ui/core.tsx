"use client";

import { AlertCircle, Check, Copy, LoaderCircle, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { cn } from "@/lib/utils";

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string;
  description: string;
  actions?: React.ReactNode;
}) {
  return (
    <header className="flex flex-col gap-3 border-b border-border/80 pb-5 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        <p className="mt-1 text-sm leading-6 text-muted-foreground">{description}</p>
      </div>
      {actions && <div className="flex shrink-0 gap-2">{actions}</div>}
    </header>
  );
}

export function Button({
  variant = "primary",
  className,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "danger" | "ghost";
}) {
  return (
    <button
      {...props}
      className={cn(
        "focus-ring inline-flex h-9 items-center justify-center gap-2 rounded-lg px-3 text-sm font-medium shadow-sm transition-[background-color,border-color,box-shadow,transform,opacity] disabled:cursor-not-allowed disabled:opacity-50",
        variant === "primary" &&
          "button-glow-primary bg-primary text-primary-foreground hover:-translate-y-px hover:opacity-90",
        variant === "secondary" &&
          "button-glow-secondary border border-border/80 bg-muted/45 hover:-translate-y-px hover:border-primary/40 hover:bg-muted/70",
        variant === "danger" &&
          "bg-destructive text-destructive-foreground hover:-translate-y-px hover:opacity-90",
        variant === "ghost" && "shadow-none hover:bg-muted/70",
        className
      )}
    />
  );
}

export function IconButton({
  label,
  className,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      {...props}
      aria-label={label}
      title={label}
      className={cn(
        "control-glow focus-ring grid h-9 w-9 place-items-center rounded-lg border border-border/80 bg-muted/30 text-muted-foreground shadow-sm transition-[background-color,border-color,box-shadow,transform,color] hover:-translate-y-px hover:border-primary/40 hover:bg-primary/10 hover:text-primary hover:shadow-sm",
        className
      )}
    />
  );
}

export function StatusBadge({ status }: { status: string }) {
  const value = status || "unknown";
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border border-current/10 px-2 py-1 text-xs font-medium",
        ["healthy", "active", "succeeded"].includes(value) &&
          "bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
        ["warning", "degraded", "pending", "running"].includes(value) &&
          "bg-amber-500/10 text-amber-700 dark:text-amber-300",
        ["error", "failed", "unavailable", "disabled"].includes(value) &&
          "bg-red-500/10 text-red-700 dark:text-red-300",
        ![
          "healthy",
          "active",
          "succeeded",
          "warning",
          "degraded",
          "pending",
          "running",
          "error",
          "failed",
          "unavailable",
          "disabled",
        ].includes(value) && "bg-muted text-muted-foreground"
      )}
    >
      <span className="h-1.5 w-1.5 rounded-full bg-current" />
      {value.replaceAll("_", " ")}
    </span>
  );
}

export function StatCard({
  label,
  value,
  detail,
  icon,
}: {
  label: string;
  value: string | number;
  detail?: string;
  icon: React.ReactNode;
}) {
  return (
    <div className="rounded-xl border border-border/80 bg-card/80 p-4 shadow-sm backdrop-blur-xl">
      <div className="flex items-center justify-between text-sm text-muted-foreground">
        <span>{label}</span>
        <span className="text-primary">{icon}</span>
      </div>
      <div className="mt-3 text-2xl font-semibold tracking-tight">{value}</div>
      {detail && <p className="mt-1 text-xs text-muted-foreground">{detail}</p>}
    </div>
  );
}

export function DataState({
  loading,
  error,
  empty,
  onRetry,
}: {
  loading: boolean;
  error: string;
  empty: boolean;
  onRetry: () => void;
}) {
  if (loading) {
    return (
      <div className="flex h-40 items-center justify-center gap-2 text-sm text-muted-foreground">
        <LoaderCircle className="h-4 w-4 animate-spin" />
        加载中...
      </div>
    );
  }
  if (error) {
    return (
      <div className="flex h-40 flex-col items-center justify-center gap-3 text-sm text-destructive">
        <AlertCircle className="h-5 w-5" />
        <span>{error}</span>
        <Button variant="secondary" onClick={onRetry}>
          重试
        </Button>
      </div>
    );
  }
  if (empty) return <div className="flex h-40 items-center justify-center text-sm text-muted-foreground">暂无数据</div>;
  return null;
}

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <label className="block space-y-1.5 text-sm font-medium">
      <span>{label}</span>
      {children}
      {hint && <span className="block text-xs font-normal leading-5 text-muted-foreground">{hint}</span>}
    </label>
  );
}

export const inputClass =
  "focus-ring h-10 w-full rounded-lg border border-input bg-background/70 px-3 text-sm shadow-sm transition-[border-color,box-shadow,background-color] focus:bg-background";

export const textareaClass =
  "focus-ring min-h-28 w-full resize-y rounded-lg border border-input bg-background/70 px-3 py-2 font-mono text-xs shadow-sm transition-[border-color,box-shadow,background-color] focus:bg-background";

export function Modal({
  open,
  title,
  children,
  onClose,
}: {
  open: boolean;
  title: string;
  children: React.ReactNode;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      className="m-auto w-[min(92vw,640px)] rounded-xl border border-border/80 bg-popover/95 p-0 text-popover-foreground shadow-2xl backdrop:bg-slate-950/45 backdrop:backdrop-blur-sm"
    >
      <div className="flex items-center justify-between border-b border-border/80 px-5 py-4">
        <h2 className="font-semibold tracking-tight">{title}</h2>
        <IconButton label="关闭" onClick={onClose}>
          <X className="h-4 w-4" />
        </IconButton>
      </div>
      <div className="max-h-[75vh] overflow-y-auto p-5">{children}</div>
    </dialog>
  );
}

export function CopyButton({ value }: { value: string }) {
  const [copied, setCopied] = useState(false);

  return (
    <IconButton
      label="复制"
      onClick={async () => {
        await navigator.clipboard.writeText(value);
        setCopied(true);
        setTimeout(() => setCopied(false), 1400);
      }}
    >
      {copied ? <Check className="h-4 w-4 text-emerald-600" /> : <Copy className="h-4 w-4" />}
    </IconButton>
  );
}
