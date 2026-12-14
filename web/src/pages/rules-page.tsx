import { ChangeEvent, FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { useBlocker } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  BookOpen,
  Download,
  ExternalLink,
  FileUp,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Sparkles,
  Star,
  Trash2,
} from "lucide-react";
import {
  Badge,
  Button,
  Card,
  Checkbox,
  Collapsible,
  ConfirmDialog,
  CopyButton,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  EmptyState,
  FormField,
  Input,
  PageHeader,
  RollingNumberInput,
  SegmentedControl,
  StatusBadge,
  Switch,
  Textarea,
  useToast,
} from "@nayaccr/ui";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { nyaKeys } from "@/lib/queries";
import { RoutingEditor } from "@/components/rules/RoutingEditor";
import { validateRoutingDraft } from "@/components/rules/routing-model";
import { recommendedRuleProjects, rulePresets, type RulePreset } from "@/lib/rule-presets";
import {
  cacheRuleCatalog,
  DEFAULT_RULE_CATALOG_URL,
  fetchCatalogPayload,
  fetchRuleCatalog,
  normalizeCatalogURL,
  readCachedCatalog,
  RULE_CATALOG_SETTING_KEY,
  type CatalogSnapshot,
  type RuleCatalogEntry,
  type RuleCatalogSource,
} from "@/lib/rule-catalog";

type RulePayload = Record<string, unknown> & {
  groups?: { name: string; type?: string }[];
  rules?: unknown[];
};

type RuleTemplate = {
  id: string;
  name: string;
  description: string;
  priority: number;
  revision: number;
  enabled: boolean;
  is_default: boolean;
  updated_at: string;
  node_filter: unknown[];
  node_transform: unknown[];
  rule_payload: RulePayload | null;
};

type ImportPreview = {
  node_filter: unknown[];
  node_transform: unknown[];
  rule_payload: RulePayload;
  summary: { rule_count: number; group_count: number; removed_node_count: number };
  warnings: string[];
};

type RuleStarter = Omit<RulePreset, "source"> & {
  source?: RuleCatalogSource;
  catalog?: { url: string; id: string; updated_at: string; fetched_at: string };
};

const failure = (reason: unknown) => (reason instanceof Error ? reason.message : "操作失败，请重试");

