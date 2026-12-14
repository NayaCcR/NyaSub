import assert from "node:assert/strict";
import test from "node:test";
import { buildProbeOptions, defaultProbeDraft, formatProbeBytes, formatProbeSpeed, isProbeActive, measurementText, toggleProbeTargets, type ProbeCapabilities, type ProbeDraft, type ProbeJob } from "./probe-model";

const capabilities: ProbeCapabilities = { ping: { available: true }, tcping: { available: true }, latency: { available: true }, download: { available: true } };
const target = [{ id: "one", name: "Example" }];
const draft = (): ProbeDraft => ({ ...defaultProbeDraft, modes: [...defaultProbeDraft.modes] });

test("selection keeps other pages, deduplicates and rejects over-limit batches atomically", () => {
  const existing = new Map([["other-page", "Other page"]]);
  const withPage = toggleProbeTargets(existing, target, true);
  assert.equal(existing.size, 1);
  assert.deepEqual([...withPage.keys()], ["other-page", "one"]);
  assert.equal(toggleProbeTargets(withPage, target, true).size, 2);
  assert.deepEqual([...toggleProbeTargets(withPage, target, false).keys()], ["other-page"]);
  assert.throws(() => toggleProbeTargets(existing, Array.from({ length: 100 }, (_, id) => ({ id: String(id), name: String(id) })), true), /最多选择 100/);
  assert.deepEqual([...existing], [["other-page", "Other page"]]);
});

test("ordinary checks exclude unused download settings and unavailable modes cannot submit", () => {
  assert.deepEqual(buildProbeOptions([...target, ...target], draft(), capabilities), { node_ids: ["one"], modes: ["ping", "tcping"], timeout_ms: 5000 });
  assert.throws(() => buildProbeOptions(target, draft(), null), /尚未取得检测能力/);
  assert.throws(() => buildProbeOptions(target, draft(), { ...capabilities, ping: { available: false, reason: "ICMP disabled" } }), /ICMP disabled/);
  assert.throws(() => buildProbeOptions(target, { ...draft(), modes: [] }, capabilities), /至少选择/);
});

test("download requires explicit URL and obeys duration, byte and connection limits", () => {
  const options: ProbeDraft = { ...draft(), modes: ["latency", "download"] };
  assert.throws(() => buildProbeOptions(target, options, capabilities), /自己的测试文件 URL/);
  options.downloadURL = "https://files.example/test.bin";
  const request = buildProbeOptions(target, options, capabilities);
  assert.equal(request.max_bytes, 64 * 1024 * 1024);
  assert.equal(request.duration_seconds, 10);
  assert.equal(request.latency_url, "https://www.gstatic.com/generate_204");
  assert.equal(request.download_url, options.downloadURL);
  for (const downloadURL of ["file:///tmp/test", "https://name:secret@example.test/file", "https://example.test/file#fragment"]) assert.throws(() => buildProbeOptions(target, { ...options, downloadURL }, capabilities), /下载 URL/);
  for (const maxMiB of ["0", "257", "1.5", ""]) assert.throws(() => buildProbeOptions(target, { ...options, maxMiB }, capabilities), /下载上限/);
  assert.throws(() => buildProbeOptions(target, { ...options, durationSeconds: "31" }, capabilities), /最长下载时间/);
  assert.throws(() => buildProbeOptions(target, { ...options, timeoutMS: "0" }, capabilities), /超时时间/);
});

test("speed units distinguish binary MiB/s from decimal Mbps and retain zero", () => {
  assert.equal(formatProbeSpeed(1024 * 1024), "1.00 MiB/s · 8.39 Mbps");
  assert.equal(formatProbeSpeed(0), "0.00 MiB/s · 0.00 Mbps");
  assert.equal(formatProbeSpeed(undefined), "—");
  assert.equal(formatProbeSpeed(Number.NaN), "—");
  assert.equal(formatProbeBytes(64 * 1024 ** 2 * 100), "6.25 GiB");
  assert.equal(measurementText({ mode: "tcping", status: "error", error: "connection refused", checked_at: "" }), "失败：connection refused");
  assert.equal(measurementText({ mode: "ping", status: "success", latency_ms: 0, checked_at: "" }), "0.0 ms");
});

test("cancelling jobs remain active until workers have finished", () => {
  for (const status of ["queued", "running", "cancelling"]) assert.equal(isProbeActive({ status } as ProbeJob), true);
  for (const status of ["completed", "cancelled"]) assert.equal(isProbeActive({ status } as ProbeJob), false);
  assert.equal(isProbeActive(null), false);
});
