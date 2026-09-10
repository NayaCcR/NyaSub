# 规则模板与公开规则来源

管理后台的规则模板页包含可直接创建新模板的预设。套用预设只填入编辑草稿；保存时创建独立模板，已有默认模板不会被替换。规则遵循从上到下首次命中的顺序，`MATCH` 应放在末尾。

## 在线目录与源码模板

当前机场默认规则、应用快照、均衡和极简模板已纳入 [rule-templates](../rule-templates/README.md)。当前机场模板保留 9,816 条规则与 11 个分组；公开文件不包含上游节点、密码或订阅链接。该目录同时发布可视化编辑使用的 JSON 与 SubConverter 使用的 INI。

部署后将 `https://你的域名/rules/catalog.json` 填到在线目录地址即可拉取。NyaSubConverter 随附同一目录，也能换成 NyaSub 站点或已发布的 GitHub Raw 目录。目录内含四个可编辑模板和 DustinWin Full、Lite、Light、Nano 等在线方案。新组织首次初始化使用随源码附带的机场默认模板；已保存模板独立存在，更新目录不会覆盖个人修改。

页面在线刷新读取已发布的版本，保留成功结果的浏览器缓存；NyaSub 导入为草稿，保存后成为自己的规则。DustinWin 外部 INI 由转换后端在线拉取，不会直接展开成可视化规则。规则后端需要访问 INI 和其引用的规则集，实际更新时机也受到后端缓存影响。生成命令、发布路径、来源许可证与空地区组兜底差异详见共享目录的 README。

## 应用精细分流快照

此预设采用 [blackmatrix7 的 Clash 规则目录](https://github.com/blackmatrix7/ios_rule_script/tree/master/rule/Clash) 中 OpenAI、Anthropic、Gemini、Telegram、YouTube、Netflix、SteamCN、Steam、GitHub 共 9 类规则，附加 NyaSub 策略名称后作为本地规则保存。原始来源、固定提交、文件更新时间与 SHA-256 位于 [快照数据](../web/src/lib/rules-data/app-routing-snapshot.json)。保留原始 `.list` 文件及许可证的目录是 [third_party/blackmatrix7](../third_party/blackmatrix7/README.md)。

首次附带的快照含 1,533 条应用规则，额外加上 12 条本地私网规则、`GEOIP,CN,DIRECT` 与最终匹配，共 1,547 条规则、14 个策略组。6 条 `IP-ASN` 规则因当前 SubConverter 模板桥不支持而未纳入，原文与原因均在快照的 `omitted` 字段内，模板卡片会提示这个差异。IP-ASN 命中的流量仍可能命中其他域名、IP 或最终策略。

私网规则置于最前；应用域名及进程规则先于应用 IP 段；各分类内部保留原顺序，SteamCN 优先于 Steam；最后使用国内 IP 直连与可选的最终策略。精细模板没有额外套用全量广告拦截或全量中国域名表。

动态节点来自当前分发配置允许的节点池，不含上游的节点地址或凭据。地区策略组依据节点名称识别地区；没有匹配节点时该地区组显示 `REJECT`。AI、媒体等应用组默认使用“节点选择”，可以在客户端再选择地区。进程规则是否生效取决于客户端及其进程识别设置。测速组每 600 秒使用配置中的测速 URL 检查候选节点。

快照是随 NyaSub 版本提供的数据，不会定时更新，也不会修改已保存的模板。首次下载发生于 2026-09-11（北京时间），但原始分类文件所标更新时间分布在 2024–2025 年；下载日期不等于规则维护日期。

维护者可以在仓库根目录手动运行以下命令，拉取上游当前提交并生成新快照：

```sh
node scripts/update-rule-presets.mjs
```

脚本只访问固定的公开 GitHub 项目与固定分类文件。它会同时更新前端离线快照、共享目录中的应用载荷与来源记录，再生成本项目的公开 JSON/INI 镜像；不读取数据库，也不发送订阅信息。更新后应检查规则差异、排除记录、来源日期与许可证，并执行 `node --test scripts/update-rule-presets.test.mjs` 核对离线与在线版本一致，再构建前端。NyaSubConverter 随附镜像另用共享目录的 `--mirror` 命令更新。指定 `--ref <40 位提交 SHA>` 可重新生成某个固定版本，具体命令见第三方来源目录的 README。原始规则数据保留上游 GPL-2.0 许可证及作者声明；生成的规则数据记录了 NyaSub 对策略和排序的调整。

## 两个内置起始模板

“均衡日用”提供少量国内常见域名、自动选择与手动选择；“极简分流”只保留私网、国内 IP 与最终策略。这两者是 NyaSub 编写的起始规则，不是上述上游项目的完整快照。`GEOIP` 的判断依赖客户端所加载的地理 IP 数据。

## 更完整的上游选择

| 项目 | 适合的需求 | 当前接入方式 |
| --- | --- | --- |
| [DustinWin/ruleset_geodata](https://github.com/DustinWin/ruleset_geodata/tree/main/rule_templates) | Full、Lite、Light、Nano 等现成模板；Full 包含流媒体、游戏与 AI 分组 | 上游提供 SubConverter `.ini`，可由转换服务作为外部配置读取；不是能直接导入的 Clash YAML |
| [blackmatrix7/ios_rule_script](https://github.com/blackmatrix7/ios_rule_script/tree/master/rule/Clash) | 按具体服务选取和补充规则 | 基础 `.list` 规则需附加策略；原始 `payload`/rule-provider YAML 需展开后导入 |
| [MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat) | 使用 mihomo 的 geodata、MRS 与规则集 | 客户端数据文件不能直接当作可编辑模板；当前编辑器不托管 MRS 或远程 rule-providers |

DustinWin 的 [Full_NoAds.ini 原文](https://github.com/DustinWin/ruleset_geodata/blob/main/rule_templates/DustinWin_Full_NoAds.ini) 包含完整外部分组与规则来源链接。如果选择由 SubConverter 管理此模板，可使用一个规则载荷为 `{}` 的独立规则模板，并在对应分发配置的转换参数中配置：

```json
{
  "config": "https://raw.githubusercontent.com/DustinWin/ruleset_geodata/main/rule_templates/DustinWin_Full_NoAds.ini"
}
```

转换服务需要能够访问外部配置及它引用的规则来源。此方式的规则由转换服务处理，不会变成 NyaSub 可视编辑器内的规则实体；不能与 `format: "clash"` 的本地可编辑模板同时设置 `config`。上述接入方式经 NyaSub 代码与上游格式核对，没有在真实转换服务上完成联网生成验证。
