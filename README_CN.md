# NyaSub

NyaSub 是一个轻量级的私有订阅分发面板，可将多个上游订阅和独立节点按来源、分组组合成用户订阅链接，没有充值和购买入口。

项目地址：<https://github.com/nayaccr/nyasub>

NyaSub 负责订阅来源管理、节点解析与规范化、规则模板、Converter Profile、权限控制、Token 和外部服务编排，不提供用户网络流量转发服务。管理员发起节点检测时，会通过独立 Mihomo 进程建立临时代理连接以测量延迟和下载速度。Clash Meta、sing-box、Surge 等客户端最终配置由已配置的 Converter Provider 生成。

## 核心架构

```text
客户端
  |
  | GET /s/{token}
  v
NyaSub
  ├── 订阅源同步、解析、规范化
  ├── Rule Template
  ├── Converter Profile 与 Token
  ├── 权限与审计
  ├── 加密转换缓存
  └── Provider / Shlink 编排
         ├── NyaSubConverter
         ├── SubConverter
         └── Custom HTTP Provider
```

NyaSubConverter 是独立项目，本仓库只包含调用 Provider API 的客户端，不包含 NyaSubConverter 的后端、前端或 Provider 管理实现。

## 功能

- 管理 SS、VMess、VLESS、Trojan、Hysteria2、TUIC 订阅来源
- 来源导入后自动排队同步，展示上游流量、到期时间和统计完整性
- 独立节点：通过 URI 或连接参数添加 VLESS、Hysteria2 等节点，归入手工来源
- Node Explorer：按来源、分组、地区、协议和标签浏览规范化节点
- 管理员查看完整节点参数、编辑、启停；远程节点覆盖可恢复上游，独立节点可删除
- 单节点与跨页多选检测：Ping、TCPing、经节点的真实延迟、自定义文件下载测速，实时进度与取消
- 持久化节点标签与节点发现历史
- 节点过滤、重命名、排序、标签和逻辑分组
- 可视化规则与策略组编辑；在线模板目录、当前机场默认快照和应用分流模板随源码提供
- 分发配置（Profile）按来源与分组筛选，再应用 Rule Template；始终受用户来源授权约束
- Profile 绑定 Token、Token 轮换和订阅入口
- NyaSubConverter、SubConverter、Custom HTTP Provider
- Shlink 短链集成
- 关系数据库加密缓存，分离 metadata 与配置正文
- 用户、组织、角色、权限、审计日志和刷新队列
- 基于 Vite + React + TanStack Router / Query + NyaStack 的管理面板

操作顺序：**来源导入自动同步 / 添加独立节点 → 节点分组 → 分发配置选择 → 用户授权 → 我的订阅**。详见[使用指南](docs/usage.md)与[接口说明](docs/api.md)。

节点检测从 NyaSub 服务器发起，真实延迟和下载测速需安装 Mihomo。项目提供校验官方发行包的安装脚本，操作和测量含义见[节点检测说明](docs/node-probes.md)。

规则源码位于 [`rule-templates/`](rule-templates/)，部署后可通过 `https://你的域名/rules/catalog.json` 在线读取，供 NyaSub 的模板库与独立的 NyaSubConverter 转换前端共用。目录提供可视化 JSON 与 SubConverter INI，包含当前机场模板（9816 条规则、11 个分组），并收录 DustinWin 外部配置链接。首次创建组织时安装机场默认模板，已有模板不会在升级或在线更新时被覆盖。使用和维护方法见[规则模板说明](docs/rule-templates.md)。

流量来自上游账户的 `Subscription-Userinfo`，是该来源的共享额度，不是 NyaSub 对每个用户的独立计量。手工节点或未上报流量的来源显示未知；部分来源可统计时只合计已知额度，统计头缺失或损坏时保留上次有效统计并标明更新时间。同一来源授权给多人不产生独立额度。

本地来源与分组筛选适用于全部 Provider。JSON Provider 会收到含成员的 `groups`；SubConverter 可将这里导入或编辑的 Clash 路由模板转换为客户端策略组与规则。独立的 NyaSubConverter 项目是调用 SubConverter 的转换前端，在 NyaSub 中添加 Provider 时应填写实际转换后端地址，前端网页地址不能当作 `/api/v1/convert` 服务使用。

## 首次启动

首次启动时，如果配置文件不存在或配置不完整，NyaSub 会进入安装模式：

