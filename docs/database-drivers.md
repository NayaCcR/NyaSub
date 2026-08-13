# 数据库驱动状态

## 当前发行构建

当前默认构建已经同时链接 PostgreSQL `pgx/v5`、MySQL `go-sql-driver/mysql` 和纯 Go SQLite `modernc.org/sqlite`。因此安装向导可以直接选择三种关系数据库：

```yaml
database:
  driver: postgres
```

SQLite 默认路径为 `sqlite://./data/nyasub.db`。MySQL 使用标准 DSN，例如 `user:password@tcp(127.0.0.1:3306)/nyasub?parseTime=true`。

## 目标支持

架构层保留 `database.driver` 字段，并预留 PostgreSQL、MySQL、SQLite 三种方言迁移目录：

```text
migrations/postgres/
migrations/mysql/
migrations/sqlite/
```

每个适配器都必须保持以下契约：

1. 引入对应的 `database/sql` driver。
2. 为该方言提供迁移文件。
3. 实现占位符、时间、JSON、UUID、二进制字段的映射。
4. 替换 PostgreSQL 专属的 `RETURNING`、枚举、`jsonb`、`bytea`、部分索引和 `SKIP LOCKED` 查询。
5. 执行完整单元测试和真实数据库集成测试。

## Redis

Redis 只用于可选的缓存、限流和任务协调。即使 Redis 不可用，关系数据库仍是用户、来源、Profile、Token、权限和审计数据的唯一主存储。
