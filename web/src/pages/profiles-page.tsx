import { FormEvent, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Pencil, Plus, RefreshCw } from "lucide-react";
import {
  Badge,
  Button,
  Card,
  Checkbox,
  Collapsible,
  ConfirmDialog,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  SelectMenu,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  StatusBadge,
  Switch,
  Textarea,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { nyaKeys } from "@/lib/queries";

type Selection = { source_ids: string[]; groups: string[] };
type Profile = {
  id: string;
  name: string;
  provider_id: string;
  provider_name: string;
  rule_template_id: string;
  rule_name: string;
  target_format: string;
  parameters: Record<string, unknown>;
  selection?: Selection;
  short_link_enabled: boolean;
  enabled: boolean;
};

type Resource = {
  id: string;
  name: string;
  enabled: boolean;
  is_default?: boolean;
  type?: string;
  node_count?: number;
  capabilities?: {
    targets?: (string | { id?: string; name?: string; value?: string })[];
    data?: { targets?: string[] };
  };
};

type Group = { name: string; node_count: number };
type Data = {
  profiles: Profile[];
  sources: Resource[];
  providers: Resource[];
  rules: Resource[];
  groups: Group[];
};

const failure = (reason: unknown) => (reason instanceof Error ? reason.message : "操作失败，请重试");

export function ProfilesPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [editing, setEditing] = useState<Profile | null | undefined>(undefined);

  const profilesQuery = useQuery({
    queryKey: nyaKeys.profiles(),
    queryFn: async (): Promise<Data> => {
      const [profiles, sources, providers, rules, groups] = await Promise.all([
        api<Profile[]>("/api/v1/admin/profiles"),
        api<Resource[]>("/api/v1/admin/sources"),
        api<Resource[]>("/api/v1/admin/providers"),
        api<Resource[]>("/api/v1/admin/rules"),
        api<Group[]>("/api/v1/admin/node-groups"),
      ]);
      return { profiles, sources, providers, rules, groups };
    },
  });

  const data = profilesQuery.data;
  const loading = profilesQuery.isLoading;
  const error = profilesQuery.error ? failure(profilesQuery.error) : "";

  return (
    <div className="mx-auto max-w-[1280px] space-y-6 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow="Distribution"
        title="分发订阅"
        description="按来源与节点分组筛选节点，绑定规则模板与转换服务，输出为用户可用的专属订阅入口。"
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => void profilesQuery.refetch()}
              disabled={profilesQuery.isFetching}
            >
              <RefreshCw className={`h-4 w-4 ${profilesQuery.isFetching ? "animate-spin" : ""}`} />
              刷新
            </Button>
            <Button disabled={!data} onClick={() => setEditing(null)}>
              <Plus className="h-4 w-4" />
              新建订阅
            </Button>
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
        <span>编排链路：</span>
        <Link to="/nodes" className="inline-flex items-center gap-1 font-medium text-primary hover:underline">
          1. 整理节点与分组
          <ArrowUpRight className="h-3 w-3" />
        </Link>
        <span>→ 2. 在此配置分发订阅</span>
        <Link to="/admin/users" className="inline-flex items-center gap-1 font-medium text-primary hover:underline">
          → 3. 授权给对应用户
          <ArrowUpRight className="h-3 w-3" />
        </Link>
      </div>

      <EmptyState
        loading={loading}
        loadingLabel="正在加载分发订阅…"
        error={error}
        retryLabel="重试"
        onRetry={() => void profilesQuery.refetch()}
        empty={!loading && !error && !data?.profiles.length}
        emptyTitle="尚未创建分发订阅"
        emptyDescription="组合已同步的节点来源、规则模板和转换服务，生成专属客户端订阅。"
      />

      {data?.profiles.length ? (
        <div className="grid gap-4 lg:grid-cols-2">
          {data.profiles.map((profile, index) => (
            <Card
              key={profile.id}
              style={{ animationDelay: `${Math.min(index * 45, 240)}ms` }}
              className="nya-card-lift animate-nya-fade-up flex flex-col justify-between gap-4 border-border/80 bg-card/85 p-5 backdrop-blur-md"
            >
              <div className="space-y-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <h2 className="truncate text-lg font-semibold text-foreground">{profile.name}</h2>
                    <div className="mt-1.5 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                      <Badge variant="outline">{profile.target_format}</Badge>
                      <span>{profile.provider_name}</span>
                    </div>
                  </div>
                  <StatusBadge status={profile.enabled ? "active" : "disabled"} />
                </div>

                <dl className="space-y-2.5 rounded-xl bg-muted/35 p-4 text-xs">
                  <div className="flex items-baseline justify-between gap-4">
                    <dt className="shrink-0 text-muted-foreground">来源范围</dt>
                    <dd className="text-right font-medium text-foreground">
                      {profile.selection?.source_ids?.length
                        ? profile.selection.source_ids
                            .map((id) => data.sources.find((source) => source.id === id)?.name ?? "已移除来源")
                            .join("、")
                        : "用户全部已授权来源"}
                    </dd>
                  </div>
                  <div className="flex items-baseline justify-between gap-4">
                    <dt className="shrink-0 text-muted-foreground">节点分组</dt>
                    <dd className="text-right font-medium text-foreground">
                      {profile.selection?.groups?.length ? profile.selection.groups.join("、") : "全部分组与未分组"}
                    </dd>
                  </div>
                  <div className="flex items-baseline justify-between gap-4">
                    <dt className="shrink-0 text-muted-foreground">规则模板</dt>
                    <dd className="text-right font-medium text-foreground">{profile.rule_name}</dd>
                  </div>
                </dl>
              </div>

              <div className="flex items-center justify-between gap-2 border-t border-border/75 pt-4">
                <Link to="/subscription" className="text-xs font-medium text-primary hover:underline">
                  前往获取我的链接 →
                </Link>
                <Button variant="outline" size="sm" onClick={() => setEditing(profile)}>
                  <Pencil className="h-3.5 w-3.5" />
                  编辑订阅
                </Button>
              </div>
            </Card>
          ))}
        </div>
      ) : null}

      <Sheet open={editing !== undefined} onOpenChange={(open) => !open && setEditing(undefined)}>
        <SheetContent side="right" closeLabel="关闭订阅面板">
          <SheetHeader>
            <SheetTitle>{editing ? `编辑订阅 · ${editing.name}` : "新建分发订阅"}</SheetTitle>
            <SheetDescription>筛选来源与分组，再应用规则模板和转换后端</SheetDescription>
          </SheetHeader>
          <SheetBody>
            {editing !== undefined && data && (
              <ProfileEditor
                key={editing?.id ?? "new"}
                profile={editing}
                data={data}
                onClose={() => setEditing(undefined)}
                onSaved={async (noticeMsg) => {
                  setEditing(undefined);
                  toast({ title: noticeMsg, variant: "success" });
                  await queryClient.invalidateQueries({ queryKey: nyaKeys.profiles() });
                  await queryClient.invalidateQueries({ queryKey: nyaKeys.subscriptions() });
                }}
              />
            )}
          </SheetBody>
        </SheetContent>
      </Sheet>
    </div>
  );
}

