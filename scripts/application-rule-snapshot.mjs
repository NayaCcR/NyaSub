// Pure adaptation shared by the maintainer updater and its regression tests.
// Routing groups stay in the reviewed canonical payload; the private-network
// prefix is shared with the canonical minimal starter, never read from a DB.
export function applicationMetadata(snapshot) {
  const rules = snapshot.categories.flatMap((category) => category.rules);
  const omitted = snapshot.categories.reduce((sum, category) => sum + category.omitted.length, 0);
  const years = snapshot.categories.map((category) => category.source_updated_at?.slice(0, 4)).filter(Boolean).sort();
  const yearRange = years.length ? `${years[0]}–${years[years.length - 1]} 年` : "各来源记录的日期";
  return {
    description: `采用 blackmatrix7 的 ${snapshot.categories.length} 类公开规则，共 ${rules.length} 条应用规则；AI、Telegram、YouTube、Netflix、Steam、GitHub 分组，Steam 国内下载优先直连。`,
    warnings: [
      ...(omitted ? [`${omitted} 条 IP-ASN 规则未纳入：当前转换器暂不支持，原文与排除记录已保留；此模板不是上游规则的无损完整导入。`] : []),
      `这是随版本附带的静态快照，不会自动追更；上游文件所标更新时间为 ${yearRange}。`,
      "地区候选按节点名称识别；对应地区没有节点时该地区组为 REJECT，请先检查节点池再选择地区组。",
    ],
    source: {
      name: snapshot.project,
      url: `${snapshot.project_url}/tree/${snapshot.revision}/rule/Clash`,
      revision: snapshot.revision,
      retrieved_at: snapshot.retrieved_at,
      license: snapshot.license,
    },
  };
}

export function deriveApplicationSources({ snapshot, previousSnapshot, catalog, applicationPayload, minimalPayload }) {
  if (!/^[a-f0-9]{40}$/.test(snapshot.revision) || !Number.isFinite(Date.parse(snapshot.retrieved_at)) || !snapshot.categories.length) throw new Error("Invalid application snapshot metadata");
  const templates = catalog.templates.filter((item) => item.id === "applications-snapshot");
  if (templates.length !== 1 || templates[0].payload_url !== "payloads/applications-snapshot.json") throw new Error("Expected one canonical applications-snapshot entry");
  if (applicationPayload.format !== "clash" || !Array.isArray(applicationPayload.groups)) throw new Error("Invalid application routing groups");
  const baseRules = minimalPayload.rules;
  if (minimalPayload.format !== "clash" || !Array.isArray(baseRules) || baseRules.length < 2 || baseRules.at(-2) !== "GEOIP,CN,DIRECT" || !baseRules.at(-1).startsWith("MATCH,")) throw new Error("Minimal starter no longer has the expected private-network/final rule structure; review the adapter");
  const rules = snapshot.categories.flatMap((category) => category.rules);
  if (!rules.length || rules.some((rule) => typeof rule !== "string")) throw new Error("Application snapshot has no valid rules");
  const isIP = (rule) => rule.startsWith("IP-CIDR,") || rule.startsWith("IP-CIDR6,");
  const payload = {
    format: "clash",
    rules: [...baseRules.slice(0, -2), ...rules.filter((rule) => !isIP(rule)), ...rules.filter(isIP), "GEOIP,CN,DIRECT", "MATCH,🐟 漏网之鱼"],
    groups: structuredClone(applicationPayload.groups),
  };
  const metadata = applicationMetadata(snapshot);
  const previousWarnings = new Set(applicationMetadata(previousSnapshot).warnings);
  const nextCatalog = structuredClone(catalog);
  const entry = nextCatalog.templates.find((item) => item.id === "applications-snapshot");
  // Keep reviewed INI compatibility notices and other catalog-only notes, while
  // replacing every version-dependent count, date, omission and source record.
  const extraWarnings = (entry.warnings ?? []).filter((warning) => !previousWarnings.has(warning));
  Object.assign(entry, metadata, { warnings: [...metadata.warnings, ...extraWarnings] });
  if (Object.hasOwn(entry, "rule_count")) entry.rule_count = payload.rules.length;
  if (Object.hasOwn(entry, "group_count")) entry.group_count = payload.groups.length;
  nextCatalog.updated_at = snapshot.retrieved_at;
  return { payload, catalog: nextCatalog };
}
