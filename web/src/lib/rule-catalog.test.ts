import assert from "node:assert/strict";
import { test } from "node:test";
import { cacheRuleCatalog, fetchCatalogPayload, fetchRuleCatalog, normalizeCatalogURL, parseCatalogPayload, parseRuleCatalog, readCachedCatalog } from "./rule-catalog";

const fixture = () => ({ version: 1, updated_at: "2026-09-11T10:00:00Z", templates: [{ id: "minimal", name: "Minimal", description: "An editable starter", config_url: "./minimal.ini", payload_url: "./minimal.json", rule_count: 1, group_count: 1 }] });
const payload = () => ({ format: "clash", rules: ["MATCH,Proxy"], groups: [{ name: "Proxy", type: "select", proxies: ["DIRECT"], include_all_nodes: true, nodes_position: 0 }] });
const storage = () => {
  const values = new Map<string, string>();
  return { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
};

test("catalogs resolve relative paths and reject credential-bearing or executable URLs", () => {
  const catalog = parseRuleCatalog(fixture(), "https://rules.example/releases/catalog.json");
  assert.equal(catalog.templates[0].config_url, "https://rules.example/releases/minimal.ini");
  assert.equal(normalizeCatalogURL("/rules/catalog.json#test", "https://app.example/admin/rules"), "https://app.example/rules/catalog.json");
  for (const value of ["javascript:alert(1)", "data:application/json,{}", "https://user:password@rules.example/catalog.json"]) assert.throws(() => normalizeCatalogURL(value, "https://app.example"));
  assert.throws(() => parseRuleCatalog({ ...fixture(), templates: [...fixture().templates, ...fixture().templates] }, "https://rules.example"), /ID/);
  const malicious = fixture();
  malicious.templates[0].config_url = "javascript:alert(1)";
  assert.throws(() => parseRuleCatalog(malicious, "https://rules.example"), /HTTP/);
});

test("editable imports retain routing order and exclude unrelated source settings", () => {
  const candidate = { ...payload(), proxies: [{ name: "secret-node", password: "must-not-import" }], "external-controller": "localhost:9090", provenance: { forged: true } };
  assert.deepEqual(parseCatalogPayload(candidate), payload());
  assert.throws(() => parseCatalogPayload({ ...payload(), rules: ["MATCH,missing-group"] }), /不存在/);
  assert.throws(() => parseCatalogPayload({ ...payload(), groups: [{ name: "Proxy", type: "select", proxies: ["secret-node"] }] }), /不存在/);
  assert.throws(() => parseCatalogPayload({ ...payload(), groups: [{ ...payload().groups[0], filter: "US" }] }), /尚未支持/);
  assert.throws(() => parseCatalogPayload({ ...payload(), groups: [{ name: "Proxy", type: "url-test", proxies: ["DIRECT"], url: "/relative-health-check", interval: 600 }] }), /HTTP/);
});

test("successful catalogs are cached per URL and unavailable storage is nonfatal", () => {
  const memory = storage();
  const first = { url: "https://one.example/catalog.json", fetched_at: "2026-09-11T10:10:00Z", catalog: parseRuleCatalog(fixture(), "https://one.example/catalog.json") };
  assert.equal(cacheRuleCatalog(first, memory), true);
  assert.deepEqual(readCachedCatalog(first.url, memory), first);
  assert.equal(readCachedCatalog("https://two.example/catalog.json", memory), null);
  for (let index = 0; index < 6; index++) cacheRuleCatalog({ ...first, url: `https://catalog${index}.example/catalog.json` }, memory);
  assert.equal(readCachedCatalog(first.url, memory), null);
  assert.equal(cacheRuleCatalog(first, { ...memory, setItem: () => { throw new Error("storage full"); } }), false);
  assert.equal(readCachedCatalog(first.url, { ...memory, getItem: () => "invalid cache" }), null);
});

test("online fetches omit credentials and resolve assets against the redirect destination", async () => {
  const original = globalThis.fetch;
  const calls: { url: string; options?: RequestInit }[] = [];
  globalThis.fetch = async (input, options) => {
    calls.push({ url: String(input), options });
    const response = Response.json(fixture());
    Object.defineProperty(response, "url", { value: "https://cdn.example/v2/catalog.json" });
    return response;
  };
  try {
    const snapshot = await fetchRuleCatalog("https://rules.example/catalog.json");
    assert.equal(snapshot.url, "https://rules.example/catalog.json");
    assert.equal(snapshot.catalog.templates[0].payload_url, "https://cdn.example/v2/minimal.json");
    assert.equal(calls[0].options?.credentials, "omit");
    assert.equal(calls[0].options?.referrerPolicy, "no-referrer");
    assert.equal(calls[0].options?.cache, "no-store");
    assert.equal(calls[0].options?.body, undefined);
  } finally { globalThis.fetch = original; }
});

test("failed refresh leaves the last valid cache available", async () => {
  const original = globalThis.fetch;
  const memory = storage();
  const url = "https://rules.example/catalog.json";
  globalThis.fetch = async () => Response.json(fixture());
  try {
    const good = await fetchRuleCatalog(url);
    cacheRuleCatalog(good, memory);
    globalThis.fetch = async () => new Response("down", { status: 503 });
    await assert.rejects(fetchRuleCatalog(url), /503/);
    assert.deepEqual(readCachedCatalog(url, memory), good);
    globalThis.fetch = async () => new Response("<html>not a catalog</html>");
    await assert.rejects(fetchRuleCatalog(url), /JSON/);
    assert.deepEqual(readCachedCatalog(url, memory), good);
  } finally { globalThis.fetch = original; }
});

test("payload downloads reject mismatched counts and bound streamed file size", async () => {
  const original = globalThis.fetch;
  const entry = parseRuleCatalog(fixture(), "https://rules.example/catalog.json").templates[0];
  globalThis.fetch = async () => Response.json(payload());
  try {
    assert.deepEqual(await fetchCatalogPayload(entry), payload());
    await assert.rejects(fetchCatalogPayload({ ...entry, rule_count: 2 }), /数量不一致/);
    let cancelled = false;
    globalThis.fetch = async () => new Response(new ReadableStream({ pull(controller) { controller.enqueue(new Uint8Array(1024 * 1024 + 1)); }, cancel() { cancelled = true; } }));
    await assert.rejects(fetchRuleCatalog("https://rules.example/catalog.json"), /大小限制/);
    assert.equal(cancelled, true);
    globalThis.fetch = async () => new Response("{}", { headers: { "content-length": String(5 * 1024 * 1024) } });
    await assert.rejects(fetchCatalogPayload(entry), /大小限制/);
  } finally { globalThis.fetch = original; }
});
