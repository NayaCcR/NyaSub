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
