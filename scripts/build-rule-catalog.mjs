// Deterministic public rule assets. Inputs are reviewed, source-controlled JSON;
// this command does not read a database, subscriptions, or the network.
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

export const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const sourceRoot = resolve(root, "rule-templates");
const allowedPayloadKeys = new Set(["format", "rules", "groups"]);
const allowedGroupKeys = new Set(["name", "type", "proxies", "include_all_nodes", "regions", "nodes_position", "url", "interval", "tolerance"]);
const supportedRuleKinds = new Set(["DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR", "GEOIP", "SRC-PORT", "DST-PORT", "PROCESS-NAME"]);

// Mirrors the labels understood by internal/nodes/metadata/region.go. SubConverter
// applies these to the final node names; explicitly renamed nodes need region labels.
export const regionTerms = {
  HK: ["🇭🇰", "香港", "hong kong", "hongkong"],
  JP: ["🇯🇵", "日本", "东京", "東京", "大阪", "japan", "tokyo", "osaka"],
  US: ["🇺🇸", "美国", "洛杉矶", "西雅图", "硅谷", "united states", "los angeles", "seattle", "san jose"],
  SG: ["🇸🇬", "新加坡", "singapore"],
  TW: ["🇹🇼", "台湾", "台灣", "台北", "taiwan", "taipei"],
  KR: ["🇰🇷", "韩国", "韓國", "首尔", "首爾", "korea", "seoul"],
  GB: ["🇬🇧", "英国", "英國", "伦敦", "倫敦", "united kingdom", "london"],
  DE: ["🇩🇪", "德国", "德國", "法兰克福", "法蘭克福", "germany", "frankfurt"],
  FR: ["🇫🇷", "法国", "法國", "巴黎", "france", "paris"],
  CA: ["🇨🇦", "加拿大", "canada", "toronto", "vancouver"],
  AU: ["🇦🇺", "澳大利亚", "澳洲", "australia", "sydney"],
  NL: ["🇳🇱", "荷兰", "荷蘭", "netherlands", "amsterdam"],
  RU: ["🇷🇺", "俄罗斯", "俄羅斯", "russia", "moscow"],
  IN: ["🇮🇳", "印度", "india", "mumbai"],
  AR: ["🇦🇷", "阿根廷", "argentina", "buenos aires"],
  TR: ["🇹🇷", "土耳其", "turkey", "türkiye", "turkiye", "istanbul"],
};

function requireValue(condition, message) {
  if (!condition) throw new Error(message);
}

