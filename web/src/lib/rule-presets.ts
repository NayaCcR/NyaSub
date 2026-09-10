import appSnapshot from "./rules-data/app-routing-snapshot.json";

export type PresetRoutingGroup = {
  name: string;
  type: "select" | "url-test" | "fallback" | "load-balance";
  proxies: string[];
  include_all_nodes?: boolean;
  regions?: string[];
  nodes_position?: number;
  url?: string;
  interval?: number;
  tolerance?: number;
};

export type PresetRoutingPayload = {
  format: "clash";
  rules: string[];
  groups: PresetRoutingGroup[];
};

export type RulePreset = {
  id: string;
  name: string;
  description: string;
  payload: PresetRoutingPayload;
  warnings?: string[];
  source?: {
    name: string;
    url: string;
    revision: string;
    retrieved_at: string;
    license: string;
  };
};

// These small starter rules are authored for NyaSub. The separately attributed
// application snapshot below retains its upstream license and source notices.
const privateNetworkRules = [
  "DOMAIN,localhost,DIRECT",
  "DOMAIN-SUFFIX,local,DIRECT",
  "DOMAIN-SUFFIX,lan,DIRECT",
  "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
  "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
  "IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
  "IP-CIDR,169.254.0.0/16,DIRECT,no-resolve",
  "IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
  "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
  "IP-CIDR6,::1/128,DIRECT,no-resolve",
  "IP-CIDR6,fc00::/7,DIRECT,no-resolve",
  "IP-CIDR6,fe80::/10,DIRECT,no-resolve",
];

const nodeSelection = (): PresetRoutingGroup => ({
  name: "🚀 节点选择", type: "select", proxies: ["♻️ 自动选择", "DIRECT"], include_all_nodes: true, nodes_position: 1,
});
const automaticSelection = (): PresetRoutingGroup => ({
  name: "♻️ 自动选择", type: "url-test", proxies: [], include_all_nodes: true,
  url: "https://www.gstatic.com/generate_204", interval: 600, tolerance: 50,
});
const regionSelection = (name: string, region: string): PresetRoutingGroup => ({
  name, type: "select", proxies: ["REJECT"], regions: [region], nodes_position: 0,
});
const policySelection = (name: string, proxies = ["🚀 节点选择", "DIRECT"]): PresetRoutingGroup => ({
  name, type: "select", proxies,
});

const snapshotRules = appSnapshot.categories.flatMap((category) => category.rules);
const isIPRule = (rule: string) => rule.startsWith("IP-CIDR,") || rule.startsWith("IP-CIDR6,");
const omittedCount = appSnapshot.categories.reduce((total, category) => total + category.omitted.length, 0);
const sourceYears = appSnapshot.categories.map((category) => category.source_updated_at?.slice(0, 4)).filter(Boolean).sort();
const sourceYearRange = sourceYears.length ? `${sourceYears[0]}–${sourceYears[sourceYears.length - 1]} 年` : "各来源记录的日期";

