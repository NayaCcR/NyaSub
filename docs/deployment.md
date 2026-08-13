# 部署指南

## 推荐结构

```text
Nginx → NyaSub Backend → PostgreSQL
                         └→ Redis（可选）
```

NyaSub 不代理用户节点流量，Nginx 只负责 TLS、静态文件和反向代理。

## 构建

```bash
cd web && npm ci && npm run build && cd ..
go build -trimpath -ldflags='-s -w' -o dist/nyasub ./cmd/nyasub
```

部署以下内容：`dist/nyasub`、`web/out`、`migrations/`、`config.yaml`。

## PostgreSQL

创建数据库和用户后，将 DSN 写入配置或 `NYASUB_DATABASE_URL`。默认迁移使用 `pgcrypto` 和 `citext` 扩展。

## systemd

使用 `deploy/systemd/` 中的示例 unit，修改 `WorkingDirectory`、`ExecStart` 和环境文件路径。生产环境设置：

```text
NYASUB_SECURE_COOKIES=true
```

## 备份

- 定期备份 PostgreSQL。
- 单独保护配置文件中的 Master Key；没有 Master Key 无法解密历史密文。
- 不备份明文订阅 URL、API Key 或 Token。
