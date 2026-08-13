"use client";

import { LogOut, UserRound } from "lucide-react";
import { useState } from "react";
import { useAuth } from "@/components/providers/auth-provider";

/**
 * Slot component. Swap this for your own auth-aware menu — the layouts only
 * expect something roughly 36px square.
 */
export function UserMenu() {
  const { user, logout } = useAuth();
  const [open, setOpen] = useState(false);
  return (
    <div className="relative">
      <button type="button" aria-label="账户菜单" title={user?.username||"Account"} onClick={()=>setOpen((value)=>!value)} className="control-glow grid h-9 w-9 place-items-center rounded-lg border border-border/80 bg-muted/45 text-muted-foreground shadow-sm transition-colors hover:border-primary/40 hover:bg-primary/10 hover:text-primary"><UserRound className="h-4 w-4" /></button>
      {open&&<div className="absolute right-0 z-50 mt-2 w-52 rounded-xl border border-border/80 bg-popover/95 p-2 text-popover-foreground shadow-2xl backdrop-blur-xl"><div className="border-b border-border px-2 py-2"><p className="truncate text-sm font-medium">{user?.username}</p><p className="mt-0.5 text-xs text-muted-foreground">{user?.role.replaceAll("_"," ")}</p></div><button type="button" onClick={()=>void logout()} className="mt-1 flex h-9 w-full items-center gap-2 rounded-lg px-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"><LogOut className="h-4 w-4"/>退出登录</button></div>}
    </div>
  );
}
