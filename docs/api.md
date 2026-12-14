# API 指南

API 基础路径为 `/api/v1`，完整契约见 [`../api/openapi.yaml`](../api/openapi.yaml)。成功响应使用 `{ "data": ... }`，错误使用 Problem JSON。

## 公开规则文件

`GET /rules/catalog.json` 返回版本为 1 的静态规则目录，条目包含 `id`、名称、说明、`config_url`，可编辑的模板另含 `payload_url`。相对链接以目录最终 URL 解析。这些文件直接返回 JSON / INI 正文，不使用 API 的 `data` 包装；允许匿名 GET / HEAD 和跨域读取，支持 ETag 条件请求。

`/rules/payloads/{id}.json` 供规则编辑器拉取，`/rules/configs/{id}.ini` 供 SubConverter 的 `config` 参数使用。只公开编译时嵌入的源码模板与许可证，不公开数据库中的个人模板或节点。目录格式与维护方式见 [`../rule-templates/README.md`](../rule-templates/README.md)。

## 认证

`POST /auth/login` 设置 Session Cookie。浏览器修改请求必须携带 CSRF Cookie 对应的 `X-CSRF-Token`。

## 用户 API

```text
GET  /dashboard
GET  /nodes
GET  /me/profiles
GET  /me/subscriptions
POST /me/subscription/profile/{id}
POST /me/subscription/profile/{id}/rotate
POST /me/sources/{id}/refresh
```

`GET /nodes` 只返回用户已授权且启用的节点摘要，不返回节点密码、UUID、来源 URL 或其他连接凭据。支持 `search`、`source_id`、`group`、`protocol`、`region`、`tag`、`limit` 和 `offset` 查询参数。

## 管理 API

```text
GET/POST                 /admin/sources
PATCH/DELETE             /admin/sources/{id}
POST                     /admin/sources/{id}/sync
GET/POST                 /admin/nodes
GET/PATCH/DELETE         /admin/nodes/{id}
DELETE                   /admin/nodes/{id}/override
PUT                      /admin/nodes/{id}/tags
GET                      /admin/node-groups
GET                      /admin/node-tags
GET                      /admin/node-history
GET                      /admin/node-probes/capabilities
POST                     /admin/node-probes
GET/DELETE               /admin/node-probes/{id}
GET/POST                 /admin/rules
POST                     /admin/rules/import/preview
POST                     /admin/rules/import
POST                     /admin/rules/{id}/default
PATCH/DELETE             /admin/rules/{id}
GET/POST                 /admin/profiles
PATCH/DELETE             /admin/profiles/{id}
GET/POST                 /admin/providers
PATCH                    /admin/providers/{id}
POST                     /admin/providers/{id}/test
GET/POST                 /admin/users
PATCH                    /admin/users/{id}
PUT                      /admin/users/{id}/sources
PUT                      /admin/users/{id}/profiles
GET/PATCH                /admin/settings
```

来源创建后，启用的远程订阅自动排队同步。`201` 的 `data` 包含 `id`、`sync_status`（`pending`、`failed` 或 `disabled`），成功排队时还有 `job_id`。`failed` 表示来源已保存但排队失败，可重试同步。手工来源由独立节点接口创建，不能与远程来源互转，也不能执行同步。

### 节点详情与独立节点

以下管理接口要求 `subscription_manage` 权限，限定当前管理员所属组织。创建、编辑和详情响应为 `{ "data": NodeDetail }`，含完整连接凭据并设置 `Cache-Control: no-store`；普通节点列表仍只返回摘要。

```http
POST /api/v1/admin/nodes
Content-Type: application/json

{
  "source_name": "我的自建",
  "uri": "hy2://example-password@hy.example.com:443/?sni=hy.example.com#JP-HY2",
  "groups": ["自建", "日本"],
  "enabled": true
}
```

`uri` 必须是一条节点 URI，且与 `node` 二选一。也可提交完整规范化节点：

```json
{
  "source_id": "existing-manual-source-id",
  "node": {
    "name": "JP-VLESS",
    "protocol": "vless",
    "server": "vless.example.com",
    "port": 443,
    "options": {
      "uuid": "00000000-0000-4000-8000-000000000001",
      "security": "tls",
      "sni": "vless.example.com"
    }
  },
  "groups": ["自建"]
}
```

`source_id` 指向已有手工来源；`source_name` 按名称查找或建立手工来源，两者不能同时指定。均省略时使用“独立节点”。来源会自动授权给创建者。`h2` / `hy2` 输入会规范化为 `hysteria2`；协议名称和连接参数详见[使用指南](usage.md)。

`GET /admin/nodes/{id}` 返回 `id`、`source_id`、`source_name`、`source_type`、`source_version`、`node`、`groups`、`enabled`、`overridden`。

