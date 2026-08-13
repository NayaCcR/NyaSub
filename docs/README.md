# NyaSub 文档

## 文档索引

- [用户使用指南](usage.md)
- [开发指南](development.md)
- [部署指南](deployment.md)
- [配置参考](configuration.md)
- [API 指南](api.md)
- [架构与安全](architecture.md)
- [数据库驱动状态](database-drivers.md)

## 重要状态说明

当前默认 Go 构建只包含 PostgreSQL `pgx` 适配器。安装向导因此只显示 PostgreSQL；MySQL、SQLite 的配置字段属于目标架构，必须使用包含对应 SQL driver 的专用构建后才能使用。

Redis 是可选的外部服务，不是 NyaSub 的主数据库。