export const rulePresets: RulePreset[] = [
  {
    id: "applications-snapshot",
    name: "应用精细分流 · 公开规则快照",
    description: `采用 blackmatrix7 的 ${appSnapshot.categories.length} 类公开规则，共 ${snapshotRules.length} 条应用规则；AI、Telegram、YouTube、Netflix、Steam、GitHub 分组，Steam 国内下载优先直连。`,
    warnings: [
      ...(omittedCount ? [`${omittedCount} 条 IP-ASN 规则未纳入：当前转换器暂不支持，原文与排除记录已保留；此模板不是上游规则的无损完整导入。`] : []),
      `这是随版本附带的静态快照，不会自动追更；上游文件所标更新时间为 ${sourceYearRange}。`,
      "地区候选按节点名称识别；对应地区没有节点时该地区组为 REJECT，请先检查节点池再选择地区组。",
    ],
    source: {
      name: appSnapshot.project,
      url: `${appSnapshot.project_url}/tree/${appSnapshot.revision}/rule/Clash`,
      revision: appSnapshot.revision,
      retrieved_at: appSnapshot.retrieved_at,
      license: appSnapshot.license,
    },
    payload: {
      format: "clash",
      // Prefer all application domains/processes before application IP ranges;
      // keep source category order (especially SteamCN before Steam) intact.
      rules: [
        ...privateNetworkRules,
        ...snapshotRules.filter((rule) => !isIPRule(rule)),
        ...snapshotRules.filter(isIPRule),
        "GEOIP,CN,DIRECT",
        "MATCH,🐟 漏网之鱼",
      ],
      groups: [
        nodeSelection(), automaticSelection(),
        regionSelection("🇺🇸 美国节点", "US"),
        regionSelection("🇭🇰 香港节点", "HK"),
        regionSelection("🇹🇼 台湾节点", "TW"),
        regionSelection("🇯🇵 日本节点", "JP"),
        policySelection("🤖 AI 服务", ["🚀 节点选择", "🇺🇸 美国节点", "🇯🇵 日本节点", "DIRECT"]),
        policySelection("💬 Telegram"),
        policySelection("📹 YouTube", ["🚀 节点选择", "🇭🇰 香港节点", "🇹🇼 台湾节点", "🇯🇵 日本节点", "DIRECT"]),
        policySelection("🎬 Netflix", ["🚀 节点选择", "🇭🇰 香港节点", "🇹🇼 台湾节点", "🇯🇵 日本节点", "🇺🇸 美国节点", "DIRECT"]),
        policySelection("📥 Steam 国内下载", ["DIRECT", "🚀 节点选择"]),
        policySelection("🎮 Steam"),
        policySelection("🐙 GitHub"),
        policySelection("🐟 漏网之鱼"),
      ],
    },
  },
  {
    id: "balanced-starter",
    name: "均衡日用 · 内置起始模板",
    description: "保留常见国内域名直连、自动测速和手动选节点，其他连接按国内 IP 与最终策略分流，适合自己逐步补规则。",
    warnings: ["这是少量基础规则组成的起始模板，不包含完整应用库或广告拦截列表。"],
    payload: {
      format: "clash",
      rules: [
        ...privateNetworkRules,
        "DOMAIN-SUFFIX,qq.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,taobao.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,tmall.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,jd.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,baidu.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,bilibili.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,bilivideo.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,163.com,🇨🇳 国内服务",
        "DOMAIN-SUFFIX,cn,🇨🇳 国内服务",
        "GEOIP,CN,🇨🇳 国内服务",
        "MATCH,🐟 漏网之鱼",
      ],
      groups: [
        nodeSelection(), automaticSelection(),
        policySelection("🇨🇳 国内服务", ["DIRECT", "🚀 节点选择"]),
        policySelection("🐟 漏网之鱼"),
      ],
    },
  },
  {
    id: "minimal-starter",
    name: "极简分流 · 内置起始模板",
    description: "局域网与国内 IP 直连，其他连接走节点选择；只有一个策略组，方便从空白开始编辑。",
    payload: {
      format: "clash",
      rules: [...privateNetworkRules, "GEOIP,CN,DIRECT", "MATCH,🚀 节点选择"],
      groups: [{ name: "🚀 节点选择", type: "select", proxies: ["DIRECT"], include_all_nodes: true, nodes_position: 0 }],
    },
  },
];

export const recommendedRuleProjects = [
  {
    name: "DustinWin · 完整分组模板",
    description: "提供 Full、Lite、Light、Nano 等 SubConverter 模板；Full 包含流媒体、游戏与 AI 分类，适合需要现成完整分组的人。",
    url: "https://github.com/DustinWin/ruleset_geodata/tree/main/rule_templates",
    compatibility: "上游 .ini 可交给 SubConverter 的外部 config 使用；不能作为 Clash YAML 直接导入此编辑器，也不能同时叠加本地 Clash 模板。",
  },
  {
    name: "blackmatrix7 · 按应用挑规则",
    description: "按服务拆分的 Clash 规则资料，适合单独补充某个应用；上面的应用模板采用其中 9 类的公开快照。",
    url: "https://github.com/blackmatrix7/ios_rule_script/tree/master/rule/Clash",
    compatibility: "当前可编辑模板使用展开后的基础规则；原始 rule-provider YAML 需要先附加策略并展开，不会在保存后自动同步。",
  },
  {
    name: "MetaCubeX · mihomo 规则数据",
    description: "提供 mihomo 使用的 geosite、geoip 与规则集数据，适合在客户端维护 geodata 或规则集配置。",
    url: "https://github.com/MetaCubeX/meta-rules-dat",
    compatibility: "MRS/geodata 是客户端数据文件；当前模板编辑器不直接导入 MRS 或托管远程 rule-providers。",
  },
];
