export type RoutingValue = Record<string, unknown>;
export type RoutingGroup = Record<string, unknown> & { name: string; type?: string; proxies?: string[]; regions?: string[] };

export const BUILTIN_POLICIES = ["DIRECT", "REJECT", "REJECT-DROP", "PASS"];
export const RULE_TYPES = ["DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-REGEX", "GEOSITE", "GEOIP", "IP-CIDR", "IP-CIDR6", "IP-ASN", "SRC-IP-CIDR", "SRC-PORT", "DST-PORT", "PROCESS-NAME", "PROCESS-PATH", "PROCESS-NAME-REGEX", "PROCESS-PATH-REGEX", "NETWORK", "IN-TYPE", "IN-PORT", "MATCH"];
export const SUBCONVERTER_RULE_TYPES = ["DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "GEOIP", "IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR", "SRC-PORT", "DST-PORT", "PROCESS-NAME", "MATCH"];

type Field = { value: string; start: number; end: number };
export type ParsedRule = { raw: string; type: string; content: string; policy: string; noResolve: boolean; structured: boolean; valid: boolean; policyField?: Field };

// Logical rules contain nested comma-separated expressions. Retain source offsets
// so a policy rename never rewrites the condition or its whitespace.
function fields(raw: string): Field[] | null {
  let depth = 0;
  let start = 0;
  const result: Field[] = [];
  const push = (end: number) => {
    const value = raw.slice(start, end);
    const left = value.length - value.trimStart().length;
    result.push({ value: value.trim(), start: start + left, end: end - (value.length - value.trimEnd().length) });
  };
  for (let index = 0; index < raw.length; index++) {
    if (raw[index] === "(") depth++;
    else if (raw[index] === ")" && --depth < 0) return null;
    else if (raw[index] === "," && depth === 0) { push(index); start = index + 1; }
  }
  if (depth) return null;
  push(raw.length);
  return result.some((field) => !field.value) ? null : result;
}

export function parseRule(value: unknown): ParsedRule {
  const raw = typeof value === "string" ? value : JSON.stringify(value) ?? "";
  const parts = typeof value === "string" && !/[\r\n]/.test(value) ? fields(value) : null;
  const fallback: ParsedRule = { raw, type: "原文", content: raw, policy: "", noResolve: false, structured: false, valid: false };
  if (!parts || parts.length < 2) return fallback;
  const type = parts[0].value;
  const noResolve = parts[parts.length - 1].value === "no-resolve";
  const policyIndex = parts.length - (noResolve ? 2 : 1);
  if (policyIndex < (type === "MATCH" ? 1 : 2)) return fallback;
  const policy = parts[policyIndex];
  const exactShape = policyIndex === (type === "MATCH" ? 1 : 2) && !(type === "MATCH" && noResolve);
  return { raw, type, content: parts.slice(1, policyIndex).map((field) => field.value).join(","), policy: policy.value, noResolve, structured: RULE_TYPES.includes(type) && exactShape, valid: exactShape, policyField: policy };
}

export function replaceRulePolicy(value: unknown, oldName: string, newName: string): unknown {
  const rule = parseRule(value);
  if (typeof value !== "string" || rule.policy !== oldName || !rule.policyField) return value;
  return value.slice(0, rule.policyField.start) + newName + value.slice(rule.policyField.end);
}

export function getGroups(value: RoutingValue): RoutingGroup[] {
  return Array.isArray(value.groups) ? value.groups.filter((group): group is RoutingGroup => !!group && typeof group === "object" && typeof group.name === "string") : [];
}

function groupProxies(group: RoutingGroup): string[] { return Array.isArray(group.proxies) ? group.proxies.filter((candidate): candidate is string => typeof candidate === "string") : []; }

export function renameGroup(value: RoutingValue, oldName: string, newName: string): RoutingValue {
  return {
    ...value,
    rules: Array.isArray(value.rules) ? value.rules.map((rule) => replaceRulePolicy(rule, oldName, newName)) : value.rules,
    groups: Array.isArray(value.groups) ? value.groups.map((item) => {
      if (!item || typeof item !== "object" || Array.isArray(item)) return item;
      const group = item as Record<string, unknown>;
      return { ...group, ...(group.name === oldName ? { name: newName } : {}), ...(Array.isArray(group.proxies) ? { proxies: group.proxies.map((name) => name === oldName ? newName : name) } : {}) };
    }) : value.groups,
  };
}

export function countGroupReferences(value: RoutingValue, name: string): { rules: number; groups: number } {
  return { rules: Array.isArray(value.rules) ? value.rules.filter((rule) => parseRule(rule).policy === name).length : 0, groups: getGroups(value).filter((group) => group.name !== name && Array.isArray(group.proxies) && group.proxies.includes(name)).length };
}

export function isMatch(rule: unknown): boolean { return parseRule(rule).type === "MATCH"; }

export function keepMatchesLast(rules: unknown[]): unknown[] { return [...rules.filter((rule) => !isMatch(rule)), ...rules.filter(isMatch)]; }

export function insertRules(current: unknown[], incoming: string[], atStart: boolean): unknown[] {
  if ([...current, ...incoming].filter(isMatch).length > 1) throw new Error("模板已有 MATCH 兜底规则，请编辑现有 MATCH，或从粘贴内容中移除重复的 MATCH。");
  const regular = incoming.filter((rule) => !isMatch(rule));
  const matches = incoming.filter(isMatch);
  const position = atStart ? 0 : current.findIndex(isMatch);
  const index = position < 0 ? current.length : position;
  return [...current.slice(0, index), ...regular, ...current.slice(index), ...matches];
}

export function moveRule(rules: unknown[], from: number, requested: number): unknown[] {
  if (from < 0 || from >= rules.length) return rules;
  const next = [...rules];
  const [rule] = next.splice(from, 1);
  const boundary = next.findIndex(isMatch);
  const last = boundary < 0 ? next.length : boundary;
  const position = isMatch(rule) ? next.length : Math.min(Math.max(0, requested), last);
  next.splice(position, 0, rule);
  return next;
}

export function readBulkRules(text: string): string[] {
  return text.split(/\r?\n/).map((line) => line.trim()).filter((line) => line && !line.startsWith("#") && line !== "rules:").map((line) => {
    let result = line.replace(/^-\s+/, "");
    if (result.startsWith('"') && result.endsWith('"')) {
      try { const parsed: unknown = JSON.parse(result); if (typeof parsed === "string") result = parsed; } catch { /* Validate and report below. */ }
    } else if (result.startsWith("'") && result.endsWith("'")) result = result.slice(1, -1).replaceAll("''", "'");
    return result;
  });
}

export function routingWarnings(value: RoutingValue): string[] {
  const rules = Array.isArray(value.rules) ? value.rules : [];
  const match = rules.findIndex(isMatch);
  const warnings: string[] = [];
  if (match < 0) warnings.push("缺少 MATCH 兜底规则，建议在最后添加一条，明确未命中流量的去向。");
  if (match >= 0 && match < rules.length - 1) warnings.push(`第 ${match + 1} 条 MATCH 后还有规则，这些规则不会被匹配。可将 MATCH 移至末尾。`);
  const raw = rules.filter((rule) => !parseRule(rule).structured).length;
  if (raw) warnings.push(`${raw.toLocaleString()} 条高级规则保留原文，可通过「编辑」切换到原文模式调整。`);
  const unsupported = [...new Set(rules.map((rule) => parseRule(rule).type).filter((type) => !SUBCONVERTER_RULE_TYPES.includes(type)))];
  if (unsupported.length) warnings.push(`当前 SubConverter 不支持 ${unsupported.join("、")}。这些规则可保存在模板中；分发时需要支持相应规则类型的转换服务。`);
  return warnings;
}

export function validateRoutingDraft(value: RoutingValue): string[] {
  if (value.format !== "clash") return [];
  const errors: string[] = [];
  const groups = getGroups(value);
  if (value.groups != null && !Array.isArray(value.groups)) errors.push("策略组必须是数组，请在高级 JSON 中检查。");
  const names = new Set(BUILTIN_POLICIES);
  for (const group of groups) {
    if (!group.name.trim() || /[,`\r\n]/.test(group.name)) errors.push("策略组名称不能为空或包含逗号、换行、反引号。");
    if (names.has(group.name)) errors.push(`策略组「${group.name}」重名或使用了保留名称。`);
    names.add(group.name);
    if (!["select", "url-test", "fallback", "load-balance"].includes(String(group.type))) errors.push(`策略组「${group.name}」类型不受支持。`);
    if (group.proxies != null && (!Array.isArray(group.proxies) || group.proxies.some((candidate) => typeof candidate !== "string"))) errors.push(`策略组「${group.name}」的候选策略必须是名称数组。`);
    if (group.regions != null && !Array.isArray(group.regions)) errors.push(`策略组「${group.name}」的地区必须是代码数组。`);
    if (Array.isArray(group.regions) && group.regions.some((region) => typeof region !== "string" || !/^[A-Z]{2}$/.test(region))) errors.push(`策略组「${group.name}」地区必须为两位大写代码，如 HK、TW、JP。`);
    if (group.nodes_position != null && (!Number.isInteger(group.nodes_position) || Number(group.nodes_position) < 0 || Number(group.nodes_position) > (group.proxies?.length ?? 0))) errors.push(`策略组「${group.name}」的节点插入位置超出范围。`);
    if (group.url) {
      try { const url = new URL(String(group.url)); if (!["https:", "http:"].includes(url.protocol) || url.username || url.password) throw new Error(); }
      catch { errors.push(`策略组「${group.name}」的测速地址必须是无认证信息的 HTTP(S) URL。`); }
    }
    for (const field of ["interval", "tolerance"]) if (group[field] != null && (!Number.isInteger(group[field]) || Number(group[field]) < 0)) errors.push(`策略组「${group.name}」的${field === "interval" ? "测速间隔" : "容差"}必须为非负整数。`);
    if (["url-test", "fallback", "load-balance"].includes(String(group.type)) && (!group.url || !Number.isInteger(group.interval) || Number(group.interval) < 1)) errors.push(`策略组「${group.name}」需要填写测速 URL 和大于 0 的测速间隔。`);
  }
  if (Array.isArray(value.groups) && value.groups.length !== groups.length) errors.push("存在无法识别的策略组，请在高级 JSON 中检查。");
  const graph = new Map(groups.map((group) => [group.name, group]));
  for (const group of groups) for (const policy of groupProxies(group)) if (!names.has(policy)) errors.push(`策略组「${group.name}」引用了不存在的策略「${policy}」。`);
  const visited = new Set<string>();
  const visiting = new Set<string>();
  function visit(name: string): boolean {
    if (visiting.has(name)) return true;
    if (visited.has(name)) return false;
    visiting.add(name);
    const group = graph.get(name);
    for (const candidate of group ? groupProxies(group) : []) if (graph.has(candidate) && visit(candidate)) return true;
    visiting.delete(name); visited.add(name); return false;
  }
  if (groups.some((group) => visit(group.name))) errors.push("策略组存在循环引用，请移除互相指向的候选策略。");
  if (!Array.isArray(value.rules) || !value.rules.length) errors.push("至少需要一条分流规则。");
  else {
    let matches = 0;
    value.rules.forEach((source, index) => {
      const rule = parseRule(source);
      if (!rule.valid) errors.push(`第 ${index + 1} 条规则格式无效，请检查原文。`);
      else if (!names.has(rule.policy)) errors.push(`第 ${index + 1} 条规则引用了不存在的策略「${rule.policy}」。`);
      if (rule.type === "MATCH") matches++;
    });
    if (matches > 1) errors.push("只需一条 MATCH 兜底规则，请删除多余的 MATCH。");
  }
  return errors;
}
