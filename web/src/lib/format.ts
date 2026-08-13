export function formatBytes(value: number | string | null | undefined): string {
  if (value === null || value === undefined) return "未知";
  let bytes = Number(value); if (!Number.isFinite(bytes)) return "未知";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"]; let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) { bytes /= 1024; unit += 1; }
  return `${bytes >= 100 || unit === 0 ? bytes.toFixed(0) : bytes.toFixed(1)} ${units[unit]}`;
}
export function formatDate(value?: string | null): string { if (!value) return "未知"; const date = new Date(value); return Number.isNaN(date.getTime()) ? "未知" : new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(date); }
export function titleCase(value: string): string { return value.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase()); }
