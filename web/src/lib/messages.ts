/**
 * Minimal message catalog for the shell. Replace with your own i18n layer —
 * `useI18n().t(key, params)` is the only contract the layout components rely on.
 */

export type MessageTree = { [key: string]: string | MessageTree };

export const DEFAULT_LOCALE = "zh-CN";

export const dictionaries: Record<string, MessageTree> = {
  "zh-CN": {
    common: { close: "关闭", loading: "加载中...", retry: "重试" },
    nav: {
      dashboard: "总览", subscription: "我的订阅", nodes: "节点与分组", sources: "订阅来源", rules: "规则模板",
      profiles: "分发订阅", providers: "转换服务", integrations: "外部集成",
      users: "用户与权限", sync: "同步记录", audit: "操作日志", settings: "系统设置",
    },
    navDesc: {
      dashboard: "余量总览、资源状态与常用入口",
      subscription: "专属订阅链接、二维码与客户端一键导入",
      nodes: "按地区与协议筛选节点、分组与连通性检测",
      sources: "导入上游订阅、流量统计与自动同步",
      rules: "可视化分流规则、策略组与模板库",
      profiles: "组合来源与分组，生成分发订阅配置",
      providers: "管理转换后端服务与连通性测试",
      integrations: "配置 Shlink 短链接外部集成",
      users: "维护账户角色、来源与订阅授权",
      sync: "排查上游拉取记录、耗时与错误详情",
      audit: "查看脱敏后的关键操作审计记录",
      settings: "调整公开地址、缓存策略与调度参数",
    },
    layout: {
      groups: { personal: "我的空间", resources: "订阅分发", administration: "系统管理" },
      header: { console: "订阅分发面板", workspace: "私有工作区" },
      nav: { open: "打开导航" },
      style: {
        label: "界面布局",
        sidebar: "侧边栏",
        topbar: "顶部栏",
        switchToSidebar: "切换到侧边栏布局",
        switchToTopbar: "切换到顶部栏布局",
      },
      sidebar: { collapse: "收起侧边栏", expand: "展开侧边栏" },
      footer: { credit: "{app} by {author}", repoLabel: "打开仓库" },
    },
    theme: { light: "浅色", dark: "深色", system: "跟随系统" },
  },
  "en-US": {
    common: { close: "Close", loading: "Loading...", retry: "Retry" },
    nav: {
      dashboard: "Overview", subscription: "My subscriptions", nodes: "Node explorer", sources: "Sources", rules: "Rule templates",
      profiles: "Distribution profiles", providers: "Providers", integrations: "Integrations",
      users: "Users & access", sync: "Sync history", audit: "Audit log", settings: "Settings",
    },
    navDesc: {
      dashboard: "Quota summary, source health, and quick access",
      subscription: "Personal URLs, QR codes, and one-click client imports",
      nodes: "Browse normalized nodes by region, protocol, and group",
      sources: "Import upstream subscriptions and track traffic",
      rules: "Visual routing groups, rules, and preset catalog",
      profiles: "Combine sources, groups, and rule templates",
      providers: "Manage converter backends and connectivity checks",
      integrations: "Configure Shlink short-link providers",
      users: "Manage accounts, roles, and resource access",
      sync: "Inspect fetch history, latency, and error traces",
      audit: "Review redacted administrative actions",
      settings: "Public URL, cache TTL, Redis, and sync schedule",
    },
    layout: {
      groups: { personal: "My workspace", resources: "Distribution", administration: "Administration" },
      header: { console: "Subscription hub", workspace: "Private workspace" },
      nav: { open: "Open navigation" },
      style: {
        label: "Layout",
        sidebar: "Sidebar",
        topbar: "Top bar",
        switchToSidebar: "Switch to sidebar layout",
        switchToTopbar: "Switch to topbar layout",
      },
      sidebar: { collapse: "Collapse sidebar", expand: "Expand sidebar" },
      footer: { credit: "{app} by {author}", repoLabel: "Open repository" },
    },
    theme: { light: "Light", dark: "Dark", system: "System" },
  },
};

export function isLocaleCode(value: string): boolean {
  return Object.prototype.hasOwnProperty.call(dictionaries, value);
}
