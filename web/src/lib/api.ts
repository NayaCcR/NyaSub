export type User = { id: string; username: string; role: "super_admin" | "admin" | "member" | "guest"; status: string };

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

export function csrfToken(): string {
  if (typeof document === "undefined") return "";
  const match = document.cookie.match(/(?:^|; )nyasub_csrf=([^;]+)/);
  return match ? decodeURIComponent(match[1]) : "";
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  if (init.method && !["GET", "HEAD"].includes(init.method.toUpperCase())) headers.set("X-CSRF-Token", csrfToken());
  const response = await fetch(path, { ...init, headers, credentials: "include", cache: "no-store" });
  if (response.status === 204) return undefined as T;
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) throw new ApiError(response.status, payload.detail || `Request failed (${response.status})`);
  return payload.data as T;
}

export const permissionsByRole: Record<User["role"], string[] | "all"> = {
  super_admin: "all", admin: "all", member: ["subscription_view", "sync_execute"], guest: [],
};

export function hasPermission(user: User | null, permission?: string): boolean {
  if (!permission || !user) return !!user;
  const permissions = permissionsByRole[user.role];
  return permissions === "all" || permissions.includes(permission);
}