export function RulesPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const rulesQuery = useQuery({
    queryKey: nyaKeys.rules(),
    queryFn: () => api<RuleTemplate[]>("/api/v1/admin/rules"),
  });

  const rules = rulesQuery.data ?? [];
  const loading = rulesQuery.isLoading;
  const error = rulesQuery.error ? failure(rulesQuery.error) : "";

  const [notice, setNotice] = useState("");
  const [actionError, setActionError] = useState("");
  const [busy, setBusy] = useState("");
  const [editing, setEditing] = useState<RuleTemplate | null | undefined>(undefined);
  const [importing, setImporting] = useState(false);
  const [catalogOpen, setCatalogOpen] = useState(false);
  const [starter, setStarter] = useState<RuleStarter | null>(null);
  const [disablingRule, setDisablingRule] = useState<RuleTemplate | null>(null);

  const refresh = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: nyaKeys.rules() });
  }, [queryClient]);

  async function makeDefault(rule: RuleTemplate) {
    setBusy(rule.id);
    setActionError("");
    setNotice("");
    try {
      await api(`/api/v1/admin/rules/${rule.id}/default`, { method: "POST" });
      const msg = `「${rule.name}」已设为默认模板，新建分发订阅时将优先使用。`;
      setNotice(msg);
      toast({ title: "已设为默认模板", description: rule.name, variant: "success" });
      await refresh();
    } catch (reason) {
      setActionError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  async function confirmDisable() {
    if (!disablingRule) return;
    setBusy(disablingRule.id);
    setActionError("");
    setNotice("");
    try {
      await api(`/api/v1/admin/rules/${disablingRule.id}`, { method: "DELETE" });
      toast({ title: "已停用规则模板", description: disablingRule.name });
      setDisablingRule(null);
      await refresh();
    } catch (reason) {
      setActionError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  const enabledPriorities = rules.filter((rule) => rule.enabled).map((rule) => rule.priority);
  const newPriority = enabledPriorities.length ? Math.min(...enabledPriorities) - 1 : 0;

  if (editing !== undefined) {
    return (
      <RuleEditor
        key={editing?.id ?? starter?.id ?? "new"}
        rule={editing}
        starter={starter}
        newPriority={newPriority}
        onClose={() => {
          setEditing(undefined);
          setStarter(null);
        }}
        onSaved={async () => {
          setEditing(undefined);
          setStarter(null);
          setActionError("");
          setNotice("规则模板已保存，下次更新客户端订阅时应用。");
          toast({ title: "规则模板已保存", description: "下次更新客户端订阅时应用。", variant: "success" });
          await refresh();
        }}
      />
    );
  }

  return (
    <div className="mx-auto max-w-[1280px] space-y-6 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow="Routing Rules"
        title="规则模板"
        description="按应用安排分流，用规则表格与策略组编辑你的订阅。默认模板在新建分发订阅时优先选中。"
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => void rulesQuery.refetch()}
              aria-label="刷新规则模板"
              disabled={rulesQuery.isFetching}
            >
              <RefreshCw className={`h-4 w-4 ${rulesQuery.isFetching ? "animate-spin" : ""}`} />
              <span className="hidden sm:inline">刷新</span>
            </Button>
            <Button variant="outline" aria-label="模板库" onClick={() => setCatalogOpen(!catalogOpen)}>
              <BookOpen className="h-4 w-4" />
              <span className="hidden sm:inline">模板库</span>
            </Button>
            <Button
              variant="outline"
              disabled={loading}
              onClick={() => {
                setStarter(null);
                setEditing(null);
              }}
            >
              <Plus className="h-4 w-4" />
              新增
            </Button>
            <Button onClick={() => setImporting(true)}>
              <FileUp className="h-4 w-4" />
              从 Clash 导入
            </Button>
          </>
        }
      />

      {catalogOpen && (
        <RuleCatalogLibrary
          onChoose={(preset) => {
            setStarter(preset);
            setEditing(null);
          }}
        />
      )}

      <Card className="border-border/80 bg-card/75 p-4 text-sm leading-6 text-muted-foreground">
        导入 Clash / Mihomo 配置时，只提取分流规则和策略组。机场的节点凭据、DNS 和本地控制端口不会写入规则模板；策略组会使用当前分发订阅中的节点。
      </Card>

      {notice && (
        <p role="status" className="rounded-xl border border-primary/20 bg-primary/10 px-4 py-3 text-sm text-primary">
          {notice}
        </p>
      )}
      {actionError && (
        <p role="alert" className="rounded-xl border border-destructive/25 bg-destructive/10 px-4 py-3 text-sm text-destructive">
          {actionError}
        </p>
      )}

      <EmptyState
        loading={loading}
        loadingLabel="正在加载规则模板…"
        error={error}
        retryLabel="重试"
        onRetry={() => void rulesQuery.refetch()}
        empty={!loading && !error && !rules.length}
        emptyTitle="尚未创建规则模板"
        emptyDescription="可以从在线模板库拉取起点，或导入现有 Clash 配置。"
      />

      {rules.length > 0 && (
        <div className="grid gap-4 lg:grid-cols-2">
          {rules.map((rule, index) => (
            <Card
              key={rule.id}
              style={{ animationDelay: `${Math.min(index * 45, 240)}ms` }}
              className="nya-card-lift animate-nya-fade-up flex flex-col justify-between space-y-4 border-border/80 bg-card/85 p-5 backdrop-blur-md"
            >
              <div className="space-y-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="break-words text-base font-semibold">{rule.name}</h2>
                      {rule.is_default && (
                        <Badge variant="default" className="gap-1">
                          <Star className="h-3 w-3" />
                          默认
                        </Badge>
                      )}
                    </div>
                    <p className="mt-1 whitespace-pre-wrap break-words text-sm text-muted-foreground">
                      {rule.description || "暂无说明"}
                    </p>
                  </div>
                  <StatusBadge status={rule.enabled ? "active" : "disabled"} />
                </div>

                <div className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
                  <span className="tabular-nums">{rule.rule_payload?.rules?.length ?? 0} 条分流规则</span>
                  <span className="tabular-nums">{rule.rule_payload?.groups?.length ?? 0} 个策略组</span>
                  <span className="tabular-nums text-muted-foreground">
                    优先级 {rule.priority} · 修订 {rule.revision}
                  </span>
                </div>

                <GroupNames payload={rule.rule_payload} />
                <p className="text-xs text-muted-foreground">更新于 {formatDate(rule.updated_at)}</p>
              </div>

              <div className="flex flex-wrap justify-end gap-2 border-t border-border/75 pt-3">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!!busy || rule.is_default || !rule.enabled}
                  onClick={() => void makeDefault(rule)}
                >
                  <Star className="h-4 w-4" />
                  {rule.is_default ? "默认模板" : "设为默认"}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!!busy}
                  onClick={() => {
                    setStarter(null);
                    setEditing(rule);
                  }}
                >
                  <Pencil className="h-4 w-4" />
                  可视化编辑
                </Button>
                {rule.enabled && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!!busy}
                    onClick={() => setDisablingRule(rule)}
                  >
                    <Trash2 className="h-4 w-4" />
                    停用
                  </Button>
                )}
              </div>
            </Card>
          ))}
        </div>
      )}

      <Dialog open={importing} onOpenChange={(next) => !busy && setImporting(next)}>
        <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto" closeLabel="关闭导入窗口">
          <DialogHeader>
            <DialogTitle>从 Clash 配置导入规则</DialogTitle>
          </DialogHeader>
          {importing && (
            <RuleImporter
              onClose={() => setImporting(false)}
              onSaved={async (savedName, isDefault) => {
                setImporting(false);
                setActionError("");
                setNotice(`「${savedName}」已导入${isDefault ? "并设为默认模板" : ""}。可在分发订阅中选择该模板。`);
                toast({
                  title: "规则已导入",
                  description: `${savedName}${isDefault ? "（已设为默认）" : ""}`,
                  variant: "success",
                });
                await refresh();
              }}
            />
          )}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={!!disablingRule}
        onOpenChange={(next) => !next && setDisablingRule(null)}
        title={disablingRule ? `停用「${disablingRule.name}」？` : "停用规则模板"}
        description="使用该模板的订阅将无法转换，直到重新启用或更换模板。"
        confirmLabel="确认停用"
        cancelLabel="取消"
        variant="destructive"
        loading={!!disablingRule && busy === disablingRule.id}
        onConfirm={confirmDisable}
      />
    </div>
  );
}