`PATCH /admin/nodes/{id}` 可提交完整 `node` 或单条 `uri` 来替换连接参数，也可单独提交 `groups` 或 `enabled`。不提交的部分保留原值；`groups: []` 清空分组。不能移动节点到另一来源。分组名最长 64 UTF-8 字节，一个节点最多 32 组。

远程节点编辑保存本地覆盖，相同上游 fingerprint 同步后继续生效。`DELETE /admin/nodes/{id}/override` 恢复最近同步的上游连接参数和默认启用状态，保留分组；手工节点不支持恢复。`DELETE /admin/nodes/{id}` 只删除手工节点，远程节点应通过 `{"enabled":false}` 禁用。

`GET /admin/node-groups` 返回 `data: [{"name":"自建","node_count":2}]`。分组成员通过节点 `groups` 字段替换，不需要先建立分组。组列表的节点数包含管理员可管理的禁用节点，实际输出仍受启停与授权约束。

替换节点标签：

```json
{
  "tags": [
    {"key": "用途", "value": "AI"},
    {"key": "线路", "value": "IEPL"}
  ]
}
```

该接口替换全部结构化标签；分组使用 `key: "group"` 存储，需保留时一起提交。只调整分组可使用节点 PATCH 的 `groups`。

替换用户授权：

```json
{"ids": ["resource-uuid-1", "resource-uuid-2"]}
```

### 节点检测

节点检测接口要求 `subscription_manage`，只使用当前组织内已启用节点的有效配置。`GET /admin/node-probes/capabilities` 返回 `ping`、`tcping`、`latency`、`download` 的 `{available, reason?}`，供页面显示缺失工具或核心。

```json
{
  "node_ids": ["node-id-1", "node-id-2"],
  "modes": ["ping", "tcping", "latency", "download"],
  "latency_url": "https://www.gstatic.com/generate_204",
  "download_url": "https://example.com/test.bin",
  "timeout_ms": 5000,
  "duration_seconds": 10,
  "max_bytes": 67108864
}
```

将此 JSON 提交至 `POST /admin/node-probes`，返回 `202` 和 `{data: ProbeJob}`。`node_ids` 为 1–100 个节点，全部通过校验才启动。`modes` 省略时为 Ping + TCPing；其余默认值见示例，只有选择下载时必须填写 `download_url`。`timeout_ms` 范围 500–30000，下载正文限制 1–30 秒及 1–256 MiB；测速请求只允许公网 HTTP(S) 目标。真实延迟与下载一定经过节点代理；失败或不支持会单独返回状态。

轮询 `GET /admin/node-probes/{id}` 获取递增的 `results[].measurements`。`total`、`completed` 统计节点数，任务状态为 `running` / `completed` / `cancelling` / `cancelled`，测量状态为 `success` / `error` / `unsupported` / `cancelled`。`latency_ms`、`bytes_per_second` 仅在有有效数据时存在，不能将缺省当作零延迟或零速度。

`DELETE /admin/node-probes/{id}` 返回 `200` 和当前任务，取消请求须携带 CSRF Token，继续轮询至清理完成。只有创建任务的管理员能查看或取消；他人的任务、已过期任务、重启前任务均返回 `404`。超出每用户 1 个或全局 2 个活动任务时返回 `429`；响应均为 `no-store`。下载依次执行，结果只在服务内存短期保存。详细测量含义与核心安装见[节点检测说明](node-probes.md)。

### Clash 规则导入与默认模板

这三个接口要求 `rule_manage` 权限。`POST /admin/rules/import/preview` 接收 `{"content":"完整 Clash YAML"}`，只预览，不写库。`POST /admin/rules/import` 接收同样内容，外加 `name`、可选 `description` 与 `make_default`，保存为新模板；YAML 内容最大 4 MiB，外层 JSON 请求最大 8 MiB。预览返回 `200`，保存返回 `201` 并额外包含 `id`，两者 `data` 均含：

```json
{
  "node_filter": [],
  "node_transform": [],
  "rule_payload": {
    "format": "clash",
    "rules": ["DOMAIN,example.com,日本", "MATCH,选择节点"],
    "groups": [
      {"name":"选择节点","type":"select","proxies":["DIRECT"],"include_all_nodes":true,"nodes_position":0},
      {"name":"日本","type":"select","proxies":["选择节点"],"regions":["JP"],"nodes_position":0}
    ]
  },
  "summary": {"rule_count":2,"group_count":2,"removed_node_count":3},
  "warnings": []
}
```

模板 `proxies` 仅包含组引用及内置策略；`include_all_nodes` 或 `regions` 动态匹配当前授权及筛选后的节点。`nodes_position` 是动态节点插入静态候选数组的位置，省略时追加。可选测速参数为 `url`、`interval`、`tolerance`。原机场连接参数及 DNS 不进入模板。导入保留路由原文顺序，拒绝不存在的组、循环和外部规则集依赖；无法识别地区时通过 `warnings` 提示。

