import { QueryClient, queryOptions } from "@tanstack/react-query";
import { ApiError, api, type User } from "./api";

export function createAppQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 15_000,
        retry: (failureCount, error) => {
          if (error instanceof ApiError && error.status >= 400 && error.status < 500) {
            return false;
          }
          return failureCount < 1;
        },
        refetchOnWindowFocus: false,
      },
    },
  });
}

export const nyaKeys = {
  setupStatus: () => ["setup", "status"] as const,
  session: () => ["auth", "session"] as const,
  dashboard: () => ["dashboard"] as const,
  subscriptions: () => ["me", "subscriptions"] as const,
  nodes: (endpoint: string, params: Record<string, string | number | undefined>) =>
    ["nodes", endpoint, params] as const,
  nodeDetail: (id: string) => ["admin", "node-detail", id] as const,
  nodeGroups: () => ["admin", "node-groups"] as const,
  probeCapabilities: () => ["admin", "node-probes", "capabilities"] as const,
  probeJob: (id: string) => ["admin", "node-probes", "job", id] as const,
  sources: () => ["admin", "sources"] as const,
  rules: () => ["admin", "rules"] as const,
  profiles: () => ["admin", "profiles"] as const,
  providers: () => ["admin", "providers"] as const,
  shortlinks: () => ["admin", "shortlink-providers"] as const,
  users: () => ["admin", "users"] as const,
  syncLogs: () => ["admin", "sync-logs"] as const,
  auditLogs: () => ["admin", "audit-logs"] as const,
  settings: () => ["admin", "settings"] as const,
};

export interface SetupStatusResult {
  initialized: boolean;
  drivers?: string[];
  redis_optional?: boolean;
}

export const setupStatusQueryOptions = () =>
  queryOptions({
    queryKey: nyaKeys.setupStatus(),
    staleTime: 30_000,
    queryFn: async (): Promise<SetupStatusResult> => {
      try {
        const res = await fetch("/api/v1/setup/status", {
          credentials: "include",
          cache: "no-store",
        });
        if (res.status === 410 || res.status === 404) {
          return { initialized: true };
        }
        if (!res.ok) {
          return { initialized: true };
        }
        const body = (await res.json().catch(() => ({}))) as { data?: SetupStatusResult };
        return body.data ?? { initialized: false };
      } catch {
        return { initialized: true };
      }
    },
  });

export const sessionQueryOptions = () =>
  queryOptions({
    queryKey: nyaKeys.session(),
    staleTime: 30_000,
    queryFn: async (): Promise<User | null> => {
      try {
        const data = await api<{ user: User }>("/api/v1/auth/session");
        return data.user;
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          return null;
        }
        return null;
      }
    },
  });