function RuleCatalogLibrary({ onChoose }: { onChoose: (preset: RuleStarter) => void }) {
  const [url, setURL] = useState(DEFAULT_RULE_CATALOG_URL);
  const [ownURL, setOwnURL] = useState("");
  const [snapshot, setSnapshot] = useState<CatalogSnapshot | null>(null);
  const [fresh, setFresh] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const request = useRef(0);

  const refresh = useCallback(async (input: string) => {
    const current = ++request.current;
    setBusy("catalog");
    setError("");
    setNotice("");
    setFresh(false);
    try {
      const normalized = normalizeCatalogURL(input, window.location.href);
      setURL(normalized);
      let cached: CatalogSnapshot | null = null;
      try {
        cached = readCachedCatalog(normalized, window.localStorage);
        window.localStorage.setItem(RULE_CATALOG_SETTING_KEY, normalized);
      } catch {
        /* Online reading remains available when browser storage is disabled. */
      }
      setSnapshot((previous) => (previous?.url === normalized ? previous : cached));
      const next = await fetchRuleCatalog(normalized);
      if (request.current !== current) return;
      setSnapshot(next);
      setFresh(true);
      let saved = false;
      try {
        saved = cacheRuleCatalog(next, window.localStorage);
      } catch {
        /* Report below without discarding the downloaded catalog. */
      }
      if (!saved) setNotice("目录已更新；浏览器未能保存缓存，离线时可使用内置起点。");
    } catch (reason) {
      if (request.current === current) setError(failure(reason));
    } finally {
      if (request.current === current) setBusy("");
    }
  }, []);

  useEffect(() => {
    const requests = request;
    setOwnURL(normalizeCatalogURL(DEFAULT_RULE_CATALOG_URL, window.location.href));
    let initial = DEFAULT_RULE_CATALOG_URL;
    try {
      initial = window.localStorage.getItem(RULE_CATALOG_SETTING_KEY) || initial;
    } catch {
      /* Use the bundled catalog. */
    }
    void refresh(initial);
    return () => {
      requests.current++;
    };
  }, [refresh]);

  async function choose(entry: RuleCatalogEntry) {
    if (!snapshot) return;
    const current = ++request.current;
    setBusy(entry.id);
    setError("");
    setNotice("");
    try {
      const payload = await fetchCatalogPayload(entry);
      if (request.current !== current) return;
      onChoose({
        id: `online-${entry.id}`,
        name: entry.name,
        description: entry.description,
        payload,
        source: entry.source,
        warnings: entry.warnings,
        catalog: {
          url: snapshot.url,
          id: entry.id,
          updated_at: snapshot.catalog.updated_at,
          fetched_at: new Date().toISOString(),
        },
      });
    } catch (reason) {
      if (request.current === current) setError(failure(reason));
    } finally {
      if (request.current === current) setBusy("");
    }
  }

  return (
    <Card className="space-y-5 border-border/80 bg-card/85 p-5" aria-label="模板库">
      <div>
        <h2 className="flex items-center gap-2 font-semibold">
          <Sparkles className="h-4 w-4 text-primary" />
          在线模板库
        </h2>
        <p className="mt-1 text-sm leading-6 text-muted-foreground">
          拉取目录后选择模板，创建可编辑副本。保存的个人模板独立维护，更新目录不会覆盖它们。
        </p>
      </div>

      <form
        onSubmit={(event) => {
          event.preventDefault();
          void refresh(url);
        }}
        className="space-y-3"
      >
        <FormField
          label="规则目录地址"
          hint="支持本站、GitHub Raw 或其他允许跨域读取的 HTTP(S) JSON 目录。只拉取公开规则文件，不发送订阅地址。"
        >
          <Input
            value={url}
            disabled={!!busy}
            onChange={(event) => setURL(event.target.value)}
            placeholder="https://example.com/rules/catalog.json"
            spellCheck={false}
          />
        </FormField>
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={!!busy || !url.trim()}>
            <RefreshCw className={`h-4 w-4 ${busy === "catalog" ? "animate-spin motion-reduce:animate-none" : ""}`} />
            {busy === "catalog" ? "正在拉取…" : "拉取 / 更新目录"}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={!!busy}
            onClick={() => void refresh(DEFAULT_RULE_CATALOG_URL)}
          >
            使用本站目录
          </Button>
        </div>
      </form>

      {snapshot && (
        <p role="status" className="text-xs leading-5 text-muted-foreground">
          {fresh ? "在线目录" : "保留的目录缓存"} · {snapshot.catalog.templates.length} 个模板 · 目录更新于{" "}
          {formatDate(snapshot.catalog.updated_at)} · 拉取于 {formatDate(snapshot.fetched_at)}
          {!fresh && "。可以继续查看目录；导入模板仍需读取对应文件。"}
        </p>
      )}
      {error && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
          {error}
          {snapshot && " 已保留上次有效目录。"}
        </p>
      )}
      {notice && (
        <p role="status" className="rounded-lg border border-primary/20 bg-primary/10 p-3 text-sm text-primary">
          {notice}
        </p>
      )}

      {snapshot && (
        <div className="grid gap-3 lg:grid-cols-2 xl:grid-cols-3">
          {snapshot.catalog.templates.map((entry) => (
            <article
              key={entry.id}
              className="flex min-w-0 flex-col gap-3 rounded-xl border border-border/80 bg-background/55 p-4"
            >
              <div>
                <h3 className="font-medium">{entry.name}</h3>
                <p className="mt-1 text-xs text-primary">
                  {entry.payload_url ? "可视化编辑 · SubConverter 配置" : "外部 SubConverter 配置"}
                </p>
              </div>
              <p className="flex-1 text-sm leading-6 text-muted-foreground">{entry.description}</p>
              {(entry.rule_count !== undefined || entry.group_count !== undefined) && (
                <p className="text-xs text-muted-foreground">
                  {entry.rule_count !== undefined && `${entry.rule_count.toLocaleString()} 条规则`}
                  {entry.rule_count !== undefined && entry.group_count !== undefined && " · "}
                  {entry.group_count !== undefined && `${entry.group_count} 个策略组`}
                </p>
              )}
              <PresetNotes preset={entry} />
              {entry.payload_url ? (
                <Button variant="outline" disabled={!!busy} onClick={() => void choose(entry)}>
                  <Download className="h-4 w-4" />
                  {busy === entry.id ? "正在拉取模板…" : "拉取并新建"}
                </Button>
              ) : (
                <p className="text-xs leading-5 text-muted-foreground">
                  此 INI 由 SubConverter 后端读取。可复制到 NyaSubConverter 的外部配置；本编辑器不能直接编辑 INI，也不会展开 MRS。
                </p>
              )}
              <Collapsible title="SubConverter 配置链接" className="bg-background/40">
                <div className="space-y-2">
                  <Input
                    readOnly
                    aria-label={`${entry.name} 配置链接`}
                    className="text-xs"
                    value={entry.config_url}
                    onFocus={(event) => event.currentTarget.select()}
                  />
                  <div className="flex flex-wrap items-center gap-3">
                    <CopyButton
                      value={entry.config_url}
                      size="sm"
                      variant="ghost"
                      label="复制配置链接"
                      copiedLabel="链接已复制"
                      onCopied={() => setNotice("链接已复制。")}
                    >
                      <span>复制链接</span>
                    </CopyButton>
                    <a
                      className="inline-flex items-center gap-1 text-xs text-primary hover:underline"
                      href={entry.config_url}
                      target="_blank"
                      rel="noreferrer"
                    >
                      查看 INI
                      <ExternalLink className="h-3 w-3" />
                    </a>
                  </div>
                </div>
              </Collapsible>
            </article>
          ))}
        </div>
      )}

      <div className="rounded-xl bg-muted/35 p-4">
        <FormField
          label="本站公开规则目录"
          hint="把这个地址填入 NyaSubConverter 的规则目录设置，即可在线拉取本项目源码中的模板。需使用转换后端可访问的站点地址；本地地址只适合本地测试。"
        >
          <div className="flex min-w-0 gap-2">
            <Input
              readOnly
              className="min-w-0 flex-1 text-xs"
              value={ownURL}
              onFocus={(event) => event.currentTarget.select()}
            />
            <CopyButton
              value={ownURL}
              disabled={!ownURL}
              label="复制本站规则目录"
              copiedLabel="已复制本站规则目录"
              onCopied={() => setNotice("本站规则目录链接已复制。")}
            />
          </div>
        </FormField>
      </div>

      <Collapsible title="随版本附带的离线起点" defaultOpen={!snapshot}>
        <p className="mb-3 text-xs leading-5 text-muted-foreground">
          网络不可用时也能创建草稿。公开快照的来源版本保持固定；在线更新后需重新拉取并新建。
        </p>
        <div className="grid gap-3 lg:grid-cols-3">
          {rulePresets.map((preset) => (
            <article
              key={preset.id}
              className="flex flex-col gap-3 rounded-xl border border-border/80 bg-background/55 p-4"
            >
              <h3 className="font-medium">{preset.name}</h3>
              <p className="flex-1 text-sm leading-6 text-muted-foreground">{preset.description}</p>
              <p className="text-xs text-muted-foreground">
                {preset.payload.rules.length.toLocaleString()} 条规则 · {preset.payload.groups.length} 个策略组
              </p>
              <PresetNotes preset={preset} />
              <Button variant="outline" disabled={!!busy} onClick={() => onChoose(preset)}>
                <Plus className="h-4 w-4" />
                以此新建
              </Button>
            </article>
          ))}
        </div>
      </Collapsible>

      <Collapsible title="社区规则与格式说明">
        <div className="grid gap-3 lg:grid-cols-3">
          {recommendedRuleProjects.map((project) => (
            <article key={project.name} className="space-y-2 rounded-xl bg-muted/35 p-4">
              <a
                className="inline-flex items-center gap-1.5 font-medium text-primary hover:underline"
                href={project.url}
                target="_blank"
                rel="noreferrer"
              >
                {project.name}
                <ExternalLink className="h-3.5 w-3.5" />
              </a>
              <p className="text-sm leading-6">{project.description}</p>
              <p className="text-xs leading-5 text-muted-foreground">{project.compatibility}</p>
            </article>
          ))}
        </div>
      </Collapsible>
    </Card>
  );
}

