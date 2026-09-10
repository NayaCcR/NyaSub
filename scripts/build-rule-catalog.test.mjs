import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import test from "node:test";
import { buildCatalog, encodePayload, packRuleLines, regionPattern, root } from "./build-rule-catalog.mjs";

// Follow the documented/official first-comma policy + last-comma interval shape,
// then restore policies as SubConverter's transformRuleToCommon does for Clash.
function unpackRules(ini) {
  return ini.split("\n").filter((line) => line.startsWith("ruleset=")).flatMap((line) => {
    const text = line.slice("ruleset=".length);
    const firstComma = text.indexOf(",");
    const policy = text.slice(0, firstComma);
    const urlWithInterval = text.slice(firstComma + 1);
    let rules;
    if (urlWithInterval.startsWith("[]")) rules = [urlWithInterval.slice(2)];
    else {
      assert.ok(urlWithInterval.endsWith(",86400"));
      const url = urlWithInterval.slice(0, urlWithInterval.lastIndexOf(","));
      assert.ok(url.startsWith("data:text/plain;base64,"));
      const data = url.slice(url.indexOf(",") + 1);
      assert.match(data, /^[A-Za-z0-9_-]+$/);
      rules = Buffer.from(data, "base64url").toString("utf8").trimEnd().split("\n");
    }
    return rules.map((rule) => {
      const [type, value, flag] = rule.split(",");
      if (type === "FINAL") return `MATCH,${policy}`;
      return `${type},${value},${policy}${flag ? `,${flag}` : ""}`;
    });
  });
}

const fixture = () => ({
  format: "clash",
  groups: [
    { name: "Main", type: "select", proxies: ["Region", "DIRECT"], include_all_nodes: true, nodes_position: 1 },
    { name: "Region", type: "select", proxies: ["REJECT"], regions: ["HK", "TW"], nodes_position: 0 },
    { name: "Auto", type: "url-test", proxies: [], include_all_nodes: true, url: "https://www.gstatic.com/generate_204", interval: 600, tolerance: 50 },
  ],
  rules: ["DOMAIN,example.com,Region", "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve", "MATCH,Main"],
});

test("INI keeps static ordering, dynamic insertion and final/no-resolve rule semantics", () => {
  const ini = encodePayload(fixture());
  assert.ok(ini.includes("custom_proxy_group=Main`select`[]Region`.*`[]DIRECT\n"));
  assert.ok(ini.includes("custom_proxy_group=Auto`url-test`.*`[]REJECT`https://www.gstatic.com/generate_204`600,,50\n"));
  assert.deepEqual(ini.split("\n").filter((line) => line.startsWith("ruleset=")), [
    "ruleset=Region,[]DOMAIN,example.com",
    "ruleset=DIRECT,[]IP-CIDR,192.168.0.0/16,no-resolve",
    "ruleset=Main,[]FINAL",
  ]);
  const region = ini.split("\n").find((line) => line.startsWith("custom_proxy_group=Region"));
  assert.ok(region.endsWith("`[]REJECT"));
  assert.ok(!region.includes("`.*"));
});

test("region names match names, flags and standalone ISO codes, not unrelated words", () => {
  // PCRE's (?i) has the same case-insensitive behavior for these representative
  // labels as JavaScript's iu flags; production SubConverter uses PCRE.
  const hk = new RegExp(regionPattern(["HK"]).replace(/^\(\?i\)/, ""), "iu");
  for (const name of ["🇭🇰 01", "Hong Kong 01", "hk-01", "香港 01"]) assert.ok(hk.test(name), name);
  for (const name of ["HK01", "深圳HK", "Tokyo", "shk-name"]) assert.ok(!hk.test(name), name);
  const indian = new RegExp(regionPattern(["IN"]).replace(/^\(\?i\)/, ""), "iu");
  assert.ok(indian.test("IN_01"));
  assert.ok(indian.test("Mumbai 01"));
  assert.ok(!indian.test("Finland"));
});

test("public generator rejects node details, injection, unknown references and cycles", () => {
  const secret = fixture();
  secret.proxies = [{ name: "secret", password: "example" }];
  assert.throws(() => encodePayload(secret), /unsupported field proxies/);
  const node = fixture();
  node.groups[0].proxies.push("individual-node-name");
  assert.throws(() => encodePayload(node), /individual nodes must not be published/);
  const injection = fixture();
  injection.rules[0] = "DOMAIN,{{ local.secret }},Region";
  assert.throws(() => encodePayload(injection), /template expressions/);
  const cycle = fixture();
  cycle.groups[1].proxies.push("Main");
  assert.throws(() => encodePayload(cycle), /Group cycle/);
  const unreachable = fixture();
  unreachable.rules.reverse();
  assert.throws(() => encodePayload(unreachable), /Final rule must be last/);
});

test("large rulesets compact adjacent policies without changing order or merging later runs", () => {
  const lines = [...Array.from({ length: 65 }, (_, index) => `ruleset=First,[]DOMAIN,example${index}.com`),
    "ruleset=Second,[]IP-CIDR,10.0.0.0/8,no-resolve", "ruleset=First,[]DOMAIN,late.example", "ruleset=First,[]FINAL"];
  const packed = packRuleLines(lines);
  assert.equal(packed.length, 4);
  assert.deepEqual(unpackRules(packed.join("\n")), unpackRules(lines.join("\n")));
  assert.throws(() => packRuleLines(Array.from({ length: 65 }, (_, index) => `ruleset=${index % 2 ? "A" : "B"},[]DOMAIN,example${index}.com`)), /above the official backend's default 64/);
});

test("published payloads preserve the imported default and snapshot counts", async () => {
  const catalog = JSON.parse(await readFile(resolve(root, "rule-templates/catalog.json"), "utf8"));
  const snapshot = JSON.parse(await readFile(resolve(root, "web/src/lib/rules-data/app-routing-snapshot.json"), "utf8"));
  const minimal = JSON.parse(await readFile(resolve(root, "rule-templates/payloads/minimal-starter.json"), "utf8"));
  const applicationRules = snapshot.categories.reduce((total, category) => total + category.rules.length, 0) + minimal.rules.length;
  const expected = { "airport-default": [9816, 11], "applications-snapshot": [applicationRules, 14], "balanced-starter": [23, 4], "minimal-starter": [14, 1] };
  for (const item of catalog.templates.filter((item) => item.payload_url)) {
    const payload = JSON.parse(await readFile(resolve(root, "rule-templates", item.payload_url), "utf8"));
    assert.deepEqual([payload.rules.length, payload.groups.length], expected[item.id]);
    assert.deepEqual([item.rule_count, item.group_count], expected[item.id]);
    const ini = await readFile(resolve(root, "rule-templates", item.config_url), "utf8");
    assert.equal(ini, encodePayload(payload));
    assert.ok(ini.split("\n").filter((line) => line.startsWith("ruleset=")).length <= 64);
    assert.deepEqual(unpackRules(ini), payload.rules);
  }
  assert.ok(catalog.templates.filter((item) => !item.payload_url).every((item) => item.config_url.startsWith("https://raw.githubusercontent.com/DustinWin/ruleset_geodata/main/rule_templates/")));
});

test("source catalog and published mirrors are deterministic and current", async () => {
  const result = await buildCatalog({ check: true });
  assert.equal(result.templates, 10);
  assert.equal(result.editable, 4);
});
