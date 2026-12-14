import { FormEvent, useEffect, useState } from "react";
import { Activity, LoaderCircle, Square } from "lucide-react";
import {
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  FormField,
  Input,
  ProgressBar,
  RollingNumberInput,
} from "@nayaccr/ui";
import {
  buildProbeOptions,
  defaultProbeDraft,
  formatProbeBytes,
  isProbeActive,
  jobLabels,
  measurementText,
  modeLabels,
  modeShortLabels,
  probeModes,
  type ProbeDraft,
  type ProbeResult,
  type ProbeTarget,
} from "./probe-model";
import type { useNodeProbes } from "./use-node-probes";

export function ProbeResultSummary({
  result,
  compact = false,
}: {
  result?: ProbeResult;
  compact?: boolean;
}) {
  if (!result) return null;
  return (
    <div className={compact ? "mt-2 space-y-1 text-xs" : "grid gap-2 sm:grid-cols-2"}>
      {result.status !== "completed" && (
        <p className={`text-muted-foreground ${compact ? "" : "sm:col-span-2"}`}>
          {jobLabels[result.status]}
        </p>
      )}
      {(result.measurements ?? []).map((measurement, index) => (
        <div
          key={`${measurement.mode}-${index}`}
          className={`${compact ? "" : "rounded-lg bg-muted/40 p-2.5 text-sm"} ${
            measurement.status === "error" ? "text-destructive" : ""
          }`}
        >
          <span className="font-medium">{modeShortLabels[measurement.mode]}：</span>
          <span className="break-words tabular-nums">{measurementText(measurement)}</span>
          {!compact && measurement.mode === "download" && measurement.bytes !== undefined && (
            <p className="mt-1 text-xs text-muted-foreground">
              已传输 {formatProbeBytes(measurement.bytes)}
              {measurement.duration_ms !== undefined
                ? ` · ${(measurement.duration_ms / 1000).toFixed(1)} 秒`
                : ""}
            </p>
          )}
        </div>
      ))}
    </div>
  );
}

