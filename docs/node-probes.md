# 节点检测

管理员在“节点”页点击单个节点的“检测”，或勾选多个节点后开始批量检测。选择可以跨页保留，最多 100 个节点；禁用节点不能检测。检测使用当前保存的连接参数，包括本地覆盖和独立节点。

所有结果来自 **NyaSub 服务器**，与本机 Clash Verge 的网络路径可能不同。

| 模式 | 测量内容 | 如何理解 |
| --- | --- | --- |
| Ping | 服务器向节点地址发送一次 ICMP，读取响应 RTT | 节点禁止 ICMP 时可能失败，不能据此判定代理不可用 |
| TCPing | 解析节点地址并建立 TCP 连接的耗时 | 不验证代理协议；Hysteria2、TUIC 等 UDP 节点可能不开放 TCP |
| 真实延迟 | 经所选节点请求 HTTP(S) 测试地址，计时到响应头 | 包含代理连接与目标 TLS/响应等待；不包含检测核心启动及初始目标 DNS 查询 |
| 下载测速 | 经所选节点读取自定义 HTTP(S) 文件，统计接收字节和平均速度 | 从响应头之后计时；速度显示为 MiB/s 和 Mbps，文件不保存 |

真实延迟默认使用 `https://www.gstatic.com/generate_204`，可自行修改。下载测速需填写可直接 GET 的公网文件链接；链接过期、返回登录页或文件太小都会影响结果。服务只接受无账号密码、无 fragment 的 HTTP(S) 地址，并检查 DNS 与重定向后的目标，禁止内网和回环地址。节点服务器本身可以是管理员配置的私网地址。

下载默认每节点最多 **10 秒或 64 MiB**，先达到任意条件即停止；可设置 1–30 秒、1–256 MiB。页面显示所选节点的合计下载上限。此限制统计应用读取的正文，协议开销及网络缓冲可能使上游实际扣量略高；测速会消耗节点流量。服务同时最多运行 4 项检测，下载全局依次执行，避免多个下载互相争抢带宽。全局最多 2 个活动任务，每个管理员最多 1 个。

开始后结果逐项更新。关闭面板不停止任务，重新打开可继续查看；“取消”会停止排队项和运行中的连接，等待检测进程清理后显示已取消。浏览器仅在当前会话保存任务 ID。结果保存在服务内存中，完成后最多保留一小时，总数超过 100 个时提前清理最旧任务；服务重启后需要重新检测。其他管理员不能读取或取消你的任务。

## 安装检测核心

Ping 使用服务器系统的 `ping` 命令，TCPing 使用系统 TCP 网络栈。真实延迟和下载测速需要 **Mihomo**。在项目根目录运行（Node.js 22+）：

```sh
node scripts/install-probe-core.mjs
```

脚本下载固定版本 `v1.19.30` 的 [Mihomo 官方发行包](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.30)，核对 GitHub 发行资产的 SHA-256 后安装至 `data/tools/mihomo`（Windows 为 `.exe`），支持 Windows/Linux/macOS 的 x64 和 arm64。也可用 `--version vX.Y.Z` 指定官方稳定版。它只安装当前项目的检测核心，不修改系统代理或 PATH。发行元数据或校验不完整时安装会失败，保留现有核心。

也可自行部署官方可执行文件，在 `config.yaml` 中指定：

```yaml
probe:
  core_path: "/opt/nyasub/tools/mihomo"
  work_dir: "data/probes"
```

对应环境变量是 `NYASUB_PROBE_CORE_PATH` 和 `NYASUB_PROBE_WORK_DIR`。空路径依次查找当前工作目录下的 `data/tools/mihomo(.exe)` 和 PATH 中的 `mihomo`。修改路径或安装核心后重启 NyaSub。未安装核心时页面禁用真实延迟和下载并显示原因，Ping/TCPing 仍可使用；系统 Ping 缺失或权限不足也会明确报错。

每项代理检测启动独立的本地 Mihomo 进程，只绑定回环地址并使用随机认证信息；不启用 TUN、控制器或系统代理。临时配置包含所选节点凭据，因此工作目录应位于服务账户的私有本地磁盘。程序限制目录权限，完成、失败、取消和正常关闭服务时清理进程与临时配置。异常断电或强制结束整个服务可能留下临时目录，应在服务停止后清理 `probe.work_dir` 下残留的 `nyasub-probe-*` 目录。

SS、VMess、VLESS、Trojan、Hysteria2、TUIC 使用已有的规范化节点配置转换为检测核心配置。核心无法表示的传输参数（例如 XHTTP）、链式代理和本地证书路径会返回“不支持”，需要检查节点的具体配置；真实延迟或下载失败不会改为直连目标。

## 验证

常规回归包含 API 权限、取消与并发限制、HTTP 目标校验、协议映射和界面状态。真实核心集成测试使用本地合成 VLESS 节点与 HTTP 服务，不调用用户节点或外部下载链接：

```powershell
$env:NYASUB_TEST_MIHOMO_PATH = (Resolve-Path data/tools/mihomo.exe).Path
go test ./internal/nodes/probe
```

Linux/macOS 可设置 `NYASUB_TEST_MIHOMO_PATH="$PWD/data/tools/mihomo"` 后运行相同测试。
