export const probeModes = ["ping", "tcping", "latency", "download"] as const;
export type ProbeMode = typeof probeModes[number];
export type ProbeCapability = { available: boolean; reason?: string };
export type ProbeCapabilities = Record<ProbeMode, ProbeCapability>;
export type ProbeTarget = { id: string; name: string };
export type ProbeOptions = { node_ids: string[]; modes: ProbeMode[]; latency_url?: string; download_url?: string; timeout_ms?: number; duration_seconds?: number; max_bytes?: number };
export type ProbeMeasurement = { mode: ProbeMode; status: "success" | "error" | "unsupported" | "cancelled"; latency_ms?: number; bytes?: number; duration_ms?: number; bytes_per_second?: number; error?: string; checked_at: string };
export type ProbeResult = { node_id: string; name: string; status: "queued" | "running" | "completed" | "cancelled"; measurements: ProbeMeasurement[] };
export type ProbeJob = { id: string; status: "queued" | "running" | "cancelling" | "completed" | "cancelled"; created_at: string; finished_at?: string; total: number; completed: number; options: Omit<ProbeOptions, "node_ids">; results: ProbeResult[] };
export type ProbeDraft = { modes: ProbeMode[]; latencyURL: string; downloadURL: string; timeoutMS: string; durationSeconds: string; maxMiB: string };
export const defaultProbeDraft: ProbeDraft = { modes: ["ping", "tcping"], latencyURL: "https://www.gstatic.com/generate_204", downloadURL: "", timeoutMS: "5000", durationSeconds: "10", maxMiB: "64" };
export const maxProbeNodes = 100;
export const modeLabels: Record<ProbeMode, string> = { ping: "Ping · ICMP", tcping: "TCPing · 端口连接", latency: "真实延迟 · 代理 HTTP", download: "下载测速 · 代理传输" };
export const modeShortLabels: Record<ProbeMode, string> = { ping: "Ping", tcping: "TCPing", latency: "真实延迟", download: "下载速度" };
export const jobLabels = { queued: "排队中", running: "检测中", cancelling: "正在取消", completed: "已完成", cancelled: "已取消" };
export const isProbeActive = (job: ProbeJob | null) => job?.status === "queued" || job?.status === "running" || job?.status === "cancelling";

export function toggleProbeTargets(current: Map<string, string>, targets: ProbeTarget[], selected: boolean): Map<string, string> {
  const next = new Map(current);
  if (!selected) { for (const target of targets) next.delete(target.id); return next; }
  for (const target of targets) next.set(target.id, target.name);
  if (next.size > maxProbeNodes) throw new Error(`一次最多选择 ${maxProbeNodes} 个节点，请先减少选择。`);
  return next;
}

function httpURL(value: string, label: string): string {
  let url: URL;
  try { url = new URL(value.trim()); } catch { throw new Error(`${label}必须是完整的 HTTP 或 HTTPS 地址。`); }
  if (!["https:", "http:"].includes(url.protocol) || !url.hostname || url.username || url.password) throw new Error(`${label}必须是无用户名、密码的 HTTP 或 HTTPS 地址。`);
  if (url.hash) throw new Error(`${label}不能包含 URL 片段（#）。`);
  return url.toString();
}

function integer(value: string, min: number, max: number, label: string) {
  const number = Number(value);
  if (!value.trim() || !Number.isInteger(number) || number < min || number > max) throw new Error(`${label}应为 ${min}–${max} 的整数。`);
  return number;
}

export function buildProbeOptions(targets: ProbeTarget[], draft: ProbeDraft, capabilities: ProbeCapabilities | null): ProbeOptions {
  const node_ids = Array.from(new Set(targets.map((target) => target.id)));
  if (!node_ids.length || node_ids.length > maxProbeNodes) throw new Error(`请选择 1–${maxProbeNodes} 个节点。`);
  const modes = probeModes.filter((mode) => draft.modes.includes(mode));
  if (!modes.length) throw new Error("请至少选择一项检测。");
  if (!capabilities) throw new Error("尚未取得检测能力，请重试加载。");
  for (const mode of modes) if (!capabilities[mode]?.available) throw new Error(`${modeShortLabels[mode]}不可用：${capabilities[mode]?.reason || "服务器未启用此检测"}`);
  const options: ProbeOptions = { node_ids, modes, timeout_ms: integer(draft.timeoutMS, 500, 30000, "超时时间（毫秒）") };
  if (modes.includes("latency")) options.latency_url = httpURL(draft.latencyURL, "延迟检测 URL");
  if (modes.includes("download")) {
    if (!draft.downloadURL.trim()) throw new Error("下载测速需要填写自己的测试文件 URL。");
    options.download_url = httpURL(draft.downloadURL, "下载 URL");
    options.duration_seconds = integer(draft.durationSeconds, 1, 30, "每节点最长下载时间（秒）");
    options.max_bytes = integer(draft.maxMiB, 1, 256, "每节点下载上限（MiB）") * 1024 * 1024;
  }
  return options;
}

export function formatProbeBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "—";
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GiB`;
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${Math.round(bytes)} B`;
}

export function formatProbeSpeed(bytesPerSecond?: number): string {
  if (bytesPerSecond === undefined || !Number.isFinite(bytesPerSecond) || bytesPerSecond < 0) return "—";
  return `${(bytesPerSecond / 1024 ** 2).toFixed(2)} MiB/s · ${(bytesPerSecond * 8 / 1_000_000).toFixed(2)} Mbps`;
}

export function measurementText(measurement: ProbeMeasurement): string {
  if (measurement.status === "cancelled") return "已取消";
  if (measurement.status === "unsupported") return `不支持${measurement.error ? `：${measurement.error}` : ""}`;
  if (measurement.status === "error") return `失败${measurement.error ? `：${measurement.error}` : ""}`;
  if (measurement.mode === "download") return formatProbeSpeed(measurement.bytes_per_second);
  return measurement.latency_ms !== undefined && Number.isFinite(measurement.latency_ms) ? `${measurement.latency_ms.toFixed(1)} ms` : "—";
}
