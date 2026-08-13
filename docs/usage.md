# 使用指南

## 首次初始化

1. 启动 `nyasub serve --config config.yaml`。
2. 打开日志中显示的 `/setup` 地址。
3. 选择 PostgreSQL、MySQL 或 SQLite；SQLite 默认使用 `sqlite://./data/nyasub.db`。
4. 填写管理员账号、公开访问地址，并按需启用 Redis。
5. 点击“保存并初始化”。

初始化会生成加密密钥、执行数据库迁移并创建默认组织和超级管理员。完成后 `/setup` 返回 `410 Gone`，后续配置在管理面板修改。

## 从订阅来源到个人订阅

NyaSub 的完整编排关系是：

```text
订阅来源（一个或多个）
→ 同步并规范化节点
→ Node Explorer 浏览和标记
→ Rule Template 过滤、重命名和逻辑分组
→ Converter Profile 绑定规则、Provider 和目标格式
→ 为用户授权来源与 Profile
→ 用户创建独立 Token
→ GET /s/{token}
→ 外部 Provider 返回客户端配置
```

### 1. 添加来源

进入“订阅来源”，添加真实订阅 URL，然后点击同步。来源 URL 保存后不会通过 API 回显。

节点数可点击并进入“节点资源”。同步状态代表来源抓取和解析结果，不代表实际代理节点在线。

### 2. 浏览和标记节点

“节点资源”支持按名称、来源、地区、协议和标签筛选。管理员可为节点添加结构化标签，例如：

```text
地区:JP
用途:AI
质量:LowLatency
线路:IEPL
```

节点以 fingerprint 持久化更新，相同节点重新同步后保留标签。标签变化会使相关转换缓存失效。

### 3. 配置转换服务

进入“转换服务”，添加 NyaSubConverter、SubConverter 或 Custom HTTP Provider，并执行连通性测试。NyaSub 不内置客户端格式生成器，因此没有可用 Provider 时无法生成 Clash Meta、sing-box 等最终配置。

### 4. 创建规则模板

Rule Template 使用客户端无关的逻辑定义。例如只保留带有 AI 标签的节点：

```json
[
  {"action": "include", "field": "tag", "pattern": "用途=AI"}
]
```

`node_transform` 可执行重命名、前后缀、标签、排序和去重；`rule_payload` 描述逻辑分组和规则源，不保存最终 Clash YAML 或 sing-box JSON。

### 5. 创建 Profile

进入“转换 Profile”，选择 Provider、Rule Template、目标格式和转换参数。每个 Profile 是独立的订阅生成方案，例如“手机 Clash”或“AI sing-box”。

### 6. 分配用户资源

进入“用户与权限”，点击用户行中的“授权”：

- “可聚合的订阅来源”决定该用户的节点池。
- “可使用的转换 Profile”决定该用户能创建哪些订阅入口。

多个已授权来源会合并到同一节点池，再由所选 Profile 的规则过滤。Profile 本身不保存真实来源 URL。

### 7. 创建订阅入口

用户进入“我的订阅”，为已授权 Profile 点击“创建入口”。每个用户与 Profile 组合拥有独立 Token，可复制长链、显示二维码或轮换 Token。

```text
GET /s/{token}
GET /s/{token}?format=clash-meta
```

`format` 省略时使用 Profile 的目标格式；提供时必须完全一致。Token 轮换、用户撤权、来源/Profile/Provider 禁用都会立即阻止旧入口继续使用。

## 流量与到期信息

流量和到期信息来自来源响应的 `subscription-userinfo` Header。来源未提供该 Header 时显示“未知”，这与数据库类型无关。

## 系统设置

`/admin/settings` 可管理公开访问地址、同步计划、缓存期限和 Redis。数据库连接、监听地址及加密密钥修改后需要重启。
