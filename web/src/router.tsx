import { QueryClient } from "@tanstack/react-query";
import {
  Link,
  Outlet,
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Button, Card, EmptyState } from "@nayaccr/ui";
import { ManagementPage } from "@/components/admin/management-page";
import { useIsEmbeddedPane } from "@/components/layout/embedded-pane-context";
import { NyaSubShell } from "@/components/layout/nya-shell";
import { hasPermission, type User } from "@/lib/api";
import { sessionQueryOptions, setupStatusQueryOptions } from "@/lib/queries";
import { DashboardPage } from "@/pages/dashboard-page";
import { LoginPage } from "@/pages/login-page";
import { NodesPage, type NodesSearchParams } from "@/pages/nodes-page";
import { ProfilesPage } from "@/pages/profiles-page";
import { RulesPage } from "@/pages/rules-page";
import { SettingsPage } from "@/pages/settings-page";
import { SetupPage } from "@/pages/setup-page";
import { SourcesPage } from "@/pages/sources-page";
import { SubscriptionPage } from "@/pages/subscription-page";

export interface RouterContext {
  queryClient: QueryClient;
}

function asOptionalString(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

function parseNodesSearch(raw: Record<string, unknown>): NodesSearchParams {
  const offsetNum = Number(raw.offset);
  return {
    search: asOptionalString(raw.search),
    source_id: asOptionalString(raw.source_id),
    group: asOptionalString(raw.group),
    protocol: asOptionalString(raw.protocol),
    region: asOptionalString(raw.region),
    tag: asOptionalString(raw.tag),
    offset: Number.isInteger(offsetNum) && offsetNum > 0 ? offsetNum : undefined,
  };
}

function requirePermission(user: User, permission: string) {
  if (!hasPermission(user, permission)) {
    throw redirect({ to: "/" });
  }
}

const ADMIN_ENTRY_CANDIDATES: ReadonlyArray<{
  to:
    | "/admin/sources"
    | "/admin/rules"
    | "/admin/profiles"
    | "/admin/providers"
    | "/admin/integrations"
    | "/admin/users"
    | "/admin/sync"
    | "/admin/audit"
    | "/admin/settings";
  permission: string;
}> = [
  { to: "/admin/sources", permission: "subscription_manage" },
  { to: "/admin/rules", permission: "rule_manage" },
  { to: "/admin/profiles", permission: "profile_manage" },
  { to: "/admin/providers", permission: "provider_manage" },
  { to: "/admin/integrations", permission: "integration_manage" },
  { to: "/admin/users", permission: "user_manage" },
  { to: "/admin/sync", permission: "log_view" },
  { to: "/admin/audit", permission: "log_view" },
  { to: "/admin/settings", permission: "integration_manage" },
];

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: () => <Outlet />,
  notFoundComponent: () => (
    <div className="mx-auto flex min-h-[70vh] max-w-lg items-center justify-center p-6">
      <Card className="w-full border-border/80 bg-card/85">
        <EmptyState
          empty
          emptyTitle="页面不存在"
          emptyDescription="当前访问的地址不存在或已被移除。"
          action={
            <Link to="/">
              <Button variant="outline">返回总览</Button>
            </Link>
          }
        />
      </Card>
    </div>
  ),
});

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup",
  beforeLoad: async ({ context }) => {
    const status = await context.queryClient.ensureQueryData(setupStatusQueryOptions());
    if (status.initialized) {
      throw redirect({ to: "/" });
    }
  },
  component: SetupPage,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  beforeLoad: async ({ context }) => {
    const status = await context.queryClient.ensureQueryData(setupStatusQueryOptions());
    if (!status.initialized) {
      throw redirect({ to: "/setup" });
    }
    const user = await context.queryClient.ensureQueryData(sessionQueryOptions());
    if (user) {
      throw redirect({ to: "/" });
    }
  },
  component: LoginPage,
});

const authedRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "_authed",
  beforeLoad: async ({ context }) => {
    const user = await context.queryClient.ensureQueryData(sessionQueryOptions());
    if (!user) {
      const status = await context.queryClient.ensureQueryData(setupStatusQueryOptions());
      if (!status.initialized) {
        throw redirect({ to: "/setup" });
      }
      throw redirect({ to: "/login" });
    }
    return { user };
  },
  component: function AuthedLayoutRoute() {
    const isEmbedded = useIsEmbeddedPane();
    if (isEmbedded) {
      return <Outlet />;
    }
    return (
      <NyaSubShell>
        <Outlet />
      </NyaSubShell>
    );
  },
});

const dashboardRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/",
  component: DashboardPage,
});

const subscriptionRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/subscription",
  component: SubscriptionPage,
});

const nodesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/nodes",
  validateSearch: parseNodesSearch,
  component: function NodesRouteComponent() {
    const searchParams = nodesRoute.useSearch();
    const navigate = nodesRoute.useNavigate();
    return (
      <NodesPage
        searchParams={searchParams}
        onSearchParamsChange={(next) => {
          void navigate({
            search: () => parseNodesSearch(next as Record<string, unknown>),
            viewTransition: false,
          });
        }}
      />
    );
  },
});

const rulesShortcutRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/rules",
  beforeLoad: ({ context }) => requirePermission(context.user, "rule_manage"),
  component: RulesPage,
});

const adminIndexRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin",
  beforeLoad: ({ context }) => {
    const target = ADMIN_ENTRY_CANDIDATES.find((item) => hasPermission(context.user, item.permission));
    throw redirect({ to: target ? target.to : "/" });
  },
});

const adminSourcesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/sources",
  beforeLoad: ({ context }) => requirePermission(context.user, "subscription_manage"),
  component: SourcesPage,
});

const adminRulesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/rules",
  beforeLoad: ({ context }) => requirePermission(context.user, "rule_manage"),
  component: RulesPage,
});

const adminProfilesRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/profiles",
  beforeLoad: ({ context }) => requirePermission(context.user, "profile_manage"),
  component: ProfilesPage,
});

const adminProvidersRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/providers",
  beforeLoad: ({ context }) => requirePermission(context.user, "provider_manage"),
  component: () => <ManagementPage kind="providers" />,
});

const adminIntegrationsRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/integrations",
  beforeLoad: ({ context }) => requirePermission(context.user, "integration_manage"),
  component: () => <ManagementPage kind="integrations" />,
});

const adminUsersRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/users",
  beforeLoad: ({ context }) => requirePermission(context.user, "user_manage"),
  component: () => <ManagementPage kind="users" />,
});

const adminSyncRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/sync",
  beforeLoad: ({ context }) => requirePermission(context.user, "log_view"),
  component: () => <ManagementPage kind="sync" />,
});

const adminAuditRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/audit",
  beforeLoad: ({ context }) => requirePermission(context.user, "log_view"),
  component: () => <ManagementPage kind="audit" />,
});

const adminSettingsRoute = createRoute({
  getParentRoute: () => authedRoute,
  path: "/admin/settings",
  beforeLoad: ({ context }) => requirePermission(context.user, "integration_manage"),
  component: SettingsPage,
});

const routeTree = rootRoute.addChildren([
  setupRoute,
  loginRoute,
  authedRoute.addChildren([
    dashboardRoute,
    subscriptionRoute,
    nodesRoute,
    rulesShortcutRoute,
    adminIndexRoute,
    adminSourcesRoute,
    adminRulesRoute,
    adminProfilesRoute,
    adminProvidersRoute,
    adminIntegrationsRoute,
    adminUsersRoute,
    adminSyncRoute,
    adminAuditRoute,
    adminSettingsRoute,
  ]),
]);

export function createAppRouter(queryClient: QueryClient) {
  return createRouter({
    routeTree,
    context: { queryClient },
    defaultPreload: "intent",
    defaultPreloadStaleTime: 0,
    defaultViewTransition: false,
  });
}

export function createPaneRouter(queryClient: QueryClient, initialHref: string) {
  const history = createMemoryHistory({
    initialEntries: [initialHref || "/"],
  });
  return createRouter({
    routeTree,
    history,
    context: { queryClient },
    defaultPreload: "intent",
    defaultPreloadStaleTime: 0,
    defaultViewTransition: false,
  });
}

export type AppRouter = ReturnType<typeof createAppRouter>;

declare module "@tanstack/react-router" {
  interface Register {
    router: AppRouter;
  }
}
