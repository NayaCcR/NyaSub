# 共享规则目录

此目录是 NyaSub 与 NyaSubConverter 共用的规则发布源。`catalog.source.json` 保存卡片说明、来源和在线入口；`payloads/*.json` 保存经过清理的可编辑规则；`catalog.json`、`configs/*.ini` 及公开镜像由构建脚本生成。数据库中的个人模板独立保存，刷新公开目录不会改写它们。

| ID | 规则数 | 策略组数 | 来源 |
| --- | ---: | ---: | --- |
| `airport-default` | 9,816 | 11 | 当前已导入机场默认模板的完整规则载荷 |
| `applications-snapshot` | 1,547 | 14 | blackmatrix7 的九类应用规则，加 NyaSub 私网与最终策略 |
| `balanced-starter` | 23 | 4 | NyaSub 均衡起始模板 |
| `minimal-starter` | 14 | 1 | NyaSub 极简起始模板 |

`airport-default` 与当前数据库默认规则载荷核对一致；仅保留 `format`、有序 `rules` 和动态策略 `groups`。原订阅中的 46 个节点、服务器地址、密码、订阅链接、DNS、端口及控制器配置没有加入此目录。固定节点引用已经转换成全部节点或地区候选；原来的静态候选与插入位置保持不变。原文件没有提供公开许可证信息，来源记录为用户提供的机场规则快照。

应用快照固定在 blackmatrix7 提交 `4112f8e7b3a9f23c9ccf381beaa5931a36df3781`；保留上游 GPL-2.0 许可证、原始规则以及省略的六条 `IP-ASN` 记录。可下载的对应来源在 `sources/blackmatrix7/`，许可证在该目录的 `LICENSE` 与 `licenses/`。应用规则并未宣称是上游无损全集，来源更新时间与维护说明见 [原始来源说明](sources/blackmatrix7/README.md)。NyaSub 自写起始规则随项目 GPL-3.0 许可证提供。

## 生成、验证与发布

从 NyaSub 根目录执行：

```sh
node scripts/build-rule-catalog.mjs
node scripts/build-rule-catalog.mjs --check
node --test scripts/build-rule-catalog.test.mjs
```

脚本只读版本库中的模板和规则来源，不访问网络、数据库或订阅配置。生成结果包括本目录中的公开文件和 `web/public/rules/`。`--check` 仅比对，不写文件；文件内容与日期来自已保存的源文件，因此重复生成不会制造时间戳差异。

给 NyaSubConverter 更新同一份发布目录：

```sh
node scripts/build-rule-catalog.mjs --mirror ../NyaSubConverter/public/rules
```

维护者更新应用快照时执行：

```sh
node scripts/update-rule-presets.mjs
node --test scripts/update-rule-presets.test.mjs
node scripts/build-rule-catalog.mjs --check
```

更新命令只从固定的 blackmatrix7 公开分类下载；可传 `--ref <40 位提交 SHA>` 固定来源提交。所有下载与许可证检查成功、生成载荷通过转换格式校验后，它会一起更新前端离线快照、原始规则及排除记录、`payloads/applications-snapshot.json`、`catalog.source.json` 的来源与说明，再生成本项目 JSON/INI 和前端公开镜像。应用分组与私网前缀来自已审查的源码模板；应用规则保留分类先后和域名/进程优先于 IP 的现有顺序。测试同时对照实际前端预设与公开载荷、来源提交，防止两个入口出现版本分叉。

检查完整差异、排除记录、上游更新时间与许可证后，再构建发布；更新 NyaSubConverter 的内置镜像仍使用上面的 `--mirror` 命令。不要单独编辑生成后的 INI。机场模板、其他模板和数据库中的个人规则不会被快照更新命令修改；发布的目录也不会自动覆盖已保存的个人模板。

Go 程序把本目录的公开资产嵌入二进制，并通过 `/rules/` 提供读取，附带允许跨站读取的 CORS 响应。只在新组织首次初始化时建立机场默认模板；现有安装的默认模板、个人修改和已删除模板不会在启动时被覆盖或恢复。前端发布镜像让静态部署的 NyaSubConverter 同样可用。

