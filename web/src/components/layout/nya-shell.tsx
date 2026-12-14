import { useMemo } from "react";
import { Link, useLocation, useNavigate } from "@tanstack/react-router";
import {
  AppShell,
  ThemePopover,
  type AppShellNavGroup,
  type DeckWorkspaceLabels,
  type ThemePopoverLabels,
} from "@nayaccr/ui";
import { usePaneRenderer } from "@/components/layout/embedded-pane-context";
import { LanguageSelect } from "@/components/layout/language-select";
import { SiteFooter } from "@/components/layout/site-footer";
import { UserMenu } from "@/components/layout/user-menu";
import { useAuth } from "@/components/providers/auth-provider";
import { useI18n } from "@/components/providers/locale-provider";
import { hasPermission } from "@/lib/api";
import { resolveBranding, siteConfig } from "@/lib/site-config";

export function useThemePopoverLabels(): ThemePopoverLabels {
  const { locale } = useI18n();
  return useMemo<ThemePopoverLabels>(() => {
    if (locale === "en-US") {
      return {
        trigger: "Appearance & palette",
        modeSection: "Appearance",
        paletteSection: "Color palette",
        modes: { light: "Light", dark: "Dark", system: "System" },
        accents: {
          cyan: "Glacier",
          rose: "Sakura",
          violet: "Violet",
          emerald: "Forest",
          amber: "Amber",
          graphite: "Graphite",
        },
      };
    }
    return {
      trigger: "外观与主题配色",
      modeSection: "外观模式",
      paletteSection: "主题配色",
      modes: { light: "浅色", dark: "深色", system: "跟随系统" },
      accents: {
        cyan: "冰川青",
        rose: "樱花粉",
        violet: "星云紫",
        emerald: "森系绿",
        amber: "琥珀金",
        graphite: "石墨灰",
      },
    };
  }, [locale]);
}