export function ProbePanel({
  open,
  targets,
  probes,
  onClose,
}: {
  open: boolean;
  targets: ProbeTarget[];
  probes: ReturnType<typeof useNodeProbes>;
  onClose: () => void;
}) {
  const [draft, setDraft] = useState<ProbeDraft>({
    ...defaultProbeDraft,
    modes: [...defaultProbeDraft.modes],
  });
  const [validationError, setValidationError] = useState("");
  const active = isProbeActive(probes.job);
  const locked = active || probes.busy || probes.restoring;

  useEffect(() => {
    if (!probes.capabilities) return;
    const capabilities = probes.capabilities;
    setDraft((current) => ({
      ...current,
      modes: current.modes.filter((mode) => capabilities[mode]?.available),
    }));
  }, [probes.capabilities]);

  useEffect(() => {
    if (open) setValidationError("");
  }, [open]);

  function update<K extends keyof ProbeDraft>(key: K, value: ProbeDraft[K]) {
    setDraft((current) => ({ ...current, [key]: value }));
    setValidationError("");
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    try {
      const options = buildProbeOptions(targets, draft, probes.capabilities);
      setValidationError("");
      await probes.start(options);
    } catch (reason) {
      setValidationError(reason instanceof Error ? reason.message : "请检查检测设置。");
    }
  }

  const byteCap = Number(draft.maxMiB) * 1024 ** 2;
  const count = new Set(targets.map((target) => target.id)).size;

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent closeLabel="关闭" className="max-h-[85vh] w-[min(94vw,40rem)] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>节点检测</DialogTitle>
        </DialogHeader>
        <div className="space-y-5">
          <p className="text-sm leading-6 text-muted-foreground">
            检测由 NyaSub 服务器发起。Ping 测 ICMP 往返，TCPing 测节点端口连接；真实延迟和下载经过所选节点的代理连接，结果反映服务器到节点的线路。
          </p>
          <form onSubmit={submit} className="space-y-4">
            <div className="rounded-lg bg-muted/40 p-3 text-sm">
              <p className="font-medium">本次选择 {count} 个节点</p>
              <p className="mt-1 break-words text-xs text-muted-foreground">
                {targets
                  .slice(0, 6)
                  .map((target) => target.name)
                  .join("、")}
                {count > 6 ? ` 等 ${count} 个节点` : ""}
                {!count ? "请返回节点列表选择要检测的节点。" : ""}
              </p>
            </div>

            <fieldset disabled={locked} className="space-y-4">
              <legend className="mb-2 text-sm font-medium">检测项目</legend>
              <div className="grid gap-2 sm:grid-cols-2">
                {probeModes.map((mode) => {
                  const capability = probes.capabilities?.[mode];
                  return (
                    <label
                      key={mode}
                      className={`cursor-pointer rounded-lg border p-3 text-sm transition-colors ${
                        draft.modes.includes(mode)
                          ? "border-primary/50 bg-primary/5"
                          : "border-border"
                      }`}
                    >
                      <span className="flex items-center gap-2">
                        <Checkbox
                          checked={draft.modes.includes(mode)}
                          disabled={!capability?.available}
                          onChange={(event) =>
                            update(
                              "modes",
                              event.target.checked
                                ? [...draft.modes, mode]
                                : draft.modes.filter((value) => value !== mode)
                            )
                          }
                        />
                        <span className="font-medium">{modeLabels[mode]}</span>
                      </span>
                      {!capability?.available && (
                        <span className="mt-2 block text-xs leading-5 text-muted-foreground">
                          {capability?.reason ||
                            (probes.capabilities ? "服务器未启用此检测" : "正在读取服务器能力…")}
                        </span>
                      )}
                    </label>
                  );
                })}
              </div>

              {draft.modes.includes("latency") && (
                <FormField
                  label="延迟检测 URL"
                  hint="经节点请求此地址，测量代理 HTTP 响应延迟。建议使用返回 204 的轻量地址。"
                  required
                >
                  <Input
                    type="url"
                    required
                    value={draft.latencyURL}
                    onChange={(event) => update("latencyURL", event.target.value)}
                    spellCheck={false}
                    autoComplete="off"
                  />
                </FormField>
              )}

              {draft.modes.includes("download") && (
                <div className="space-y-3 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3.5">
                  <FormField
                    label="下载测试文件 URL"
                    hint="填写 HTTP(S) 文件地址；仅测量响应内容吞吐，不会保存文件。"
                    required
                  >
                    <Input
                      type="url"
                      required
                      value={draft.downloadURL}
                      onChange={(event) => update("downloadURL", event.target.value)}
                      placeholder="https://example.com/test-file.bin"
                      spellCheck={false}
                      autoComplete="off"
                    />
                  </FormField>
                  <div className="grid gap-3 sm:grid-cols-2">
                    <FormField label="每节点最长下载（秒）">
                      <RollingNumberInput
                        ariaLabel="每节点最长下载秒数"
                        min={1}
                        max={30}
                        suffix="s"
                        value={Number(draft.durationSeconds) || 5}
                        onValueChange={(val) => update("durationSeconds", String(val || 1))}
                      />
                    </FormField>
                    <FormField label="每节点下载上限（MiB）">
                      <RollingNumberInput
                        ariaLabel="每节点下载上限 MiB"
                        min={1}
                        max={256}
                        suffix="MiB"
                        value={Number(draft.maxMiB) || 20}
                        onValueChange={(val) => update("maxMiB", String(val || 1))}
                      />
                    </FormField>
                  </div>
                  <p className="text-xs leading-5 text-muted-foreground" data-testid="probe-traffic-budget">
                    下载测速消耗节点的上游流量。每节点响应正文限额 {formatProbeBytes(byteCap)}，
                    {count} 个节点正文合计最多 {formatProbeBytes(byteCap * count)}
                    ；达到时间或字节上限即停止，下载按节点依次执行。
                  </p>
                </div>
              )}

              <FormField label="连接 / 延迟超时（毫秒）">
                <RollingNumberInput
                  ariaLabel="连接或延迟超时毫秒数"
                  min={500}
                  max={30000}
                  step={500}
                  suffix="ms"
                  value={Number(draft.timeoutMS) || 5000}
                  onValueChange={(val) => update("timeoutMS", String(val || 500))}
                />
              </FormField>
            </fieldset>

            {probes.capabilitiesError && (
              <div role="alert" className="space-y-2 text-sm text-destructive">
                <p>{probes.capabilitiesError}</p>
                <Button type="button" variant="outline" size="sm" onClick={() => void probes.loadCapabilities()}>
                  重新读取检测能力
                </Button>
              </div>
            )}
            {(validationError || probes.error) && (
              <p role="alert" className="rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
                {validationError || probes.error}
              </p>
            )}
            {probes.restoring && (
              <p role="status" className="text-sm text-muted-foreground">
                正在恢复上次检测进度…
              </p>
            )}

            <div className="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="outline" onClick={onClose}>
                关闭面板
              </Button>
              {active ? (
                <Button
                  type="button"
                  variant="destructive"
                  disabled={probes.busy || probes.job?.status === "cancelling"}
                  onClick={() => void probes.cancel()}
                >
                  <Square className="h-4 w-4" />
                  {probes.job?.status === "cancelling" ? "正在取消…" : "取消检测"}
                </Button>
              ) : (
                <Button
                  type="submit"
                  disabled={locked || !count || !probes.capabilities}
                >
                  <Activity className="h-4 w-4" />
                  {probes.busy ? "正在提交…" : "开始检测"}
                </Button>
              )}
            </div>
          </form>

          {probes.job && (
            <section className="space-y-3 border-t border-border/80 pt-4" aria-label="检测结果">
              <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                <p role="status" className="flex items-center gap-2 font-medium">
                  {active && <LoaderCircle className="h-4 w-4 animate-spin text-primary" />}
                  {jobLabels[probes.job.status]} · {probes.job.completed} / {probes.job.total}
                </p>
                <span className="text-xs text-muted-foreground">
                  {new Date(probes.job.created_at).toLocaleString()}
                </span>
              </div>
              <ProgressBar
                ariaLabel="检测进度"
                value={probes.job.completed}
                max={Math.max(1, probes.job.total)}
              />
              {active && (
                <p className="text-xs leading-5 text-muted-foreground">
                  关闭面板后任务继续运行，可在节点页重新打开查看。取消检测会保留已完成结果。
                </p>
              )}
              <div className="space-y-2.5">
                {(probes.job.results ?? []).map((result) => (
                  <article key={result.node_id} className="rounded-lg border border-border/80 p-3">
                    <h3 className="mb-2 break-words text-sm font-medium">{result.name}</h3>
                    <ProbeResultSummary result={result} />
                  </article>
                ))}
              </div>
            </section>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
