"use client";
import { useCallback, useEffect, useState } from "react";
import { api } from "@/lib/api";

export function useApiData<T>(path: string) {
  const [data, setData] = useState<T | null>(null); const [error, setError] = useState(""); const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => { setLoading(true); setError(""); try { setData(await api<T>(path)); } catch (reason) { setError(reason instanceof Error ? reason.message : "Request failed"); } finally { setLoading(false); } }, [path]);
  useEffect(() => { void refresh(); }, [refresh]);
  return { data, error, loading, refresh, setData };
}
