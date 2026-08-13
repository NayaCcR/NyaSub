# API 指南

API 基础路径为 `/api/v1`，完整契约见 [`../api/openapi.yaml`](../api/openapi.yaml)。成功响应使用 `{ "data": ... }`，错误使用 Problem JSON。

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

`GET /nodes` 只返回用户已授权来源的规范化节点，不返回节点密码、UUID、来源 URL 或其他连接凭据。支持 `search`、`source_id`、`protocol`、`region`、`tag`、`limit` 和 `offset` 查询参数。

## 管理 API

```text
GET/POST/PATCH/DELETE /admin/sources
GET                      /admin/nodes
PUT                      /admin/nodes/{id}/tags
GET                      /admin/node-tags
GET                      /admin/node-history
GET/POST/PATCH/DELETE    /admin/rules
GET/POST/PATCH/DELETE    /admin/profiles
GET/POST/PATCH           /admin/providers
POST                     /admin/providers/{id}/test
GET/POST/PATCH           /admin/users
PUT                      /admin/users/{id}/sources
PUT                      /admin/users/{id}/profiles
GET/PATCH                /admin/settings
```

替换节点标签：

```json
{
  "tags": [
    {"key": "用途", "value": "AI"},
    {"key": "线路", "value": "IEPL"}
  ]
}
```

替换用户授权：

```json
{"ids": ["resource-uuid-1", "resource-uuid-2"]}
```

## 订阅入口

```text
GET /s/{token}
GET /s/{token}?format=clash-meta
```

Token 永久绑定一个用户与 Profile。NyaSub 按用户来源授权加载节点、应用 Rule Template，再调用 Profile 指定的外部 Provider。

## 错误格式

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "具体错误原因"
}
```
