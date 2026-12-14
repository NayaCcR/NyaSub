import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { isProbeActive, type ProbeCapabilities, type ProbeJob, type ProbeOptions } from "./probe-model";

const endpoint = "/api/v1/admin/node-probes";
const message = (error: unknown) => error instanceof Error ? error.message : "检测请求失败，请重试";

export function useNodeProbes(userID: string | null) {
  const [job, setJob] = useState<ProbeJob | null>(null);
  const [jobID, setJobID] = useState<string | null>(null);
  const [capabilities, setCapabilities] = useState<ProbeCapabilities | null>(null);
  const [capabilitiesError, setCapabilitiesError] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const key = userID ? `nyasub.node-probe.${userID}` : null;
  const loadCapabilities = useCallback(async () => {
    if (!userID) return;
    setCapabilitiesError("");
    try { setCapabilities(await api<ProbeCapabilities>(`${endpoint}/capabilities`)); }
    catch (reason) { setCapabilitiesError(message(reason)); }
  }, [userID]);
  useEffect(() => { void loadCapabilities(); }, [loadCapabilities]);
  useEffect(() => {
    setJob(null); setJobID(null); setError("");
    if (!key) return;
    try { const saved = sessionStorage.getItem(key); if (saved && /^[a-zA-Z0-9_-]{1,128}$/.test(saved)) setJobID(saved); }
    catch { /* A blocked browser store does not prevent an in-memory job. */ }
  }, [key]);
  const remember = useCallback((id: string | null) => {
    if (!key) return;
    try { if (id) sessionStorage.setItem(key, id); else sessionStorage.removeItem(key); } catch { /* Keep using the active page. */ }
  }, [key]);
  useEffect(() => {
    if (!jobID || !userID) return;
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    const controller = new AbortController();
    async function poll() {
      try {
        const next = await api<ProbeJob>(`${endpoint}/${encodeURIComponent(jobID!)}`, { signal: controller.signal });
        if (disposed) return;
        setJob(next); setError("");
        if (isProbeActive(next)) timer = setTimeout(poll, 1200);
      } catch (reason) {
        if (disposed) return;
        if (reason instanceof ApiError && reason.status === 404) {
          setJob(null); setJobID(null); remember(null);
          setError("上次检测任务已过期或服务器已重启。请选择节点重新检测。");
        } else {
          setError(`${message(reason)}；正在重试读取进度。`);
          timer = setTimeout(poll, 3000);
        }
      }
    }
    void poll();
    return () => { disposed = true; clearTimeout(timer); controller.abort(); };
  }, [jobID, userID, remember]);
  async function start(options: ProbeOptions) {
    if (busy || isProbeActive(job)) return false;
    setBusy(true); setError("");
    try {
      const next = await api<ProbeJob>(endpoint, { method: "POST", body: JSON.stringify(options) });
      setJob(next); setJobID(next.id); remember(next.id);
      return true;
    } catch (reason) { setError(message(reason)); return false; }
    finally { setBusy(false); }
  }
  async function cancel() {
    if (!job || busy || !isProbeActive(job) || job.status === "cancelling") return;
    setBusy(true); setError("");
    try {
      await api(`${endpoint}/${encodeURIComponent(job.id)}`, { method: "DELETE" });
      const next = await api<ProbeJob>(`${endpoint}/${encodeURIComponent(job.id)}`);
      setJob(next);
    } catch (reason) { setError(message(reason)); }
    finally { setBusy(false); }
  }
  return { job, capabilities, capabilitiesError, error, busy, restoring: !!jobID && !job, loadCapabilities, start, cancel };
}
