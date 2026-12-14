import { validateRoutingDraft } from "../components/rules/routing-model";
import type { PresetRoutingGroup, PresetRoutingPayload } from "./rule-presets";

export const DEFAULT_RULE_CATALOG_URL = "/rules/catalog.json";
export const RULE_CATALOG_SETTING_KEY = "nyasub.rule-catalog.url.v1";
const CACHE_KEY = "nyasub.rule-catalog.cache.v1";
const MAX_CATALOG_BYTES = 1024 * 1024;
const MAX_PAYLOAD_BYTES = 4 * 1024 * 1024;

export type RuleCatalogSource = { name: string; url: string; revision?: string; retrieved_at?: string; license?: string };
export type RuleCatalogEntry = {
  id: string;
  name: string;
  description: string;
  config_url: string;
  payload_url?: string;
  rule_count?: number;
  group_count?: number;
  source?: RuleCatalogSource;
  warnings?: string[];
};
export type RuleCatalog = { version: 1; updated_at: string; templates: RuleCatalogEntry[] };
export type CatalogSnapshot = { url: string; fetched_at: string; catalog: RuleCatalog };
type StorageLike = Pick<Storage, "getItem" | "setItem">;

function object(value: unknown): value is Record<string, unknown> { return !!value && typeof value === "object" && !Array.isArray(value); }
function hasControlChar(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x1f || code === 0x7f) return true;
  }
  return false;
}
function string(value: unknown, label: string, max = 2048): string {
  if (typeof value !== "string" || !value.trim() || value.length > max || hasControlChar(value)) throw new Error(`${label}缺失或格式无效。`);
  return value.trim();
}
function date(value: unknown, label: string): string {
  const result = string(value, label, 64);
  if (!Number.isFinite(Date.parse(result))) throw new Error(`${label}必须是有效日期。`);
  return result;
}
function count(value: unknown, label: string): number | undefined {
  if (value === undefined) return undefined;
  if (!Number.isSafeInteger(value) || Number(value) < 0) throw new Error(`${label}必须为非负整数。`);
  return Number(value);
}

export function normalizeCatalogURL(value: string, base: string): string {
  try {
    const url = new URL(string(value, "目录或模板地址"), base);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) throw new Error();
    url.hash = "";
    return url.href;
  } catch { throw new Error("目录或模板地址必须是无账号密码的 HTTP(S) URL。"); }
}

export function parseRuleCatalog(value: unknown, base: string): RuleCatalog {
  if (!object(value) || value.version !== 1 || !Array.isArray(value.templates) || !value.templates.length || value.templates.length > 100) throw new Error("规则目录必须是 version: 1，且包含 1–100 个模板。");
  const seen = new Set<string>();
  const templates = value.templates.map((item): RuleCatalogEntry => {
    if (!object(item)) throw new Error("规则目录中存在无效模板。");
    const id = string(item.id, "模板 ID", 100);
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]*$/.test(id) || seen.has(id)) throw new Error("模板 ID 格式无效或重复。");
    seen.add(id);
    let source: RuleCatalogSource | undefined;
    if (item.source !== undefined) {
      if (!object(item.source)) throw new Error("模板来源格式无效。");
      source = { name: string(item.source.name, "来源名称", 200), url: normalizeCatalogURL(string(item.source.url, "来源地址"), base) };
      if (item.source.revision !== undefined) source.revision = string(item.source.revision, "来源版本", 200);
      if (item.source.retrieved_at !== undefined) source.retrieved_at = date(item.source.retrieved_at, "来源获取日期");
      if (item.source.license !== undefined) source.license = string(item.source.license, "来源许可", 500);
    }
    let warnings: string[] | undefined;
    if (item.warnings !== undefined) {
      if (!Array.isArray(item.warnings) || item.warnings.length > 30) throw new Error("模板说明格式无效。");
      warnings = item.warnings.map((warning) => string(warning, "模板说明", 2000));
    }
    return {
      id, name: string(item.name, "模板名称", 200),
      description: typeof item.description === "string" && !item.description.trim() ? "" : string(item.description, "模板描述", 4000),
      config_url: normalizeCatalogURL(string(item.config_url, "SubConverter 配置地址"), base),
      ...(item.payload_url !== undefined ? { payload_url: normalizeCatalogURL(string(item.payload_url, "可编辑模板地址"), base) } : {}),
      rule_count: count(item.rule_count, "规则数量"), group_count: count(item.group_count, "策略组数量"),
      ...(source ? { source } : {}), ...(warnings ? { warnings } : {}),
    };
  });
  return { version: 1, updated_at: date(value.updated_at, "目录更新日期"), templates };
}

