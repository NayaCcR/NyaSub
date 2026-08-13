# 配置参考

## YAML

```yaml
http:
  address: ":8080"
  public_base_url: "https://sub.example.com"
database:
  driver: postgres
  url: postgres://user:password@host:5432/nyasub?sslmode=disable
  max_connections: 10
redis:
  enabled: false
  url: redis://127.0.0.1:6379/0
sync:
  cron: "0 0 * * *"
  timezone: Asia/Shanghai
  concurrent: 2
cache:
  fresh_for: 10m
  stale_for: 72h
```

## 环境变量

`NYASUB_DATABASE_DRIVER`、`NYASUB_DATABASE_URL`、`NYASUB_REDIS_URL`、`NYASUB_MASTER_KEY`、`NYASUB_COOKIE_KEY`、`NYASUB_HTTP_ADDRESS`、`NYASUB_PUBLIC_BASE_URL`、`NYASUB_SYNC_CRON`、`NYASUB_TIMEZONE`、`NYASUB_SECURE_COOKIES`、`NYASUB_MAX_CONNECTIONS`、`NYASUB_CACHE_FRESH_FOR`、`NYASUB_CACHE_STALE_FOR`。

环境变量覆盖 YAML；密钥推荐只通过环境变量提供。
