# 开发指南

## 目录

```text
cmd/nyasub/          进程入口
internal/api/        HTTP API 和鉴权
internal/auth/       密码与 Session
internal/config/     YAML、环境变量和配置持久化
internal/database/   数据库门面和迁移
internal/setup/      首次启动向导
internal/source/     来源抓取、解析和节点规范化
internal/nodes/      节点浏览、标签、元数据与历史
internal/rules/      Rule Template 执行引擎
internal/subscription/ Token、Profile 和转换缓存
internal/provider/   Provider 注册和健康监控
internal/integration/外部 Provider、Redis、Shlink
web/                 Vite + React + TanStack + NyaStack 前端
migrations/          数据库迁移
api/openapi.yaml     API 契约
```

## 本地命令

```powershell
go test ./cmd/... ./internal/...
go run ./cmd/nyasub serve --config config.yaml

cd web
pnpm typecheck
pnpm lint
pnpm build
```

## 代码约定

- 服务层通过 `internal/database.DB` 访问数据。
- 不在 NyaSub 中实现客户端格式生成器。
- Provider 只接收规范化节点和逻辑 Rule Payload。
- 源 URL、Token、API Key 和缓存正文必须加密或使用哈希。
- 业务接口统一返回 `{data: ...}`，错误返回 RFC 7807 风格 Problem JSON。

## 新增 Provider

实现 `internal/provider` 中的 Provider 接口，完成 `Convert` 和 `Test`，然后在 `cmd/nyasub/main.go` 注册。Provider 必须校验响应状态码、Content-Type、最大大小和非空正文。
