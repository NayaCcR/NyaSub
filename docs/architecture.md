# 架构与安全

NyaSub 只处理 HTTP 订阅请求、配置编排、权限、状态监控和元数据，不处理节点 TCP/UDP 转发。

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