```text
http://127.0.0.1:8080/setup
```

向导可以配置主数据库、可选 Redis、公共访问地址和首个超级管理员账号。

选择 SQLite 时，路径默认填写为：

```text
./data/nyasub.db
```

初始化成功后，setup 服务会关闭，正常服务中的 `/setup` 和 `/api/v1/setup/*` 会被禁止访问。后续配置请进入管理面板的“系统设置”。

## 数据库与 Redis

NyaSub 的数据模型需要关系数据库，默认构建同时支持 PostgreSQL、MySQL 和 SQLite。Redis 不是主数据库，只用于可选的缓存、限流和任务协调。

当前默认发行构建同时包含 PostgreSQL `pgx`、MySQL `go-sql-driver/mysql` 和纯 Go SQLite `modernc.org/sqlite`。数据库驱动通过 `database.driver` 配置，支持结构化分行字段（也向下兼容单行 `url`）。

更新部署时需带上完整 `migrations` 目录。启动会自动增加节点覆盖表（`000003`）与 Profile 选择字段（`000004`），旧 Profile 保持原有全部授权来源的行为；旧 SQLite 中误名为 `text` 的 Provider 隐私字段会自动重命名为 `privacy_level` 并保留数据，无需重新初始化。

```yaml
database:
  driver: postgres
  host: "127.0.0.1"
  port: 5432
  name: "nyasub"
  user: "nyasub"
  password: "password"
  ssl_mode: "disable"
  max_connections: 10

redis:
  enabled: false
  host: "127.0.0.1"
  port: 6379
  password: ""
  db: 0
```

## 配置热更新

管理面板地址：`/admin/settings`。

公共访问地址、转换缓存 TTL 和 Redis 配置支持运行时更新。以下变更需要重启服务：主数据库驱动与连接地址、HTTP 监听地址、Master Key、Cookie/Session Key，以及同步 Cron、时区、worker 数量和节点检测核心配置。

环境变量优先级高于 YAML 文件。由环境变量提供的值应视为部署级只读配置。

## 本地开发

要求：Go 1.23+、Node.js 20+，以及 PostgreSQL 14+（当前默认适配器需要 `pgcrypto` 和 `citext`）。

构建前端：

```powershell
cd web
pnpm install
pnpm build
cd ..
```

启动后端：

```powershell
go run ./cmd/nyasub serve --config config.yaml
```

前端开发模式：

```powershell
cd web
$env:NYA_API_BACKEND = "http://127.0.0.1:8080"
pnpm dev --port 3000
```

如果没有设置 `NYA_API_BACKEND`，Vite 开发服务器默认代理到 `http://127.0.0.1:8080`。

## 生产部署

推荐架构：

```text
Nginx
  ↓
NyaSub Backend
  ↓
PostgreSQL / MySQL / SQLite
```

项目不强制依赖 Docker，提供 systemd 和 Nginx 示例配置。生产环境应构建 `web/out`，编译 `nyasub`，部署二进制、前端静态文件、`migrations` 和配置文件，并在 HTTPS 环境设置 `NYASUB_SECURE_COOKIES=true`。

## 安全边界

- 源订阅地址只写入，不通过普通 API 返回；完整节点凭据只通过组织内管理员详情接口读取，并设置 `Cache-Control: no-store`。
- Provider 和 Shlink API Key 使用 AES-256-GCM 加密保存。
- Token 使用安全随机值，并保存查找哈希与加密值。
- 转换缓存正文加密保存，metadata 不包含 Token、API Key 或节点凭据。
- SubConverter 使用短时桥接票据，不暴露真实订阅源 URL。
- 修改请求需要 Session Cookie、CSRF Cookie/Header 和来源校验。
- 普通用户刷新请求进入队列，并受到次数和时间间隔限制。
- Provider 响应受到状态码、Content-Type、大小和非空校验。

## 验证

```powershell
go test ./cmd/... ./internal/...
cd web
pnpm typecheck
pnpm lint
pnpm build
```

SQLite 集成测试使用独立临时数据库，覆盖来源同步、流量统计、节点编辑、分组分发、授权和缓存，不使用实际部署数据库。PostgreSQL / MySQL 环境需要另行验证。API 契约见 [`api/openapi.yaml`](api/openapi.yaml)。

## 许可

详见 [`LICENSE`](LICENSE)。