export function NyaSubShell({ children }: { children: React.ReactNode }) {
  const { user } = useAuth();
  const { locale, t } = useI18n();
  const themeLabels = useThemePopoverLabels();
  const paneRenderer = usePaneRenderer();
  const location = useLocation();
  const navigate = useNavigate();
  const branding = useMemo(() => resolveBranding(), []);

  const deckLabels = useMemo<DeckWorkspaceLabels>(() => {
    if (locale === "en-US") {
      return {
        defaultSpaceName: (idx) => `Space ${idx}`,
        newSpace: "New Space",
        renameSpace: "Double-click or type to rename space",
        closeSpace: "Close space tab",
        windowManager: "Windows",
        windowManagerEmpty: "No open windows in this space yet",
        tileWindows: "Tile Grid",
        minimizeAll: "Minimize All",
        closeAllWindows: "Clear Space",
        newTab: "New tab in window",
        closeTab: "Close tab",
        splitSideBySide: "Split",
        exitSplit: "Unsplit",
        detachTabToWindow: "Detach tab to new window",
        closeSplitPane: "Close split view",
        resizeSplit: "Resize split ratio",
        resizeSnapGroup: "Drag to resize both snapped windows (double-click for 50/50)",
        moveToSpace: "Move to",
        focusWindow: "Focus",
        minimizeWindow: "Minimize",
        restoreWindow: "Restore",
        maximizeWindow: "Maximize",
        unmaximizeWindow: "Restore size",
        closeWindow: "Close window",
        backHistory: "Back",
        forwardHistory: "Forward",
        switchRoute: "Switch page",
        openInNewWindow: "Window",
        openInWindowTab: "Add Tab",
        blankCanvasHint:
          "Blank Deck space — select any item from the Sidebar / Dock or press ⌘K to open a floating window.",
      };
    }
    return {
      defaultSpaceName: (idx) => `工作区 ${idx}`,
      newSpace: "新建标签页",
      renameSpace: "重命名工作区标签页",
      closeSpace: "关闭工作区标签页",
      windowManager: "窗口管理",
      windowManagerEmpty: "当前工作区暂无打开的窗口",
      tileWindows: "网格平铺",
      minimizeAll: "全部最小化",
      closeAllWindows: "清空窗口",
      newTab: "窗内新建标签页",
      closeTab: "关闭标签页",
      splitSideBySide: "并排分栏",
      exitSplit: "取消并排",
      detachTabToWindow: "拆出为独立浮窗",
      closeSplitPane: "关闭右侧分栏",
      resizeSplit: "拖拽调整窗内并排比例",
      resizeSnapGroup: "拖拽同时调整左右贴靠窗口宽窄（双击恢复等分）",
      moveToSpace: "移至标签页",
      focusWindow: "聚焦",
      minimizeWindow: "最小化",
      restoreWindow: "恢复",
      maximizeWindow: "最大化",
      unmaximizeWindow: "还原大小",
      closeWindow: "关闭窗口",
      backHistory: "后退",
      forwardHistory: "前进",
      switchRoute: "切换页面",
      openInNewWindow: "新浮窗",
      openInWindowTab: "并入标签",
      blankCanvasHint:
        "当前工作区为空白桌面 — 点击侧边栏 / 底部程序坞图标或按 ⌘K 新建浮动窗口",
    };
  }, [locale]);

  const shellGroups = useMemo<AppShellNavGroup[]>(() => {
    return siteConfig.navGroups
      .map((group) => {
        const items = group.items
          .filter((item) => hasPermission(user, item.permission))
          .map((item) => {
            const Icon = item.icon;
            return {
              href: item.href,
              label: t(item.labelKey),
              description: item.descriptionKey ? t(item.descriptionKey) : undefined,
              icon: <Icon className="h-4 w-4" />,
              dock: group.id === "personal",
            };
          });
        return {
          id: group.id,
          label: t(group.labelKey),
          items,
        };
      })
      .filter((group) => group.items.length > 0);
  }, [t, user]);

  return (
    <AppShell
      branding={{
        appName: branding.appName,
        subtitle: t(branding.taglineKey),
        logoUrl: branding.logoUrl,
        logoFallback: branding.logoFallbackText,
      }}
      groups={shellGroups}
      pathname={location.pathname}
      defaultLayout="dock"
      allowedLayouts={["dock", "sidebar", "topbar"]}
      renderPane={paneRenderer}
      deckLabels={deckLabels}
      onNavigate={(href) => void navigate({ to: href as "/" })}
      renderLink={({ href, children: linkChildren, ...rest }) => (
        <Link to={href as "/"} {...rest}>
          {linkChildren}
        </Link>
      )}
      actions={
        <div className="flex items-center gap-1.5 rounded-xl border border-border/80 bg-muted/45 p-1 shadow-sm">
          <ThemePopover labels={themeLabels} />
          <div className="hidden sm:block">
            <LanguageSelect />
          </div>
          <UserMenu />
        </div>
      }
      mobileDrawerTools={<LanguageSelect />}
      footer={<SiteFooter branding={branding} />}
      labels={{
        workspace: t("layout.header.workspace"),
        collapseSidebar: t("layout.sidebar.collapse"),
        expandSidebar: t("layout.sidebar.expand"),
        openNavigation: t("layout.nav.open"),
        closeNavigation: t("common.close"),
        openDirectory: locale === "en-US" ? "Directory" : "目录",
        directoryTitle: locale === "en-US" ? "Quick Navigation" : "快速跳转导航",
        directorySearchPlaceholder:
          locale === "en-US"
            ? "Search pages or features (arrow keys + Enter)..."
            : "搜索页面或功能名称（方向键选择，回车直达）…",
        directoryEmpty: locale === "en-US" ? "No matching pages" : "没有匹配的页面",
        backToTop: locale === "en-US" ? "Back to top" : "回到顶部",
        layoutModeLabel: t("layout.style.label"),
        layoutNames: {
          sidebar: t("layout.style.sidebar"),
          topbar: t("layout.style.topbar"),
          dock: locale === "en-US" ? "Floating Dock" : "底部工作坞",
        },
      }}
    >
      {children}
    </AppShell>
  );
}
