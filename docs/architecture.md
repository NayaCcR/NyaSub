# 架构与安全

NyaSub 处理 HTTP 订阅请求、配置编排、权限、状态监控和元数据，不提供用户流量转发服务。管理员节点检测通过独立 Mihomo 进程建立临时代理连接，服务在内存管理任务、并发与取消；检测结束清理配置和进程，详见[节点检测](node-probes.md)。

订阅生成流程：

```text
Token 鉴权
→ 读取绑定 Profile
→ 校验用户、来源、规则和 Provider 权限
→ 读取规范化节点
→ 应用 Rule Template
→ 调用外部 Converter Provider
→ 加密缓存 metadata + blob
→ 返回客户端配置
```

转换缓存按 Token、Profile revision、Rule revision、Provider revision、来源版本和权限版本隔离。Provider 故障时只能回退到版本完全匹配且权限仍有效的缓存。

规则系统只生成客户端无关的逻辑 Rule Payload，不保存 Clash YAML 或 sing-box JSON。最终语法转换由 NyaSubConverter、SubConverter 或 Custom HTTP Provider 完成。
