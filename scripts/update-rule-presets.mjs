// Refresh the checked-in public rule snapshot. This is a maintainer command,
// not a server endpoint or a background update task.
import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { deriveApplicationSources } from "./application-rule-snapshot.mjs";
import { buildCatalog, encodePayload } from "./build-rule-catalog.mjs";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repository = "blackmatrix7/ios_rule_script";
const projectURL = `https://github.com/${repository}`;
const args = process.argv.slice(2);
if (args.length !== 0 && (args.length !== 2 || args[0] !== "--ref" || !/^[0-9a-f]{40}$/.test(args[1]))) {
  throw new Error("Usage: node scripts/update-rule-presets.mjs [--ref <40-character commit SHA>]");
}
const headers = { "User-Agent": "NyaSub-rule-snapshot", Accept: "application/vnd.github+json" };
async function fetchText(url) {
  const response = await fetch(url, { headers, signal: AbortSignal.timeout(30000) });
  if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
  const text = await response.text();
  if (Buffer.byteLength(text) > 2 * 1024 * 1024) throw new Error(`${url}: file exceeds 2 MiB`);
  return text;
}

const revision = args[1] ?? JSON.parse(await fetchText(`https://api.github.com/repos/${repository}/commits/master`)).sha;
if (!/^[0-9a-f]{40}$/.test(revision)) throw new Error("GitHub did not return a valid commit SHA");
const upstream = `https://raw.githubusercontent.com/${repository}/${revision}`;
const downloadedAt = new Date().toISOString();
// Order matters: SteamCN is placed before the broader Steam category.
const definitions = [
  ["OpenAI", "🤖 AI 服务"],
  ["Anthropic", "🤖 AI 服务"],
  ["Gemini", "🤖 AI 服务"],
  ["Telegram", "💬 Telegram"],
  ["YouTube", "📹 YouTube"],
  ["Netflix", "🎬 Netflix"],
  ["SteamCN", "📥 Steam 国内下载"],
  ["Steam", "🎮 Steam"],
  ["GitHub", "🐙 GitHub"],
];
const supported = new Set(["DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "PROCESS-NAME"]);
const categories = [];
const originals = [];
for (const [name, policy] of definitions) {
  const path = `rule/Clash/${name}/${name}.list`;
  const url = `${upstream}/${path}`;
  const original = await fetchText(url);
  originals.push({ name, original });
  const rules = [];
  const omitted = [];
  for (const line of original.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const fields = trimmed.split(",").map((field) => field.trim());
    const [kind, value, option] = fields;
    if (!supported.has(kind)) {
      // Omission stays visible in snapshot metadata and in the template picker.
      // New unsupported types require review rather than an invisible downgrade.
      if (kind !== "IP-ASN") throw new Error(`${name}: unsupported upstream rule ${kind}`);
      omitted.push({ rule: trimmed, reason: "当前 SubConverter 模板转换不支持 IP-ASN" });
      continue;
    }
    if (!value || fields.length < 2 || fields.length > 3 || (fields.length === 3 && option !== "no-resolve")) {
      throw new Error(`${name}: unsupported rule shape: ${trimmed}`);
    }
    if (option && kind !== "IP-CIDR" && kind !== "IP-CIDR6") {
      throw new Error(`${name}: unexpected no-resolve option`);
    }
    rules.push([kind, value, policy, ...(option ? [option] : [])].join(","));
  }
  if (rules.length === 0) throw new Error(`${name}: no supported rules`);
  categories.push({
    name, policy, url,
    source_updated_at: original.match(/^# UPDATED:\s*(.+)$/m)?.[1]?.trim() ?? null,
    source_sha256: createHash("sha256").update(original).digest("hex"),
    rule_count: rules.length,
    omitted,
    rules,
  });
}
const license = await fetchText(`${upstream}/LICENSE`);
if (!license.includes("GNU GENERAL PUBLIC LICENSE") || !license.includes("Version 2, June 1991")) {
  throw new Error("Upstream license changed; review before updating the snapshot");
}
const snapshot = {
  project: "blackmatrix7/ios_rule_script",
  project_url: projectURL,
  revision,
  retrieved_at: downloadedAt,
  license: "GPL-2.0",
  license_url: `${projectURL}/blob/${revision}/LICENSE`,
  modifications: "NyaSub adds routing policies to basic rules; unsupported IP-ASN rules are recorded as omitted. This is a static snapshot, not an upstream update subscription.",
  categories,
};
const sourceDirectory = resolve(root, "third_party", "blackmatrix7");
const dataDirectory = resolve(root, "web", "src", "lib", "rules-data");
const readJSON = async (path) => JSON.parse(await readFile(resolve(root, path), "utf8"));
const [previousSnapshot, catalog, applicationPayload, minimalPayload] = await Promise.all([
  readJSON("web/src/lib/rules-data/app-routing-snapshot.json"),
  readJSON("rule-templates/catalog.source.json"),
  readJSON("rule-templates/payloads/applications-snapshot.json"),
  readJSON("rule-templates/payloads/minimal-starter.json"),
]);
const updated = deriveApplicationSources({ snapshot, previousSnapshot, catalog, applicationPayload, minimalPayload });
// Validate group references, policy/order semantics and converter limits before
// replacing any checked-in sources with newly downloaded data.
encodePayload(updated.payload);
await mkdir(resolve(sourceDirectory, "rules"), { recursive: true });
await mkdir(dataDirectory, { recursive: true });
for (const { name, original } of originals) {
  await writeFile(resolve(sourceDirectory, "rules", `${name}.list`), original, "utf8");
}
await writeFile(resolve(sourceDirectory, "LICENSE"), license, "utf8");
await writeFile(resolve(dataDirectory, "app-routing-snapshot.json"), `${JSON.stringify(snapshot, null, 2)}\n`, "utf8");
await writeFile(resolve(root, "rule-templates/payloads/applications-snapshot.json"), `${JSON.stringify(updated.payload, null, 2)}\n`, "utf8");
await writeFile(resolve(root, "rule-templates/catalog.source.json"), `${JSON.stringify(updated.catalog, null, 2)}\n`, "utf8");
await writeFile(resolve(sourceDirectory, "README.md"), `# Public routing rule snapshot\n\nOriginal author/project: [blackmatrix7/ios_rule_script](${projectURL}).\n\nRetrieved at: ${downloadedAt}. Pinned revision: [${revision}](${projectURL}/tree/${revision}).\n\nThe files in \`rules/\` are unmodified upstream source files, including their author and update notices. The upstream GPL version 2 license is retained in [LICENSE](LICENSE). These rule data retain their upstream license.\n\nNyaSub's adapted data in \`web/src/lib/rules-data/app-routing-snapshot.json\` adds a routing policy to each supported basic rule. Unsupported IP-ASN entries are recorded in its \`omitted\` metadata instead of silently discarded. The adaptation was generated on ${downloadedAt}; it is a static snapshot and does not update automatically. NyaSub adds its own private-network and mainland-IP fallback rules separately.\n\nRebuild this exact source revision with:\n\n\`\`\`sh\nnode scripts/update-rule-presets.mjs --ref ${revision}\n\`\`\`\n\nOmit \`--ref\` to retrieve the upstream master revision at update time. Review the diff, omissions, upstream timestamps, and license before rebuilding the frontend. Saved database templates are not changed by this command.\n`, "utf8");
const published = await buildCatalog();
console.log(JSON.stringify({ revision, retrieved_at: downloadedAt, categories: categories.map(({ name, rule_count, omitted, source_updated_at }) => ({ name, rule_count, omitted: omitted.length, source_updated_at })), total: categories.reduce((sum, entry) => sum + entry.rules.length, 0), omitted: categories.reduce((sum, entry) => sum + entry.omitted.length, 0), public_templates: published.templates, application_rules: updated.payload.rules.length }, null, 2));