function GroupNames({ payload }: { payload?: RulePayload | null }) {
  const groups = payload?.groups;
  if (!Array.isArray(groups) || !groups.length) return null;
  return (
    <div className="flex max-h-32 flex-wrap gap-1.5 overflow-y-auto" aria-label="策略组">
      {groups
        .filter((group) => group && typeof group === "object" && typeof group.name === "string")
        .map((group, index) => (
          <Badge key={`${group.name}-${index}`} variant="outline" className="max-w-full break-words font-normal">
            {group.name}
            {typeof group.type === "string" && <span className="ml-1 text-muted-foreground">· {group.type}</span>}
          </Badge>
        ))}
    </div>
  );
}

function RuleImporter({
  onClose,
  onSaved,
}: {
  onClose: () => void;
  onSaved: (name: string, isDefault: boolean) => Promise<void>;
}) {
  const [content, setContent] = useState("");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [makeDefault, setMakeDefault] = useState(true);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  function changeContent(value: string) {
    setContent(value);
    setPreview(null);
    setError("");
  }

  async function readFile(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    setBusy("read");
    setError("");
    try {
      changeContent(await file.text());
      if (!name.trim()) setName(file.name.replace(/\.(yaml|yml|txt)$/i, ""));
    } catch {
      setError("无法读取文件，请重新选择或直接粘贴配置文本。");
    } finally {
      setBusy("");
      event.target.value = "";
    }
  }

  async function inspect() {
    if (!content.trim()) {
      setError("请先选择文件或粘贴 Clash 配置。");
      return;
    }
    setBusy("preview");
    setError("");
    setPreview(null);
    try {
      setPreview(
        await api<ImportPreview>("/api/v1/admin/rules/import/preview", {
          method: "POST",
          body: JSON.stringify({ content }),
        })
      );
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!preview) {
      await inspect();
      return;
    }
    if (!name.trim()) {
      setError("请填写模板名称。");
      return;
    }
    setBusy("save");
    setError("");
    try {
      await api("/api/v1/admin/rules/import", {
        method: "POST",
        body: JSON.stringify({
          content,
          name: name.trim(),
          description: description.trim(),
          make_default: makeDefault,
        }),
      });
      await onSaved(name.trim(), makeDefault);
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy("");
    }
  }

  return (
    <form onSubmit={save} className="space-y-4">
      <p className="rounded-lg bg-primary/5 p-3 text-sm leading-6 text-muted-foreground">
        粘贴完整的 Clash / Mihomo YAML，或读取本地文件。先预览提取结果，再保存为模板；原配置中的节点凭据不会保留。
      </p>
      <FormField label="选择配置文件" hint="支持 .yaml、.yml、.txt，也可直接在下方粘贴。">
        <input
          type="file"
          accept=".yaml,.yml,.txt,text/plain,application/yaml"
          disabled={!!busy}
          onChange={(event) => void readFile(event)}
          className="block w-full min-w-0 rounded-lg border border-border p-2 text-xs file:mr-3 file:rounded-md file:border-0 file:bg-muted file:px-3 file:py-2 file:text-foreground"
        />
      </FormField>
      <FormField label="Clash 配置文本">
        <Textarea
          className="h-40 font-mono text-xs"
          value={content}
          disabled={!!busy}
          onChange={(event) => changeContent(event.target.value)}
          spellCheck={false}
          placeholder={"proxy-groups:\n  - name: 节点选择\n    type: select\n    proxies: [...]\nrules:\n  - MATCH,节点选择"}
        />
      </FormField>
      <Button type="button" variant="outline" disabled={!!busy || !content.trim()} onClick={() => void inspect()}>
        <FileUp className="h-4 w-4" />
        {busy === "preview" ? "正在提取…" : preview ? "重新预览" : "预览提取结果"}
      </Button>

      {preview && (
        <section className="space-y-3 rounded-xl border border-border/80 bg-muted/20 p-3.5" aria-label="导入预览">
          <h3 className="text-sm font-semibold">提取结果</h3>
          <div className="grid grid-cols-3 gap-2 text-center text-xs text-muted-foreground">
            <div className="rounded-lg bg-background p-3">
              <strong className="mb-1 block text-xl tabular-nums text-foreground">
                {preview.summary.rule_count.toLocaleString()}
              </strong>
              分流规则
            </div>
            <div className="rounded-lg bg-background p-3">
              <strong className="mb-1 block text-xl tabular-nums text-foreground">
                {preview.summary.group_count.toLocaleString()}
              </strong>
              策略组
            </div>
            <div className="rounded-lg bg-background p-3">
              <strong className="mb-1 block text-xl tabular-nums text-foreground">
                {preview.summary.removed_node_count.toLocaleString()}
              </strong>
              已移除机场节点
            </div>
          </div>
          <GroupNames payload={preview.rule_payload} />
          {!!preview.warnings?.length && (
            <div className="rounded-lg bg-amber-500/10 p-3 text-sm leading-6">
              <p className="font-medium">导入说明</p>
              <ul className="mt-1 list-disc space-y-1 pl-4">
                {preview.warnings.map((warning, index) => (
                  <li key={index}>{warning}</li>
                ))}
              </ul>
            </div>
          )}
          <Collapsible title="查看提取的模板 JSON">
            <Textarea
              readOnly
              aria-label="提取的模板 JSON"
              className="h-52 font-mono text-xs"
              value={JSON.stringify(
                {
                  node_filter: preview.node_filter,
                  node_transform: preview.node_transform,
                  rule_payload: preview.rule_payload,
                },
                null,
                2
              )}
              spellCheck={false}
            />
          </Collapsible>
        </section>
      )}

      <FormField label="模板名称" required>
        <Input
          required
          value={name}
          disabled={!!busy}
          onChange={(event) => setName(event.target.value)}
          placeholder="例如：机场分流规则"
        />
      </FormField>
      <FormField label="说明">
        <Textarea
          value={description}
          disabled={!!busy}
          onChange={(event) => setDescription(event.target.value)}
          placeholder="来源、用途或自己的调整"
        />
      </FormField>
      <label className="flex items-start gap-2.5 text-sm">
        <Checkbox
          checked={makeDefault}
          disabled={!!busy}
          onChange={(event) => setMakeDefault(event.target.checked)}
          className="mt-1"
        />
        <span>
          设为默认模板
          <span className="mt-1 block text-xs leading-5 text-muted-foreground">
            新建分发订阅时优先选中；已有订阅可在「分发订阅」中编辑切换。
          </span>
        </span>
      </label>

      {error && (
        <p role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2 border-t border-border/80 pt-4">
        <Button type="button" variant="outline" disabled={!!busy} onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={!!busy || !preview || !name.trim()}>
          {busy === "save" ? "保存中…" : "保存规则模板"}
        </Button>
      </div>
    </form>
  );
}

function PresetNotes({ preset }: { preset: Pick<RuleStarter, "source" | "warnings" | "catalog"> }) {
  return (
    <div className="space-y-2 text-xs leading-5 text-muted-foreground">
      {preset.source && (
        <p>
          来源：
          <a href={preset.source.url} target="_blank" rel="noreferrer" className="text-primary hover:underline">
            {preset.source.name}
          </a>
          {preset.source.retrieved_at && ` · 获取于 ${preset.source.retrieved_at.slice(0, 10)}`}
        </p>
      )}
      {preset.catalog && <p>在线目录版本：{formatDate(preset.catalog.updated_at)} · 已拉取为独立草稿</p>}
      {!!preset.warnings?.length && (
        <ul className="list-disc space-y-1 pl-4">
          {preset.warnings.map((warning) => (
            <li key={warning}>{warning}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

function RuleEditor({
  rule,
  starter,
  newPriority,
  onClose,
  onSaved,
}: {
  rule: RuleTemplate | null;
  starter: RuleStarter | null;
  newPriority: number;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState(rule?.name ?? starter?.name ?? "");
  const [description, setDescription] = useState(rule?.description ?? starter?.description ?? "");
  const [priority, setPriority] = useState<number | "">(rule?.priority ?? newPriority);
  const [enabled, setEnabled] = useState(rule?.enabled ?? true);
  const [filter, setFilter] = useState(JSON.stringify(rule?.node_filter ?? [], null, 2));
  const [transform, setTransform] = useState(JSON.stringify(rule?.node_transform ?? [], null, 2));
  const [payload, setPayload] = useState<Record<string, unknown> | null>(() =>
    structuredClone(
      rule
        ? rule.rule_payload
        : starter
          ? {
              ...starter.payload,
              ...(starter.source || starter.warnings || starter.catalog
                ? {
                    provenance: {
                      source: starter.source,
                      warnings: starter.warnings,
                      catalog: starter.catalog,
                    },
                  }
                : {}),
            }
          : {
              format: "clash",
              rules: ["MATCH,节点选择"],
              groups: [
                {
                  name: "节点选择",
                  type: "select",
                  proxies: ["DIRECT"],
                  include_all_nodes: true,
                  nodes_position: 0,
                },
              ],
            }
    )
  );
  const [view, setView] = useState<"visual" | "advanced">("visual");
  const [rawDraft, setRawDraft] = useState("");
  const [rawChanged, setRawChanged] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [makeDefault, setMakeDefault] = useState(false);
  const [savedID, setSavedID] = useState(rule?.id);
  const [pending, setPending] = useState(false);
  const [confirmCloseOpen, setConfirmCloseOpen] = useState(false);

  const hasUnsaved = dirty || rawChanged || pending;

  const blocker = useBlocker({
    shouldBlockFn: () => hasUnsaved,
    enableBeforeUnload: () => hasUnsaved,
    withResolver: true,
  });

  function close() {
    if (hasUnsaved) {
      setConfirmCloseOpen(true);
      return;
    }
    onClose();
  }

  function switchView(next: "visual" | "advanced") {
    if (next === view) return;
    if (pending) {
      setError("请先应用或取消当前正在编辑的规则或策略组。");
      return;
    }
    if (next === "advanced") {
      setRawDraft(JSON.stringify(payload, null, 2));
      setRawChanged(false);
    }
    if (next === "visual" && rawChanged) {
      setError("请先应用 JSON 修改，或点击「放弃 JSON 修改」。");
      return;
    }
    setError("");
    setView(next);
  }

  function applyRaw(): { value: Record<string, unknown> | null } | null {
    try {
      const next: unknown = JSON.parse(rawDraft);
      if (next !== null && (typeof next !== "object" || Array.isArray(next))) {
        throw new Error("逻辑规则必须是 JSON 对象或 null。");
      }
      const typed = next as Record<string, unknown> | null;
      if (typed?.format === "clash") {
        const problems = validateRoutingDraft(typed);
        if (problems.length) throw new Error(problems[0]);
      }
      setPayload(typed);
      setRawChanged(false);
      setDirty(true);
      setError("");
      return { value: typed };
    } catch (reason) {
      setError(reason instanceof SyntaxError ? "逻辑规则 JSON 格式有误。" : failure(reason));
      return null;
    }
  }

  async function save() {
    setError("");
    if (pending) {
      setError("请先应用或取消当前正在编辑的规则或策略组，再保存模板。");
      return;
    }
    if (!name.trim()) {
      setError("请填写模板名称。");
      return;
    }
    const applied = rawChanged ? applyRaw() : { value: payload };
    if (!applied) return;
    const rulePayload = applied.value;
    let nodeFilter: unknown;
    let nodeTransform: unknown;
    try {
      nodeFilter = JSON.parse(filter);
      nodeTransform = JSON.parse(transform);
      if (!Array.isArray(nodeFilter) || !Array.isArray(nodeTransform)) {
        throw new Error("节点过滤与节点变换必须是 JSON 数组。");
      }
      if (rulePayload?.format === "clash") {
        const problems = validateRoutingDraft(rulePayload);
        if (problems.length) throw new Error(problems[0]);
      }
    } catch (reason) {
      setError(reason instanceof SyntaxError ? "高级设置中存在无效 JSON，请检查后重试。" : failure(reason));
      return;
    }
    if (
      priority === "" ||
      !Number.isInteger(Number(priority)) ||
      Number(priority) < -2147483648 ||
      Number(priority) > 2147483647
    ) {
      setError("优先级必须是 32 位整数。");
      return;
    }

    setBusy(true);
    try {
      const saved = await api<{ id: string } | undefined>(`/api/v1/admin/rules${savedID ? `/${savedID}` : ""}`, {
        method: savedID ? "PATCH" : "POST",
        body: JSON.stringify({
          name: name.trim(),
          description: description.trim(),
          priority: Number(priority),
          enabled,
          node_filter: nodeFilter,
          node_transform: nodeTransform,
          rule_payload: rulePayload,
        }),
      });
      const id = savedID ?? saved?.id;
      setSavedID(id);
      if (makeDefault && enabled && id) {
        await api(`/api/v1/admin/rules/${id}/default`, { method: "POST" });
      }
      setDirty(false);
      setRawChanged(false);
      await onSaved();
    } catch (reason) {
      setError(failure(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-[1280px] space-y-5 px-4 py-7 sm:px-6">
      <PageHeader
        eyebrow="Rule Editor"
        title={rule ? `编辑 · ${rule.name}` : "新建规则模板"}
        description="规则从上向下匹配，先命中的规则生效。修改保存后，更新客户端订阅即可应用。"
        actions={
          <>
            <Button variant="outline" disabled={busy} onClick={close}>
              <ArrowLeft className="h-4 w-4" />
              返回
            </Button>
            <Button disabled={busy} onClick={() => void save()}>
              <Save className="h-4 w-4" />
              {busy ? "保存中…" : "保存模板"}
            </Button>
          </>
        }
      />

      <Card className="grid gap-4 border-border/80 bg-card/85 p-4 sm:grid-cols-2" aria-label="模板信息">
        <FormField label="模板名称" required>
          <Input
            required
            disabled={busy}
            value={name}
            onChange={(event) => {
              setName(event.target.value);
              setDirty(true);
            }}
            placeholder="给这套规则起个名字"
          />
        </FormField>
        <FormField label="说明">
          <Input
            disabled={busy}
            value={description}
            onChange={(event) => {
              setDescription(event.target.value);
              setDirty(true);
            }}
            placeholder="适用场景或来源"
          />
        </FormField>
        <div className="flex flex-wrap items-center gap-5 text-sm sm:col-span-2">
          <label className="flex items-center gap-2">
            <Switch
              disabled={busy}
              checked={enabled}
              onCheckedChange={(checked) => {
                setEnabled(checked);
                setDirty(true);
              }}
              aria-label="启用模板"
            />
            <span>启用模板</span>
          </label>
          {!rule?.is_default && (
            <label className="flex items-center gap-2">
              <Switch
                disabled={busy || !enabled}
                checked={makeDefault && enabled}
                onCheckedChange={(checked) => {
                  setMakeDefault(checked);
                  setDirty(true);
                }}
                aria-label="保存并设为默认"
              />
              <span>保存并设为默认</span>
            </label>
          )}
          {rule?.is_default && (
            <Badge variant="default" className="gap-1">
              <Star className="h-3 w-3" />
              当前默认
            </Badge>
          )}
          <span role="status" className="text-xs text-muted-foreground">
            {dirty || rawChanged ? "有未保存的修改" : rule ? `修订 ${rule.revision}` : "新模板草稿"}
          </span>
        </div>
      </Card>

      {starter && (
        <Card className="border-border/80 bg-card/75 p-4">
          <PresetNotes preset={starter} />
        </Card>
      )}

      <div>
        <SegmentedControl
          ariaLabel="编辑方式"
          value={view}
          options={[
            { value: "visual", label: "可视化编辑" },
            { value: "advanced", label: "高级设置与 JSON" },
          ]}
          onValueChange={(next) => switchView(next)}
        />
      </div>

      {view === "visual" &&
        (payload?.format === "clash" ? (
          <RoutingEditor
            value={payload}
            onChange={(next) => {
              setPayload(next);
              setDirty(true);
              setError("");
            }}
            onPendingChange={setPending}
            disabled={busy}
          />
        ) : (
          <Card className="space-y-3 border-border/80 bg-card/85 p-5">
            <h2 className="font-medium">此模板使用转换服务自定义格式</h2>
            <p className="text-sm text-muted-foreground">
              可以在高级设置中编辑原内容，或创建 Clash 分流模板使用规则表格。
            </p>
            <Button variant="outline" onClick={() => switchView("advanced")}>
              编辑原始格式
            </Button>
          </Card>
        ))}

      {view === "advanced" && (
        <Card className="space-y-5 border-border/80 bg-card/85 p-5">
          <FormField label="优先级" hint="启用模板中优先级最高的模板作为默认。" className="max-w-xs">
            <RollingNumberInput
              ariaLabel="优先级"
              min={-2147483648}
              max={2147483647}
              step={1}
              disabled={busy}
              value={priority}
              onValueChange={(next) => {
                setPriority(next);
                setDirty(true);
              }}
            />
          </FormField>
          <div className="grid gap-4 lg:grid-cols-2">
            <FormField label="节点过滤 JSON">
              <Textarea
                disabled={busy}
                className="font-mono text-xs"
                value={filter}
                onChange={(event) => {
                  setFilter(event.target.value);
                  setDirty(true);
                }}
                spellCheck={false}
              />
            </FormField>
            <FormField label="节点变换 JSON">
              <Textarea
                disabled={busy}
                className="font-mono text-xs"
                value={transform}
                onChange={(event) => {
                  setTransform(event.target.value);
                  setDirty(true);
                }}
                spellCheck={false}
              />
            </FormField>
          </div>
          <FormField label="逻辑规则 JSON" hint="与可视化编辑共用同一份规则。应用修改后可切回表格。">
            <Textarea
              disabled={busy}
              className="h-96 font-mono text-xs"
              value={rawDraft}
              onChange={(event) => {
                setRawDraft(event.target.value);
                setRawChanged(true);
              }}
              spellCheck={false}
            />
          </FormField>
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" disabled={busy || !rawChanged} onClick={() => applyRaw()}>
              应用 JSON 修改
            </Button>
            <Button
              variant="ghost"
              disabled={busy || !rawChanged}
              onClick={() => {
                setRawDraft(JSON.stringify(payload, null, 2));
                setRawChanged(false);
                setError("");
              }}
            >
              放弃 JSON 修改
            </Button>
          </div>
        </Card>
      )}

      {error && (
        <p role="alert" className="rounded-xl border border-destructive/25 bg-destructive/10 p-3 text-sm text-destructive">
          {error}
        </p>
      )}

      <div className="nya-glass-float sticky bottom-3 z-20 flex items-center justify-between gap-3 rounded-xl border border-border/80 px-4 py-3 shadow-lg">
        <span className="hidden text-xs text-muted-foreground sm:inline">
          {hasUnsaved ? "修改尚未保存" : "保存后可在分发订阅中选用"}
        </span>
        <div className="ml-auto flex shrink-0 gap-2">
          <Button className="whitespace-nowrap" variant="outline" disabled={busy} onClick={close}>
            返回列表
          </Button>
          <Button className="whitespace-nowrap" disabled={busy} onClick={() => void save()}>
            <Save className="h-4 w-4" />
            {busy ? "保存中…" : "保存模板"}
          </Button>
        </div>
      </div>

      <ConfirmDialog
        open={confirmCloseOpen}
        onOpenChange={setConfirmCloseOpen}
        title="放弃未保存的修改？"
        description="当前规则模板仍有尚未保存的修改，返回列表后草稿将丢失。"
        confirmLabel="放弃修改并返回"
        cancelLabel="继续编辑"
        variant="destructive"
        onConfirm={() => {
          setConfirmCloseOpen(false);
          onClose();
        }}
      />

      <ConfirmDialog
        open={blocker.status === "blocked"}
        onOpenChange={(next) => {
          if (!next && blocker.status === "blocked") {
            blocker.reset();
          }
        }}
        title="离开规则编辑器？"
        description="有尚未保存的修改，确定离开当前编辑页面？"
        confirmLabel="离开页面"
        cancelLabel="留在此页"
        variant="destructive"
        onConfirm={() => {
          if (blocker.status === "blocked") {
            blocker.proceed();
          }
        }}
      />
    </div>
  );
}

export default RulesPage;