目录地址为 `https://你的公开域名/rules/catalog.json`。模板中 `config_url` 和 `payload_url` 使用相对目录的路径，换域名、路径前缀或 GitHub Raw 镜像时仍可解析。用于 `config` 的 INI 必须能被所选转换后端访问；仅浏览器能访问的 localhost 或内网地址不能交给公网转换后端。GitHub Raw 发布可直接指向仓库中本目录的 `catalog.json`，但必须先把对应文件发布到所选分支。

公开目录提供版本随附的规则，不包含管理员数据库中的私人模板。在线刷新取得部署站点当前发布的目录；NyaSub 导入可编辑 JSON 后得到独立草稿，保存才成为自己的模板。若要发布个人修改，应明确将清理后的载荷整理到此目录并重新构建，而不是公开数据库。

## 外部方案与 INI 兼容性

目录还包含已经核对过的 DustinWin Full、Lite、Light、Nano 入口，并提供 Full/Lite 的 NoAds 版本。它们链接到 [上游规则模板](https://github.com/DustinWin/ruleset_geodata/tree/main/rule_templates)，不复制上游 INI 内容。转换后端在线读取 INI 及其引用的规则集，更新时机受该后端的配置缓存与规则缓存影响。Full/Lite 含广告组 `PASS`，需要支持此策略的客户端；NoAds 是不附带广告拦截，并非增强拦截。上游项目保留 GPL-3.0 许可证。

NyaSub 的四份 INI 采用 [SubConverter 官方外部配置格式](https://github.com/tindy2013/subconverter/blob/master/README-cn.md#外部配置)。基础规则逐行转换，`MATCH` 表示为 `FINAL`，`no-resolve` 与原规则顺序保持一致。较大的机场和应用模板只合并连续且策略相同的规则，使用后端支持的 `data:text/plain;base64` 内嵌规则集，避免超过官方默认的 64 个规则集限制；不会将不同位置的同策略规则移到一起。数据仍完整包含在 INI 中，不增加额外规则下载。数据 URL 后显式保留间隔字段，匹配 [官方 INI 解析器](https://github.com/tindy2013/subconverter/blob/master/src/config/binding.h) 的最后一个逗号规则；URL 安全 Base64 与 [官方数据 URL 解码](https://github.com/tindy2013/subconverter/blob/master/src/handler/webget.cpp) 一致。测试会逐条解码比对所有原始规则。

全部节点使用 `.*`，地区节点使用名称正则；静态候选使用 `[]` 引用，并保留动态候选的插入位置。测速 URL、间隔和容差随原策略组输出。地区匹配取决于转换后的节点名称；多地区标签、用户重命名或没有地区标记的节点应在转换结果中检查。

官方 SubConverter 对空策略组会加入 `DIRECT`，见 [生成实现](https://github.com/tindy2013/subconverter/blob/master/src/generator/config/subexport.cpp)。为避免没有候选时悄悄直连，NyaSub INI 为原本没有静态候选的动态组永久追加 `REJECT`，包括自动测速组；该差异在卡片中说明。已有静态候选的机场分组保留原兜底，应用地区组保留 `REJECT`。DustinWin 上游 INI 没有做这一适配，空地区组可能由后端补入 `DIRECT`。

本地 INI 面向 Clash / Mihomo 输出。转换为其他目标时，进程规则、策略类型、代理协议或个别客户端策略可能不受支持；这些文件没有替后端增加 VLESS、Hysteria2 等协议支持。必须选择支持实际节点协议的转换后端。在线目录刷新成功也不代表转换后端已成功下载所有上游规则。

[MetaCubeX/meta-rules-dat](https://github.com/MetaCubeX/meta-rules-dat) 提供 geodata / MRS 数据，不是 SubConverter INI，因此没有冒充模板加入可选目录。当前可视化编辑器仍使用展开后的基础规则；远程 `rule-providers` 和 MRS 需要另行配置支持。
