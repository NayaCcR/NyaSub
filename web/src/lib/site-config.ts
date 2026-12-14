import type { LucideIcon } from "lucide-react";
import {
  Activity, BookOpenCheck, Boxes, Cable, Gauge, KeyRound,
  Link2, Network, ShieldCheck, Tags, Users, Settings,
} from "lucide-react";

/**
 * The one file to edit when reusing this template.
 * Everything below is a compile-time default; anything the backend returns from
 * its site-config endpoint overrides it at runtime (see `resolveBranding`).
 */

export type LayoutStyle = "sidebar" | "topbar";

export type NavItem = {
  href: string;
  labelKey: string;
  /** Optional short subtitle shown in the ⌘K command directory. */
  descriptionKey?: string;
  icon: LucideIcon;
  /** Only render when the viewer is signed in. */
  private?: boolean;
  /** Required backend permission. Admin roles are granted every permission. */
  permission?: string;
};

export type NavGroup = {
  id: string;
  labelKey: string;
  items: NavItem[];
};

export type Branding = {
  appName: string;
  /** Shown under the app name in the sidebar header. */
  taglineKey: string;
  /** Path or absolute URL. Empty string falls back to `logoFallbackText`. */
  logoUrl: string;
  /** Rendered in a rounded tile when no logo image is available or it fails to load. */
  logoFallbackText: string;
  /** Square logo edge length in px, per layout. */
  logoSize: { sidebar: number; topbar: number };
  faviconUrl: string;
};

export type SiteConfig = {
  branding: Branding;
  /**
   * Which shell to render by default. Viewers may switch it when
   * `layoutSwitchable` is enabled.
   */
  layout: LayoutStyle;
  /** Allow viewers to switch between the two template shell variants. */
  layoutSwitchable: boolean;
  navGroups: NavGroup[];
  footer: {
    /** Rendered as `{app} by {author}` through the `layout.footer.credit` message. */
    author: string;
    repositoryUrl: string;
    credits: { label: string; url: string; prefix: string; noteKey: string }[];
  };
};

export const siteConfig: SiteConfig = {
  branding: {
    appName: "NyaSub",
    taglineKey: "layout.header.console",
    logoUrl: "/logo.png",
    logoFallbackText: "N",
    logoSize: { sidebar: 36, topbar: 32 },
    faviconUrl: "/favicon.ico",
  },

  layout: "sidebar",
  layoutSwitchable: true,

  navGroups: [
    { id: "personal", labelKey: "layout.groups.personal", items: [
      { href: "/", labelKey: "nav.dashboard", descriptionKey: "navDesc.dashboard", icon: Gauge, private: true, permission: "subscription_view" },
      { href: "/subscription", labelKey: "nav.subscription", descriptionKey: "navDesc.subscription", icon: KeyRound, private: true, permission: "subscription_view" },
      { href: "/nodes", labelKey: "nav.nodes", descriptionKey: "navDesc.nodes", icon: Tags, private: true, permission: "subscription_view" },
    ]},
    { id: "resources", labelKey: "layout.groups.resources", items: [
      { href: "/admin/sources", labelKey: "nav.sources", descriptionKey: "navDesc.sources", icon: Network, private: true, permission: "subscription_manage" },
      { href: "/admin/rules", labelKey: "nav.rules", descriptionKey: "navDesc.rules", icon: BookOpenCheck, private: true, permission: "rule_manage" },
      { href: "/admin/profiles", labelKey: "nav.profiles", descriptionKey: "navDesc.profiles", icon: Boxes, private: true, permission: "profile_manage" },
      { href: "/admin/providers", labelKey: "nav.providers", descriptionKey: "navDesc.providers", icon: Cable, private: true, permission: "provider_manage" },
      { href: "/admin/integrations", labelKey: "nav.integrations", descriptionKey: "navDesc.integrations", icon: Link2, private: true, permission: "integration_manage" },
    ]},
    { id: "administration", labelKey: "layout.groups.administration", items: [
      { href: "/admin/users", labelKey: "nav.users", descriptionKey: "navDesc.users", icon: Users, private: true, permission: "user_manage" },
      { href: "/admin/sync", labelKey: "nav.sync", descriptionKey: "navDesc.sync", icon: Activity, private: true, permission: "log_view" },
      { href: "/admin/audit", labelKey: "nav.audit", descriptionKey: "navDesc.audit", icon: ShieldCheck, private: true, permission: "log_view" },
      { href: "/admin/settings", labelKey: "nav.settings", descriptionKey: "navDesc.settings", icon: Settings, private: true, permission: "integration_manage" },
    ]},
  ],

  footer: {
    author: "NayaCcR",
    repositoryUrl: "https://github.com/nayaccr/nyasub",
    credits: [],
  },
};

/** Runtime overrides a backend may supply. Every field is optional. */
export type BrandingOverrides = {
  app_name?: string | null;
  logo_url?: string | null;
  favicon_url?: string | null;
  layout?: string | null;
  repository?: string | null;
};

export function resolveBranding(overrides?: BrandingOverrides | null): Branding {
  const base = siteConfig.branding;
  return {
    ...base,
    appName: trimmed(overrides?.app_name) ?? base.appName,
    logoUrl: trimmed(overrides?.logo_url) ?? base.logoUrl,
    faviconUrl: trimmed(overrides?.favicon_url) ?? base.faviconUrl,
  };
}

export function resolveLayout(overrides?: BrandingOverrides | null): LayoutStyle {
  return isLayoutStyle(overrides?.layout) ? overrides.layout : siteConfig.layout;
}

export function isLayoutStyle(value: unknown): value is LayoutStyle {
  return value === "sidebar" || value === "topbar";
}

function trimmed(value: string | null | undefined): string | null {
  const text = (value ?? "").trim();
  return text || null;
}