function safeText(value, label) {
  requireValue(typeof value === "string" && value.length > 0 && value === value.trim(), `${label}: expected nonempty trimmed text`);
  requireValue(!/[\x00-\x1f\x7f-\x9f\u2028\u2029`]/u.test(value) && !/\{[{%#]/u.test(value), `${label}: control characters or template expressions are not supported`);
  return value;
}

function httpURL(value, label) {
  safeText(value, label);
  const url = new URL(value);
  requireValue(["https:", "http:"].includes(url.protocol) && !url.username && !url.password, `${label}: expected HTTP(S) without credentials`);
  return value;
}

function onlyKeys(value, allowed, label) {
  requireValue(value && typeof value === "object" && !Array.isArray(value), `${label}: expected object`);
  for (const key of Object.keys(value)) requireValue(allowed.has(key), `${label}: unsupported field ${key}; public payloads may not contain node or client settings`);
}

export function regionPattern(regions) {
  const patterns = regions.map((code) => {
    requireValue(Object.hasOwn(regionTerms, code), `Unknown region ${code}`);
    const terms = regionTerms[code].map((term) => term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
    // Unicode letters/digits avoid matching IN in words or HK in a larger code.
    return [...terms, `(?:^|[^\\p{L}\\p{N}])${code}(?:[^\\p{L}\\p{N}]|$)`].join("|");
  });
  return `(?i)(?:${patterns.join("|")})`;
}

export function encodeRule(rule, policies) {
  safeText(rule, "rule");
  const fields = rule.split(",");
  requireValue(fields.every((field) => field && field === field.trim()), `Invalid rule fields: ${rule}`);
  const kind = fields[0];
  if (kind === "MATCH" || kind === "FINAL") {
    requireValue(fields.length === 2 && policies.has(fields[1]), `Invalid final rule: ${rule}`);
    return `ruleset=${fields[1]},[]FINAL`;
  }
  requireValue(supportedRuleKinds.has(kind), `Unsupported rule type ${kind}`);
  requireValue(fields.length === 3 || (fields.length === 4 && fields[3] === "no-resolve"), `Invalid rule: ${rule}`);
  requireValue(policies.has(fields[2]), `Unknown rule policy ${fields[2]}`);
  return `ruleset=${fields[2]},[]${kind},${fields[1]}${fields.length === 4 ? ",no-resolve" : ""}`;
}

// The official backend defaults to at most 64 external ruleset entries. Large
// templates retain their exact order by combining only adjacent equal policies.
// INIBinding takes the last comma as an interval delimiter, so a data URL MUST
// end with ,86400. URL-safe base64 avoids urlDecode treating '+' as a space.
export function packRuleLines(encoded) {
  if (encoded.length <= 64) return encoded;
  const result = [];
  let pendingPolicy;
  let pending = [];
  function flush() {
    if (!pending.length) return;
    if (pending.length === 1) result.push(`ruleset=${pendingPolicy},[]${pending[0]}`);
    else result.push(`ruleset=${pendingPolicy},data:text/plain;base64,${Buffer.from(`${pending.join("\n")}\n`, "utf8").toString("base64url")},86400`);
    pending = [];
  }
  for (const line of encoded) {
    const delimiter = line.indexOf(",[]");
    const policy = line.slice("ruleset=".length, delimiter);
    const rule = line.slice(delimiter + 3);
    if (rule === "FINAL") {
      flush();
      result.push(line);
      continue;
    }
    if (pendingPolicy !== policy) flush();
    pendingPolicy = policy;
    pending.push(rule);
  }
  flush();
  requireValue(result.length <= 64, `Template requires ${result.length} ordered ruleset segments, above the official backend's default 64; split or redesign the source without changing rule order`);
  return result;
}

export function encodePayload(payload) {
  onlyKeys(payload, allowedPayloadKeys, "payload");
  requireValue(payload.format === "clash" && Array.isArray(payload.rules) && payload.rules.length > 0 && Array.isArray(payload.groups), "Expected nonempty Clash routing payload");
  const policies = new Set(["DIRECT", "REJECT"]);
  for (const group of payload.groups) {
    onlyKeys(group, allowedGroupKeys, "group");
    safeText(group.name, "group name");
    requireValue(!/[,=]/u.test(group.name) && !group.name.startsWith("!!") && !policies.has(group.name), `Invalid or duplicate group ${group.name}`);
    policies.add(group.name);
  }
  const lines = ["[custom]", "enable_rule_generator=true", "overwrite_original_rules=true"];
  const edges = new Map();
  for (const group of payload.groups) {
    requireValue(["select", "url-test", "fallback", "load-balance"].includes(group.type), `Unsupported group type ${group.type}`);
    requireValue(Array.isArray(group.proxies), `Expected static references for ${group.name}`);
    requireValue(group.include_all_nodes === undefined || typeof group.include_all_nodes === "boolean", `Invalid all-node selector in ${group.name}`);
    requireValue(group.regions === undefined || (Array.isArray(group.regions) && group.regions.every((code) => typeof code === "string")), `Invalid regions in ${group.name}`);
    requireValue(!(group.include_all_nodes && group.regions?.length), `Conflicting selectors in ${group.name}`);
    const references = group.proxies.map((member) => {
      requireValue(policies.has(member) && member !== group.name, `Unknown static policy in ${group.name}; individual nodes must not be published`);
      return `[]${member}`;
    });
    edges.set(group.name, group.proxies.filter((member) => member !== "DIRECT" && member !== "REJECT"));
    const position = group.nodes_position ?? references.length;
    requireValue(Number.isInteger(position) && position >= 0 && position <= references.length, `Invalid insertion position in ${group.name}`);
    const dynamic = group.include_all_nodes ? ".*" : group.regions?.length ? regionPattern(group.regions) : null;
    if (dynamic) references.splice(position, 0, dynamic);
    // Official SubConverter inserts DIRECT into empty groups. Keep a permanent
    // REJECT candidate only if this payload otherwise has no static fallback.
    if (group.proxies.length === 0) references.push("[]REJECT");
    const parts = [group.name, group.type, ...references];
    if (group.type !== "select") {
      httpURL(group.url, "health-check URL");
      requireValue(Number.isInteger(group.interval) && group.interval > 0, `Invalid health interval for ${group.name}`);
      const tolerance = group.tolerance ?? 0;
      requireValue(Number.isInteger(tolerance) && tolerance >= 0, `Invalid tolerance for ${group.name}`);
      parts.push(group.url, `${group.interval}${tolerance ? `,,${tolerance}` : ""}`);
    }
    lines.push(`custom_proxy_group=${parts.join("`")}`);
  }
  const visiting = new Set();
  const visited = new Set();
  function visit(name) {
    requireValue(!visiting.has(name), `Group cycle at ${name}`);
    if (visited.has(name)) return;
    visiting.add(name);
    for (const member of edges.get(name) ?? []) visit(member);
    visiting.delete(name);
    visited.add(name);
  }
  for (const name of edges.keys()) visit(name);
  let finalCount = 0;
  const encodedRules = [];
  for (const [index, rule] of payload.rules.entries()) {
    const encoded = encodeRule(rule, policies);
    if (encoded.endsWith(",[]FINAL")) {
      finalCount += 1;
      requireValue(index === payload.rules.length - 1, "Final rule must be last");
    }
    encodedRules.push(encoded);
  }
  requireValue(finalCount === 1, "Expected exactly one final rule");
  lines.push(...packRuleLines(encodedRules));
  return `${lines.join("\n")}\n`;
}

export async function buildCatalog({ check = false, mirrors = [] } = {}) {
  const catalog = JSON.parse(await readFile(resolve(sourceRoot, "catalog.source.json"), "utf8"));
  requireValue(catalog.version === 1 && !Number.isNaN(Date.parse(catalog.updated_at)) && Array.isArray(catalog.templates), "Invalid source catalog");
  const assets = new Map();
  const ids = new Set();
  for (const item of catalog.templates) {
    requireValue(/^[a-z0-9][a-z0-9-]*$/.test(item.id) && !ids.has(item.id), `Invalid or duplicate template id ${item.id}`);
    ids.add(item.id);
    safeText(item.name, "template name");
    safeText(item.description, "template description");
    if (!item.payload_url) {
      httpURL(item.config_url, "external config URL");
      continue;
    }
    requireValue(item.payload_url === `payloads/${item.id}.json` && item.config_url === `configs/${item.id}.ini`, `Invalid local asset path ${item.id}`);
    const payload = JSON.parse(await readFile(resolve(sourceRoot, item.payload_url), "utf8"));
    const ini = encodePayload(payload);
    item.rule_count = payload.rules.length;
    item.group_count = payload.groups.length;
    assets.set(item.payload_url, `${JSON.stringify(payload, null, 2)}\n`);
    assets.set(item.config_url, ini);
  }
  assets.set("catalog.json", `${JSON.stringify(catalog, null, 2)}\n`);
  // Public mirrors include the original GPL rule sources and license, so the
  // downloaded application snapshot keeps attribution and its source notices.
  assets.set("licenses/blackmatrix7-GPL-2.0.txt", await readFile(resolve(root, "third_party/blackmatrix7/LICENSE"), "utf8"));
  assets.set("licenses/NyaSub-GPL-3.0.txt", await readFile(resolve(root, "LICENSE"), "utf8"));
  assets.set("sources/blackmatrix7/README.md", await readFile(resolve(root, "third_party/blackmatrix7/README.md"), "utf8"));
  assets.set("sources/blackmatrix7/LICENSE", await readFile(resolve(root, "third_party/blackmatrix7/LICENSE"), "utf8"));
  const snapshot = JSON.parse(await readFile(resolve(root, "web/src/lib/rules-data/app-routing-snapshot.json"), "utf8"));
  assets.set("sources/blackmatrix7/app-routing-snapshot.json", `${JSON.stringify(snapshot, null, 2)}\n`);
  for (const category of snapshot.categories) {
    requireValue(/^[A-Za-z0-9]+$/.test(category.name), "Invalid source category");
    assets.set(`sources/blackmatrix7/rules/${category.name}.list`, await readFile(resolve(root, "third_party/blackmatrix7/rules", `${category.name}.list`), "utf8"));
  }
  const outputRoots = [sourceRoot, resolve(root, "web/public/rules"), ...mirrors.map((directory) => resolve(directory))];
  const stale = [];
  for (const directory of outputRoots) {
    for (const [path, content] of assets) {
      const target = resolve(directory, path);
      if (check) {
        const existing = await readFile(target, "utf8").catch(() => null);
        if (existing !== content) stale.push(target);
      } else {
        await mkdir(dirname(target), { recursive: true });
        await writeFile(target, content, "utf8");
      }
    }
  }
  requireValue(stale.length === 0, `Generated catalog assets are stale or missing:\n${stale.join("\n")}\nRun node scripts/build-rule-catalog.mjs`);
  return { templates: catalog.templates.length, editable: catalog.templates.filter((item) => item.payload_url).length, assets: assets.size, outputRoots };
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const args = process.argv.slice(2);
  const options = { check: false, mirrors: [] };
  while (args.length) {
    const flag = args.shift();
    if (flag === "--check") options.check = true;
    else if (flag === "--mirror" && args[0]) options.mirrors.push(args.shift());
    else throw new Error("Usage: node scripts/build-rule-catalog.mjs [--check] [--mirror <public/rules directory>]");
  }
  console.log(JSON.stringify(await buildCatalog(options), null, 2));
}