// Retain routing fields only. A template URL is never a subscription source and
// cannot inject proxies, credentials, node filters or local client settings.
export function parseCatalogPayload(value: unknown): PresetRoutingPayload {
  if (!object(value) || value.format !== "clash" || !Array.isArray(value.rules) || !Array.isArray(value.groups) || value.rules.length > 50000 || value.groups.length > 500) throw new Error("可编辑模板必须是包含 rules 和 groups 的 Clash 规则 JSON。");
  const rules = value.rules.map((rule) => string(rule, "分流规则", 16384));
  const groups = value.groups.map((group): PresetRoutingGroup => {
    if (!object(group)) throw new Error("策略组格式无效。");
    const unsupported = Object.keys(group).filter((key) => !["name", "type", "proxies", "include_all_nodes", "regions", "nodes_position", "url", "interval", "tolerance"].includes(key));
    if (unsupported.length) throw new Error(`策略组包含尚未支持的字段：${unsupported.join("、")}。请先展开或转换这些设置。`);
    const type = string(group.type, "策略组类型", 40);
    if (!["select", "url-test", "fallback", "load-balance"].includes(type)) throw new Error(`不支持的策略组类型：${type}。`);
    const result: PresetRoutingGroup = { name: string(group.name, "策略组名称", 200), type: type as PresetRoutingGroup["type"], proxies: [] };
    for (const field of ["proxies", "regions"] as const) {
      if (group[field] !== undefined) {
        if (!Array.isArray(group[field]) || group[field].length > 1000) throw new Error(`策略组 ${field} 必须是名称数组。`);
        result[field] = group[field].map((item) => string(item, `策略组 ${field}`, 200));
      }
    }
    if (group.include_all_nodes !== undefined) {
      if (typeof group.include_all_nodes !== "boolean") throw new Error("include_all_nodes 必须是布尔值。");
      result.include_all_nodes = group.include_all_nodes;
    }
    for (const field of ["nodes_position", "interval", "tolerance"] as const) {
      if (group[field] !== undefined) result[field] = count(group[field], field);
    }
    if (group.url !== undefined) { const url = string(group.url, "测速地址"); result.url = normalizeCatalogURL(url, url); }
    return result;
  });
  const payload: PresetRoutingPayload = { format: "clash", rules, groups };
  const errors = validateRoutingDraft(payload);
  if (errors.length) throw new Error(errors[0]);
  return payload;
}

async function fetchJSON(url: string, limit: number): Promise<{ data: unknown; url: string }> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 15000);
  try {
    const response = await fetch(url, { signal: controller.signal, credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store", headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error(`在线拉取失败（HTTP ${response.status}）。`);
    const finalURL = normalizeCatalogURL(response.url || url, url);
    const declared = Number(response.headers.get("content-length"));
    if (Number.isFinite(declared) && declared > limit) { await response.body?.cancel(); throw new Error("在线文件超出大小限制。"); }
    if (!response.body) throw new Error("在线文件没有内容。");
    const reader = response.body.getReader();
    const chunks: Uint8Array[] = [];
    let size = 0;
    for (let step = await reader.read(); !step.done; step = await reader.read()) {
      const value = step.value;
      size += value.byteLength;
      if (size > limit) { await reader.cancel(); throw new Error("在线文件超出大小限制。"); }
      chunks.push(value);
    }
    const data = new Uint8Array(size);
    let offset = 0;
    for (const chunk of chunks) { data.set(chunk, offset); offset += chunk.byteLength; }
    return { data: JSON.parse(new TextDecoder().decode(data)), url: finalURL };
  } catch (reason) {
    if (controller.signal.aborted) throw new Error("在线拉取超时，请稍后重试。");
    if (reason instanceof SyntaxError) throw new Error("在线文件不是有效的 JSON。");
    if (reason instanceof TypeError) throw new Error("无法拉取在线文件，请检查地址、网络及目标站点的跨域（CORS）设置。");
    throw reason;
  } finally { clearTimeout(timer); }
}

export async function fetchRuleCatalog(url: string): Promise<CatalogSnapshot> {
  const normalized = normalizeCatalogURL(url, url);
  const result = await fetchJSON(normalized, MAX_CATALOG_BYTES);
  return { url: normalized, fetched_at: new Date().toISOString(), catalog: parseRuleCatalog(result.data, result.url) };
}

export async function fetchCatalogPayload(entry: RuleCatalogEntry): Promise<PresetRoutingPayload> {
  if (!entry.payload_url) throw new Error("此模板只有外部 SubConverter 配置，不支持可视化导入。");
  const result = await fetchJSON(normalizeCatalogURL(entry.payload_url, entry.payload_url), MAX_PAYLOAD_BYTES);
  const payload = parseCatalogPayload(result.data);
  if (entry.rule_count !== undefined && payload.rules.length !== entry.rule_count || entry.group_count !== undefined && payload.groups.length !== entry.group_count) throw new Error("模板内容与目录记录的规则或策略组数量不一致，请刷新目录后重试。");
  return payload;
}

function readCache(storage: StorageLike): CatalogSnapshot[] {
  try {
    const raw = storage.getItem(CACHE_KEY);
    if (!raw || raw.length > MAX_CATALOG_BYTES * 5) return [];
    const values: unknown = JSON.parse(raw);
    if (!Array.isArray(values)) return [];
    return values.slice(0, 5).flatMap((value) => {
      try {
        if (!object(value)) return [];
        const url = normalizeCatalogURL(String(value.url), String(value.url));
        return [{ url, fetched_at: date(value.fetched_at, "缓存日期"), catalog: parseRuleCatalog(value.catalog, url) }];
      } catch { return []; }
    });
  } catch { return []; }
}

export function readCachedCatalog(url: string, storage: StorageLike): CatalogSnapshot | null {
  return readCache(storage).find((item) => item.url === url) ?? null;
}

export function cacheRuleCatalog(snapshot: CatalogSnapshot, storage: StorageLike): boolean {
  try { storage.setItem(CACHE_KEY, JSON.stringify([snapshot, ...readCache(storage).filter((item) => item.url !== snapshot.url)].slice(0, 5))); return true; }
  catch { return false; }
}
