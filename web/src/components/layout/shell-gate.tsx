"use client";

import { useEffect } from "react";
import { usePathname } from "next/navigation";
import { AppShell } from "@/components/layout/app-shell";
import { useAuth } from "@/components/providers/auth-provider";
import { hasPermission } from "@/lib/api";
import { siteConfig } from "@/lib/site-config";

export function ShellGate({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const { user, loading } = useAuth();
  const publicPage = pathname === "/login" || pathname === "/setup";
  useEffect(() => { if (!loading && !user && !publicPage) window.location.href = "/login"; }, [loading, user, publicPage]);
  if (publicPage) return <>{children}</>;
  if (loading || !user) return <div className="grid min-h-screen place-items-center text-sm text-muted-foreground">正在连接 NyaSub...</div>;
  const groups = siteConfig.navGroups.map((group) => ({ ...group, items: group.items.filter((item) => hasPermission(user, item.permission)) })).filter((group) => group.items.length);
  return <AppShell signedIn groups={groups}>{children}</AppShell>;
}
