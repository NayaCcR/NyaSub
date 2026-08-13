# NyaSub

NyaSub 是一个轻量级的私有订阅管理与聚合中心。

项目地址：<https://github.com/nayaccr/nyasub>

NyaSub 负责订阅来源管理、节点解析与规范化、规则模板、Converter Profile、权限控制、Token 和外部服务编排。它**不是代理服务器**，不会转发 TCP、UDP、VPN 或任何用户网络流量，也不负责生成 Clash Meta、sing-box、Surge 等客户端最终配置。最终配置由已配置的 Converter Provider 生成。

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
- Node Explorer：按来源、地区、协议和标签浏览规范化节点
- 持久化节点标签与节点发现历史
- 节点过滤、重命名、排序、标签和逻辑分组
- Rule Template 与 Converter Profile 管理
- Profile 绑定 Token、Token 轮换和订阅入口
- NyaSubConverter、SubConverter、Custom HTTP Provider
- Shlink 短链集成
- 关系数据库加密缓存，分离 metadata 与配置正文
- 用户、组织、角色、权限、审计日志和刷新队列
- FrontTemplate 风格的 Next.js 管理面板

## 首次启动

首次启动时，如果配置文件不存在或配置不完整，NyaSub 会进入安装模式：

```text
http://127.0.0.1:8080/setup
```

向导可以配置主数据库、可选 Redis、公共访问地址和首个超级管理员账号。

选择 SQLite 时，路径默认填写为：

```text
sqlite://./data/nyasub.db
```

初始化成功后，setup 服务会关闭，正常服务中的 `/setup` 和 `/api/v1/setup/*` 会被禁止访问。后续配置请进入管理面板的“系统设置”。

## 数据库与 Redis

NyaSub 的数据模型需要关系数据库，默认构建同时支持 PostgreSQL、MySQL 和 SQLite。Redis 不是主数据库，只用于可选的缓存、限流和任务协调。

当前默认发行构建同时包含 PostgreSQL `pgx`、MySQL `go-sql-driver/mysql` 和纯 Go SQLite `modernc.org/sqlite`。数据库驱动通过 `database.driver` 配置。

```yaml
database:
  driver: postgres
  url: postgres://nyasub:password@127.0.0.1:5432/nyasub?sslmode=disable
  max_connections: 10

redis:
  enabled: false
  url: redis://127.0.0.1:6379/0
```

## 配置热更新

管理面板地址：`/admin/settings`。

公共访问地址、转换缓存 TTL 和 Redis 配置支持运行时更新。以下变更需要重启服务：主数据库驱动与连接地址、HTTP 监听地址、Master Key、Cookie/Session Key，以及同步 Cron、时区和 worker 数量。

环境变量优先级高于 YAML 文件。由环境变量提供的值应视为部署级只读配置。

## 本地开发

要求：Go 1.23+、Node.js 20+，以及 PostgreSQL 14+（当前默认适配器需要 `pgcrypto` 和 `citext`）。

构建前端：

```powershell
cd web
npm install
npm run build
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
npm run dev -- -p 3000
```

如果没有设置 `NYA_API_BACKEND`，Next.js 开发配置默认代理到 `http://127.0.0.1:8080`。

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

- 源订阅地址只写入，不通过普通 API 返回。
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
npm run typecheck
npm run build
```

数据库迁移集成测试需要可用的关系数据库实例。API 契约见 [`api/openapi.yaml`](api/openapi.yaml)。

## 许可

详见 [`LICENSE`](LICENSE)。
