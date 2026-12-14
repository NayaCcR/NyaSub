import { createContext, useCallback, useContext, useMemo } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type User } from "@/lib/api";
import { nyaKeys, sessionQueryOptions } from "@/lib/queries";

type AuthContextValue = {
  user: User | null;
  loading: boolean;
  refresh: () => Promise<User | null>;
  logout: () => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const queryClient = useQueryClient();
  const { data, isPending } = useQuery(sessionQueryOptions());
  const user = data ?? null;

  const refresh = useCallback(async () => {
    const next = await queryClient.fetchQuery({
      ...sessionQueryOptions(),
      staleTime: 0,
    });
    return next;
  }, [queryClient]);

  const logout = useCallback(async () => {
    try {
      await api("/api/v1/auth/logout", { method: "POST" });
    } finally {
      queryClient.setQueryData(nyaKeys.session(), null);
      queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== "auth" });
      window.location.href = "/login";
    }
  }, [queryClient]);

  const value = useMemo(
    () => ({ user, loading: isPending, refresh, logout }),
    [user, isPending, refresh, logout]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth must be used inside AuthProvider");
  return value;
}