function ProfileEditor({
  profile,
  data,
  onClose,
  onSaved,
}: {
  profile: Profile | null;
  data: Data;
  onClose: () => void;
  onSaved: (noticeMsg: string) => Promise<void>;
}) {
  const [name, setName] = useState(profile?.name ?? "");
  const [providerID, setProviderID] = useState(
    profile?.provider_id ?? data.providers.find((item) => item.enabled)?.id ?? ""
  );
  const [ruleID, setRuleID] = useState(
    profile?.rule_template_id ??
      data.rules.find((item) => item.enabled && item.is_default)?.id ??
      data.rules.find((item) => item.enabled)?.id ??
      ""
  );
  const [target, setTarget] = useState(profile?.target_format ?? "clash-meta");
  const [sources, setSources] = useState(profile?.selection?.source_ids ?? []);
  const [groups, setGroups] = useState(profile?.selection?.groups ?? []);
  const [allSources, setAllSources] = useState(!sources.length);
  const [allGroups, setAllGroups] = useState(!groups.length);
  const [enabled, setEnabled] = useState(profile?.enabled ?? true);
  const [shortLink, setShortLink] = useState(profile?.short_link_enabled ?? false);
  const [parameters, setParameters] = useState(JSON.stringify(profile?.parameters ?? {}, null, 2));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [confirmDisableOpen, setConfirmDisableOpen] = useState(false);

  const provider = data.providers.find((item) => item.id === providerID);
  const reportedTargets = provider?.capabilities?.targets ?? provider?.capabilities?.data?.targets ?? [];
  const targets = Array.from(
    new Set(
      reportedTargets
        .map((value) => (typeof value === "string" ? value : value.id || value.value || value.name || ""))
        .filter(Boolean)
    )
  );
  const choices = targets.length ? targets : ["clash-meta", "clash", "singbox", "v2ray", "surge"];

  const groupItems = Array.from(new Set([...data.groups.map((item) => item.name), ...groups])).map((gName) => ({
    id: gName,
    name: gName,
    detail: `${data.groups.find((group) => group.name === gName)?.node_count ?? 0} 个节点`,
  }));
  const sourceItems = data.sources.map((source) => ({
    id: source.id,
    name: source.name,
    detail: `${source.type === "manual" ? "独立节点 · " : ""}${source.node_count ?? 0} 个节点${source.enabled ? "" : " · 已停用"}`,
  }));

  async function save(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (!allSources && !sources.length) {
      setError("请选择至少一个来源，或使用全部已授权来源");
      return;
    }
    if (!allGroups && !groups.length) {
      setError("请选择至少一个分组，或使用全部节点");
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(parameters);
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) throw new Error();
    } catch {
      setError("转换参数必须是有效的 JSON 对象");
      return;
    }
    setBusy(true);
    try {
      await api(`/api/v1/admin/profiles${profile ? `/${profile.id}` : ""}`, {
        method: profile ? "PATCH" : "POST",
        body: JSON.stringify({
          name: name.trim(),
          provider_id: providerID,
          rule_template_id: ruleID,
          target_format: target.trim(),
          parameters: parsed,
          selection: { source_ids: allSources ? [] : sources, groups: allGroups ? [] : groups },
          short_link_enabled: shortLink,
          enabled,
        }),
      });
      await onSaved(profile ? "分发订阅已保存" : "分发订阅已创建");
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  async function disable() {
    if (!profile) return;
    setBusy(true);
    setError("");
    try {
      await api(`/api/v1/admin/profiles/${profile.id}`, { method: "DELETE" });
      setConfirmDisableOpen(false);
      await onSaved(`已停用「${profile.name}」`);
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <form onSubmit={save} className="space-y-5">
        <FormField label="订阅名称" required>
          <Input
            required
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="例如：自用 / 香港与日本"
          />
        </FormField>

        <ResourceSelection
          label="选择来源"
          allLabel="用户全部已授权来源"
          all={allSources}
          setAll={setAllSources}
          items={sourceItems}
          selected={sources}
          setSelected={setSources}
        />

        <ResourceSelection
          label="选择节点分组"
          allLabel="全部节点（包含未分组节点）"
          all={allGroups}
          setAll={setAllGroups}
          items={groupItems}
          selected={groups}
          setSelected={setGroups}
        />

        <p className="rounded-xl bg-primary/5 p-3.5 text-xs leading-5 text-muted-foreground">
          只分发同时符合「来源范围」与「任一选中分组」的启用节点。每位用户仍需获得这些来源的授权；选择全部时，后续新授权的来源和新增节点会自动加入。
        </p>

        <div className="grid gap-3 sm:grid-cols-2">
          <FormField label="转换服务" required>
            <SelectMenu
              ariaLabel="转换服务"
              fullWidth
              placeholder="请选择转换服务"
              value={providerID}
              options={data.providers.map((item) => ({
                value: item.id,
                label: `${item.name}${item.enabled ? "" : "（已停用）"}`,
              }))}
              onValueChange={setProviderID}
            />
          </FormField>
          <FormField label="规则模板" required>
            <SelectMenu
              ariaLabel="规则模板"
              fullWidth
              placeholder="请选择规则模板"
              value={ruleID}
              options={data.rules.map((item) => ({
                value: item.id,
                label: `${item.name}${item.is_default ? "（默认）" : ""}${item.enabled ? "" : "（已停用）"}`,
              }))}
              onValueChange={setRuleID}
            />
          </FormField>
        </div>

        {(!data.providers.length || !data.rules.length) && (
          <p className="text-sm text-muted-foreground">
            请先配置{" "}
            <Link to="/admin/providers" className="text-primary hover:underline">
              转换服务
            </Link>{" "}
            和{" "}
            <Link to="/admin/rules" className="text-primary hover:underline">
              规则模板
            </Link>
            。
          </p>
        )}

        <FormField
          label="客户端格式"
          required
          hint={
            targets.length
              ? "可点击下方常用格式快捷填入，也可填写自定义格式标识。"
              : "服务尚未上报支持格式，请确认所选格式受该转换服务支持。"
          }
        >
          <Input required value={target} onChange={(event) => setTarget(event.target.value)} />
          <div className="mt-2 flex flex-wrap gap-1.5">
            {choices.map((choice) => (
              <button
                key={choice}
                type="button"
                onClick={() => setTarget(choice)}
                className={`rounded-md border px-2 py-0.5 text-xs transition-colors ${
                  target === choice
                    ? "border-primary/40 bg-primary/10 text-primary"
                    : "border-border bg-background text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                {choice}
              </button>
            ))}
          </div>
        </FormField>

        <Collapsible title="高级转换参数">
          <div className="space-y-3">
            <FormField label="转换参数 JSON">
              <Textarea
                className="font-mono text-xs"
                value={parameters}
                onChange={(event) => setParameters(event.target.value)}
                spellCheck={false}
              />
            </FormField>
            <label className="flex items-center justify-between gap-3 text-sm">
              <span>启用已配置的短链接服务</span>
              <Switch checked={shortLink} onCheckedChange={setShortLink} aria-label="启用短链接服务" />
            </label>
          </div>
        </Collapsible>

        <label className="flex items-center justify-between gap-3 rounded-xl border border-border/80 bg-muted/25 p-3.5 text-sm font-medium">
          <span>启用该分发订阅</span>
          <Switch checked={enabled} onCheckedChange={setEnabled} aria-label="启用该分发订阅" />
        </label>

        {error && (
          <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2 border-t border-border/75 pt-4">
          {profile?.enabled && (
            <Button
              type="button"
              variant="destructive"
              className="mr-auto"
              disabled={busy}
              onClick={() => setConfirmDisableOpen(true)}
            >
              停用订阅
            </Button>
          )}
          <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
            取消
          </Button>
          <Button type="submit" disabled={busy || !providerID || !ruleID}>
            {busy ? "保存中…" : "保存订阅"}
          </Button>
        </div>
      </form>

      <ConfirmDialog
        open={confirmDisableOpen}
        onOpenChange={setConfirmDisableOpen}
        title={profile ? `停用分发订阅「${profile.name}」？` : "停用分发订阅"}
        description="已分配给用户的该订阅链接将立即不可用，直到重新启用。"
        confirmLabel="确认停用"
        cancelLabel="取消"
        variant="destructive"
        loading={busy}
        onConfirm={disable}
      />
    </>
  );
}

function ResourceSelection({
  label,
  allLabel,
  all,
  setAll,
  items,
  selected,
  setSelected,
}: {
  label: string;
  allLabel: string;
  all: boolean;
  setAll: (value: boolean) => void;
  items: { id: string; name: string; detail: string }[];
  selected: string[];
  setSelected: (value: string[]) => void;
}) {
  return (
    <fieldset className="space-y-2">
      <legend className="mb-1 text-sm font-medium">{label}</legend>
      <label className="flex items-center gap-2 text-sm">
        <Checkbox checked={all} onChange={(event) => setAll(event.target.checked)} />
        <span>{allLabel}</span>
      </label>
      <div className="max-h-44 space-y-1 overflow-y-auto rounded-xl border border-border/80 bg-muted/20 p-2">
        {items.length ? (
          items.map((item) => (
            <label
              key={item.id}
              className={`flex items-center gap-2.5 rounded-lg p-2 text-sm transition-colors ${
                all ? "opacity-50" : "hover:bg-card"
              }`}
            >
              <Checkbox
                checked={all || selected.includes(item.id)}
                disabled={all}
                onChange={(event) =>
                  setSelected(
                    event.target.checked ? [...selected, item.id] : selected.filter((id) => id !== item.id)
                  )
                }
              />
              <span className="min-w-0 flex-1 break-words">{item.name}</span>
              <span className="text-xs text-muted-foreground">{item.detail}</span>
            </label>
          ))
        ) : (
          <p className="p-2 text-xs text-muted-foreground">暂无选项，请先添加来源或为节点设置分组。</p>
        )}
      </div>
    </fieldset>
  );
}

export default ProfilesPage;
