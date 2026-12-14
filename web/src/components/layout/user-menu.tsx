import { FormEvent, useEffect, useRef, useState } from "react";
import { KeyRound, LogOut, UserRound } from "lucide-react";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  FormField,
  Input,
  WorkspaceModeCard,
  useToast,
} from "@nayaccr/ui";
import { useAuth } from "@/components/providers/auth-provider";
import { useI18n } from "@/components/providers/locale-provider";
import { api } from "@/lib/api";

export function UserMenu() {
  const { user, logout } = useAuth();
  const { locale } = useI18n();
  const { toast } = useToast();
  const [open, setOpen] = useState(false);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event: PointerEvent) => {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  function openPasswordModal() {
    setOpen(false);
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setError("");
    setPasswordOpen(true);
  }

  async function submitPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (newPassword.length < 8) {
      setError("新密码至少需要 8 位字符。");
      return;
    }
    if (newPassword !== confirmPassword) {
      setError("两次输入的新密码不一致。");
      return;
    }
    setBusy(true);
    try {
      await api("/api/v1/auth/password", {
        method: "POST",
        body: JSON.stringify({
          current_password: currentPassword,
          new_password: newPassword,
        }),
      });
      setPasswordOpen(false);
      toast({
        title: "密码已更新",
        description: "其他设备上的登录会话已自动注销。",
        variant: "success",
      });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "修改密码失败，请重试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        aria-label="账户菜单"
        aria-expanded={open}
        title={user?.username || "Account"}
        onClick={() => setOpen((value) => !value)}
        className="control-glow focus-ring grid h-9 w-9 place-items-center rounded-lg border border-border/80 bg-muted/45 text-muted-foreground shadow-sm hover:border-primary/40 hover:bg-primary/10 hover:text-primary"
      >
        <UserRound className="h-4 w-4" />
      </button>

      {open && (
        <div className="nya-glass-float animate-nya-pop-in absolute right-0 top-[calc(100%+0.5rem)] z-50 w-64 rounded-xl p-2 text-popover-foreground">
          <div className="border-b border-border/80 px-2.5 py-2">
            <p className="truncate text-sm font-medium">{user?.username}</p>
            <p className="mt-0.5 text-xs text-muted-foreground">{user?.role.replaceAll("_", " ")}</p>
          </div>
          <div className="my-2">
            <WorkspaceModeCard
              onAfterToggle={() => setOpen(false)}
              labels={
                locale === "en-US"
                  ? {
                      title: "Deck Workspace",
                      classicStatus: "Classic · Click for Deck",
                      deckStatus: "Deck active · Click for Classic",
                      classicBadge: "CLASSIC",
                      deckBadge: "DECK",
                    }
                  : {
                      title: "Deck 多窗模式",
                      classicStatus: "当前：传统单页 · 点击开启",
                      deckStatus: "当前：多窗桌面 · 点击切回",
                      classicBadge: "传统",
                      deckBadge: "DECK",
                    }
              }
            />
          </div>
          <button
            type="button"
            onClick={openPasswordModal}
            className="flex h-9 w-full items-center gap-2 rounded-lg px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/75 hover:text-foreground"
          >
            <KeyRound className="h-4 w-4" />
            {locale === "en-US" ? "Change password" : "修改密码"}
          </button>
          <button
            type="button"
            onClick={() => void logout()}
            className="flex h-9 w-full items-center gap-2 rounded-lg px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted/75 hover:text-foreground"
          >
            <LogOut className="h-4 w-4" />
            {locale === "en-US" ? "Sign out" : "退出登录"}
          </button>
        </div>
      )}

      <Dialog open={passwordOpen} onOpenChange={setPasswordOpen}>
        <DialogContent closeLabel="关闭">
          <DialogHeader>
            <DialogTitle>修改登录密码</DialogTitle>
            <DialogDescription>验证当前密码并设置新密码，提交后其他设备的会话将立即失效。</DialogDescription>
          </DialogHeader>
          <form onSubmit={submitPassword} className="space-y-4">
            <FormField label="当前密码" required>
              <Input
                type="password"
                required
                autoComplete="current-password"
                showPasswordLabel="显示当前密码"
                hidePasswordLabel="隐藏当前密码"
                value={currentPassword}
                onChange={(event) => setCurrentPassword(event.target.value)}
              />
            </FormField>
            <FormField label="新密码" hint="至少 8 位字符" required>
              <Input
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                showPasswordLabel="显示新密码"
                hidePasswordLabel="隐藏新密码"
                value={newPassword}
                onChange={(event) => setNewPassword(event.target.value)}
              />
            </FormField>
            <FormField label="确认新密码" required error={error || undefined}>
              <Input
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                showPasswordLabel="显示确认密码"
                hidePasswordLabel="隐藏确认密码"
                value={confirmPassword}
                onChange={(event) => setConfirmPassword(event.target.value)}
              />
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setPasswordOpen(false)}>
                取消
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? "更新中…" : "更新密码"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
