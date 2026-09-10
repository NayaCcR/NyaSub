import assert from "node:assert/strict";
import test from "node:test";
import { countGroupReferences, insertRules, keepMatchesLast, moveRule, parseRule, readBulkRules, renameGroup, replaceRulePolicy, routingWarnings, validateRoutingDraft } from "./routing-model";

test("nested logical rules retain exact condition text when a group is renamed", () => {
  const raw = "AND,((DOMAIN-SUFFIX,example.com),(NOT,((DST-PORT,443)))),  视频组 ,no-resolve";
  const rule = parseRule(raw);
  assert.equal(rule.valid, true);
  assert.equal(rule.structured, false);
  assert.equal(rule.policy, "视频组");
  assert.equal(replaceRulePolicy(raw, "视频组", "流媒体"), "AND,((DOMAIN-SUFFIX,example.com),(NOT,((DST-PORT,443)))),  流媒体 ,no-resolve");
  assert.equal(replaceRulePolicy("DOMAIN-SUFFIX,视频组.example,DIRECT", "视频组", "流媒体"), "DOMAIN-SUFFIX,视频组.example,DIRECT");
});

test("renaming updates all policy references while preserving extension fields", () => {
  const value = { format: "clash", custom: { enable: true }, rules: ["DOMAIN,a.example,国外", "MATCH,国外"], groups: [{ name: "国外", type: "select", proxies: ["DIRECT"], extra: { strategy: "keep" } }, { name: "视频", type: "select", proxies: ["国外", "REJECT"] }] };
  const next = renameGroup(value, "国外", "代理");
  assert.deepEqual(next, { format: "clash", custom: { enable: true }, rules: ["DOMAIN,a.example,代理", "MATCH,代理"], groups: [{ name: "代理", type: "select", proxies: ["DIRECT"], extra: { strategy: "keep" } }, { name: "视频", type: "select", proxies: ["代理", "REJECT"] }] });
  assert.equal(value.groups[0].name, "国外");
  assert.deepEqual(countGroupReferences(next, "代理"), { rules: 2, groups: 1 });
});

test("bulk paste accepts YAML list syntax without reordering or losing duplicates", () => {
  assert.deepEqual(readBulkRules("rules:\n  # custom\n  - DOMAIN,a.example,DIRECT\n  - 'DOMAIN-SUFFIX,b.example,REJECT'\n  - \"MATCH,DIRECT\"\n"), ["DOMAIN,a.example,DIRECT", "DOMAIN-SUFFIX,b.example,REJECT", "MATCH,DIRECT"]);
  const rules = ["DOMAIN,a.example,DIRECT", "MATCH,DIRECT"];
  assert.deepEqual(insertRules(rules, ["DOMAIN,b.example,REJECT", "DOMAIN,b.example,REJECT"], false), ["DOMAIN,a.example,DIRECT", "DOMAIN,b.example,REJECT", "DOMAIN,b.example,REJECT", "MATCH,DIRECT"]);
  assert.throws(() => insertRules(rules, ["MATCH,REJECT"], true), /MATCH/);
});

test("ordering operations never move a regular rule behind MATCH", () => {
  const rules = ["DOMAIN,a.example,DIRECT", "DOMAIN,b.example,REJECT", "MATCH,DIRECT"];
  assert.deepEqual(moveRule(rules, 0, 99), [rules[1], rules[0], rules[2]]);
  assert.deepEqual(moveRule(rules, 2, 0), rules);
  assert.deepEqual(keepMatchesLast([rules[2], rules[0], rules[1]]), rules);
  assert.deepEqual(rules, ["DOMAIN,a.example,DIRECT", "DOMAIN,b.example,REJECT", "MATCH,DIRECT"]);
});

test("large imports append before the final MATCH without changing preceding rules", () => {
  const rules = [...Array.from({ length: 9815 }, (_, index) => `DOMAIN,host${index}.example,DIRECT`), "MATCH,DIRECT"];
  const next = insertRules(rules, ["DOMAIN,new.example,REJECT"], false);
  assert.equal(next.length, 9817);
  assert.deepEqual(next.slice(0, 9815), rules.slice(0, 9815));
  assert.deepEqual(next.slice(-2), ["DOMAIN,new.example,REJECT", "MATCH,DIRECT"]);
});

test("validation detects references and cycles while allowing shared non-cyclic groups", () => {
  const shared = { format: "clash", rules: ["MATCH,A"], groups: [{ name: "A", type: "select", proxies: ["B", "C"] }, { name: "B", type: "select", proxies: ["C"] }, { name: "C", type: "select", proxies: ["DIRECT"] }] };
  assert.deepEqual(validateRoutingDraft(shared), []);
  assert.ok(validateRoutingDraft({ ...shared, rules: ["MATCH,不存在"] }).some((error) => error.includes("不存在")));
  assert.ok(validateRoutingDraft({ ...shared, groups: [...shared.groups.slice(0, 2), { name: "C", type: "select", proxies: ["A"] }] }).some((error) => error.includes("循环")));
  assert.ok(validateRoutingDraft({ ...shared, rules: ["MATCH,A", "MATCH,B"] }).some((error) => error.includes("多余")));
});

test("malformed advanced JSON is reported without crashing or discarding the original", () => {
  const malformed = { format: "clash", rules: ["MATCH,"], groups: [{ name: "A", type: "select", proxies: 7, regions: "HK" }] };
  assert.doesNotThrow(() => validateRoutingDraft(malformed));
  assert.ok(validateRoutingDraft(malformed).length >= 3);
  assert.equal(malformed.groups[0].proxies, 7);
  assert.equal(parseRule("AND,((DOMAIN,a),DIRECT").valid, false);
});

test("advanced but valid rules are preserved and explain SubConverter compatibility", () => {
  const value = { format: "clash", groups: [], rules: ["GEOSITE,cn,DIRECT", "IP-ASN,13335,DIRECT,no-resolve", "MATCH,DIRECT"] };
  assert.deepEqual(validateRoutingDraft(value), []);
  assert.ok(routingWarnings(value).some((warning) => warning.includes("GEOSITE") && warning.includes("SubConverter")));
  assert.equal(parseRule(value.rules[0]).structured, true);
});