`POST /admin/rules/{id}/default` 无需请求体，成功返回 `204`，启用模板并提高优先级。`GET /admin/rules` 每项增加 `is_default`，表示当前组织最高优先级的启用模板，同优先级按名称及 ID 排序。修改默认不会改变已有 Profile 的规则绑定。

`PATCH /admin/rules/{id}` 省略字段时保留原值；显式 `description: ""`、`node_filter: []`、`node_transform: []`、`rule_payload: {}` 可清空对应内容，`priority: 0` 和 `enabled: false` 也会正常生效。声明 `format: clash` 时规则和策略引用必须通过校验，失败不会更新修订号。规则创建和编辑的 JSON 请求最大 8 MiB。

### 分发配置与选择范围

Profile 创建需要 `name`、`provider_id`、`target_format`；`rule_template_id` 省略或为空时选取当前默认启用模板，没有可用默认模板时返回 `400`。支持 `parameters`、`short_link_enabled`、`enabled` 与 `selection`：

```json
{
  "name": "日本与自建",
  "provider_id": "provider-id",
  "rule_template_id": "rule-id",
  "target_format": "clash-meta",
  "parameters": {},
  "selection": {
    "source_ids": ["remote-source-id", "manual-source-id"],
    "groups": ["日本", "自建"]
  }
}
```

来源和分组分别为空或省略表示该维度不限制。两者都有值时取交集，多个分组之间是“任意匹配”。实际流程是：用户已授权的启用来源与启用节点 → Profile 选择 → Rule Template 过滤及变换 → 外部转换。Profile 选择不授予来源访问权限。创建者自动获得新 Profile 的授权。

`PATCH /admin/profiles/{id}` 省略 `selection` 会保留原选择，传 `"selection": {}` 或 `"selection": {"source_ids": [], "groups": []}` 会清除选择限制；传入的 `selection` 是整体替换，不是逐数组合并。省略 `parameters`、`short_link_enabled` 保留原值。修改会增加 Profile revision，使后续订阅按新配置生成。

NyaSubConverter / Custom HTTP 的转换请求包含如下 `groups` 字段，成员名称来自规则完成后的节点：

```json
[{"name":"自建","type":"select","nodes":["JP-VLESS","JP-HY2"]}]
```

未设置 Clash 路由模板时，上述分组来自本地节点标签；设置后使用模板展开的策略组，`nodes` 可含最终节点名称、其它策略组名、DIRECT/REJECT，且保留默认候选顺序。空地区组保留原后备候选，无后备时使用 REJECT。NyaSubConverter / Custom HTTP 的最终客户端策略组取决于服务支持。SubConverter 将 `format: "clash"` 的规则及策略组转换为临时配置交给服务端，支持 `clash`、`clash-meta`、`clashr`；不支持的规则或目标格式会报错。旧的 Provider 专用 `rule_payload` 继续保留原处理方式。

规则变换后出现同名节点时，输出名称会自动补上 ` (2)`、` (3)` 等后缀并避开已有名称，分组成员引用这些最终名称；数据库中的节点名称不受影响。

### 来源流量和总览

来源列表和总览的每个来源含可空 `upload`、`download`、`total`、`remaining`、`expire_at`、`stats_updated_at`，以及 `traffic_status`：`reported`、`unreported`、`partial`、`stale`。未知值为 JSON `null`。`stale` 表示保留上次有效统计；无效流量头不会回滚正常节点同步。

`GET /dashboard` 还包含 `remaining_bytes`、`known_traffic_source_count`、`unknown_traffic_source_count`、`traffic_complete`、`traffic_stale`；剩余量只合计已知来源，无已知来源时为 `null`。这些数字是上游账户共享额度，非每用户独立计量。多人复用一个来源时看到同一额度；同一上游账户被重复建为不同来源时会重复统计。

## 订阅入口

```text
GET /s/{token}
GET /s/{token}?format=clash-meta
```

Token 永久绑定一个用户与 Profile。NyaSub 每次请求先验证当前授权及启停状态，再读取或生成配置，缓存不能绕过撤权。

输出头 `Subscription-Userinfo` 只聚合最终节点所涉及的来源，每个来源计一次；只有所有选中来源都提供完整且可表示的流量计数时才输出，使用最早到期时间。`X-NyaSub-Traffic` 为 `complete`、`partial`、`unreported` 或 `stale`，不会采用转换服务冒充的其他来源额度。包含无统计的手工节点时不会输出不完整的总额度。

流量统计过期状态与配置缓存过期状态不同：`X-NyaSub-Traffic: stale` 指上游统计较旧；`X-NyaSub-Cache: stale` 和 `Warning` 表示转换服务故障时返回仍在许可期限内的旧配置。面板不提供充值、购买套餐或本地流量扣费接口。

## 错误格式

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "具体错误原因"
}
```
