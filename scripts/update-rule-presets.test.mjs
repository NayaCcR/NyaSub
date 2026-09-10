import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { dirname, resolve } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { runInNewContext } from "node:vm";
import { applicationMetadata, deriveApplicationSources } from "./application-rule-snapshot.mjs";
import { encodePayload } from "./build-rule-catalog.mjs";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const readJSON = async (path) => JSON.parse(await readFile(resolve(root, path), "utf8"));
async function sources() {
  const [snapshot, catalog, applicationPayload, minimalPayload] = await Promise.all([
    readJSON("web/src/lib/rules-data/app-routing-snapshot.json"), readJSON("rule-templates/catalog.source.json"),
    readJSON("rule-templates/payloads/applications-snapshot.json"), readJSON("rule-templates/payloads/minimal-starter.json"),
  ]);
  return { snapshot, previousSnapshot: structuredClone(snapshot), catalog, applicationPayload, minimalPayload };
}

test("snapshot refresh updates online rules and provenance together without changing other templates", async () => {
  const input = await sources();
  const original = structuredClone(input);
  input.snapshot.revision = "a".repeat(40);
  input.snapshot.retrieved_at = "2026-10-01T00:00:00Z";
  input.snapshot.categories[0].rules.push("IP-CIDR,192.0.2.0/24,🤖 AI 服务,no-resolve", "DOMAIN,new.example,🤖 AI 服务");
  input.snapshot.categories.forEach((category) => { category.source_updated_at = "2026-09-30"; });
  input.snapshot.categories[0].omitted.push({ rule: "IP-ASN,64512", reason: "unsupported" });
  const updated = deriveApplicationSources(input);
  const entry = updated.catalog.templates.find((item) => item.id === "applications-snapshot");
  assert.equal(updated.payload.rules.length, original.applicationPayload.rules.length + 2);
  assert.ok(updated.payload.rules.indexOf("DOMAIN,new.example,🤖 AI 服务") < updated.payload.rules.indexOf("IP-CIDR,192.0.2.0/24,🤖 AI 服务,no-resolve"));
  assert.deepEqual(updated.payload.rules.slice(-2), ["GEOIP,CN,DIRECT", "MATCH,🐟 漏网之鱼"]);
  assert.deepEqual(updated.payload.groups, original.applicationPayload.groups);
  assert.equal(entry.source.revision, input.snapshot.revision);
  assert.equal(entry.source.retrieved_at, input.snapshot.retrieved_at);
  assert.equal(updated.catalog.updated_at, input.snapshot.retrieved_at);
  const applicationCount = original.snapshot.categories.reduce((sum, category) => sum + category.rules.length, 0) + 2;
  const omittedCount = original.snapshot.categories.reduce((sum, category) => sum + category.omitted.length, 0) + 1;
  assert.ok(entry.description.includes(`${applicationCount} 条应用规则`));
  assert.ok(entry.warnings.some((warning) => warning.startsWith(`${omittedCount} 条 IP-ASN`)));
  assert.ok(entry.warnings.some((warning) => warning.includes("2026–2026")));
  assert.ok(entry.warnings.some((warning) => warning.startsWith("INI 的纯动态测速组")));
  assert.deepEqual(updated.catalog.templates.filter((item) => item.id !== entry.id), original.catalog.templates.filter((item) => item.id !== entry.id));
  assert.deepEqual(input.applicationPayload, original.applicationPayload);
  assert.deepEqual(input.catalog, original.catalog);
  assert.doesNotThrow(() => encodePayload(updated.payload));
});

test("checked-in online application payload and source agree with the actual frontend preset", async () => {
  const input = await sources();
  // Compile the actual frontend module, using the already installed workspace
  // TypeScript dependency. Only its local JSON import is executed in this test.
  const frontendFile = resolve(root, "web/src/lib/rule-presets.ts");
  const requireFromWeb = createRequire(resolve(root, "web/package.json"));
  const ts = requireFromWeb("typescript");
  const compiled = ts.transpileModule(await readFile(frontendFile, "utf8"), { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS, esModuleInterop: true } }).outputText;
  const context = { exports: {}, require: createRequire(frontendFile) };
  runInNewContext(compiled, context, { filename: frontendFile, timeout: 2000 });
  const presets = JSON.parse(JSON.stringify(context.exports.rulePresets));
  const frontend = presets.find((preset) => preset.id === "applications-snapshot");
  const updated = deriveApplicationSources(input);
  const source = input.catalog.templates.find((item) => item.id === frontend.id);
  assert.deepEqual(frontend.payload, input.applicationPayload);
  assert.deepEqual(updated.payload, frontend.payload);
  assert.deepEqual(frontend.source, source.source);
  assert.equal(source.source.revision, input.snapshot.revision);
  assert.equal(source.source.retrieved_at, input.snapshot.retrieved_at);
  assert.equal(source.description, frontend.description);
  assert.deepEqual(applicationMetadata(input.snapshot), { description: frontend.description, warnings: frontend.warnings, source: frontend.source });
  for (const warning of frontend.warnings) assert.ok(source.warnings.includes(warning));
  for (const prefix of ["rule-templates", "web/public/rules"]) {
    const published = await readJSON(`${prefix}/catalog.json`);
    assert.deepEqual(published.templates.find((item) => item.id === frontend.id).source, frontend.source);
    assert.deepEqual(await readJSON(`${prefix}/payloads/applications-snapshot.json`), frontend.payload);
  }
});

test("changed starter boundaries fail before a maintainer update can silently reorder rules", async () => {
  const input = await sources();
  input.minimalPayload.rules.reverse();
  assert.throws(() => deriveApplicationSources(input), /review the adapter/);
});
