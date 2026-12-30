# 🐻‍❄️ PolarBear Monitor

[![GitHub](https://img.shields.io/badge/GitHub-kkk6769%2FPolarBear--Monitor-blue?logo=github)](https://github.com/kkk6769/PolarBear-Monitor)
[![Version](https://img.shields.io/badge/version-2.0-blue)](https://github.com/kkk6769/PolarBear-Monitor)

精简单向服务器监控系统。**Agent 只上报，Dashboard 只接收**——不对探针下发任何命令、不执行远程任务。

## 特性

- **纯单向通信** — Agent 仅上报，Dashboard 不下发任何命令，安全无入侵
- **实时流式传输** — Agent 通过 gRPC Client Streaming 每秒推送指标，Dashboard WebSocket 广播全量数据
- **多平台探针** — Linux amd64/arm64 + Windows amd64，静态编译零依赖
- **完整指标采集** — CPU 占用率、内存/Swap、磁盘用量/IO、网络速率/累计流量、系统负载（1/5/15m）、运行时长
- **自动重连** — Agent 断线后 10s 自动重连，Dashboard 无感恢复
- **IP 归属地** — ip-api.com 查询 IP 国家，flagcdn.com 国旗图标，7 天缓存，私有 IP 自动跳过
- **管理后台** — bcrypt 密码认证 + HMAC-SHA256 Cookie，排序/改名/备注/删除服务器
- **单二进制部署** — Go `embed.FS` 打包前端，一个文件即整个系统
- **手机告警推送** — 下线 / CPU / 内存 / 磁盘过载（阈值 + 持续时长）触发 FCM 推送，配套 Android App

## 技术栈

| 层 | 技术 |
|------|------|
| 后端 | Go 1.26, gRPC, GORM + SQLite |
| 前端 | React 19, Vite 8, Tailwind CSS v3, Recharts, Framer Motion |
| 通信 | gRPC (Agent→Dashboard), WebSocket (Dashboard→Browser) |
| 认证 | bcrypt + HMAC-SHA256 Cookie |
| 推送 | FCM (Firebase Cloud Messaging) HTTP v1 |

## 架构

```
Agent (探针) ──gRPC 单向流──► Dashboard (面板) ──WebSocket──► 浏览器
   │                              │
   │  采集指标                    │  存储 + 展示
   │  · CPU 占用率                │  · REST API
   │  · 内存 / Swap               │  · WebSocket 实时推送
   │  · 磁盘用量                  │  · SQLite 持久化
   │  · 网络速率 / 累计流量        │  · 内嵌 Web 前端（单文件部署）
   │  · 系统负载 (1/5/15m)        │  · IP 归属地查询 + 国旗
   │  · 运行时长                  │  · 管理后台（排序/改名/备注/删除）
```

## 平台支持

| 组件 | Linux amd64 | Linux arm64 | Windows amd64 |
|------|:-----------:|:-----------:|:-------------:|
| Dashboard | ✅ | ✅ | — |
| Agent | ✅ | ✅ | ✅ |

## 快速开始（开发）

### 1. 启动 Dashboard

```bash
go run ./dashboard/cmd/dashboard/
# HTTP :8000 | gRPC :8090 | 数据库 data/polarbear.db
# 首次启动会输出随机管理密码（仅显示一次）
```

### 2. 启动 Agent

```bash
go run ./agent/cmd/agent/ -c agent.yaml
# 默认连接 127.0.0.1:8090，每 1 秒上报
```

### 3. 打开浏览器

- 仪表盘：`http://localhost:8000`
- 管理后台：`http://localhost:8000/admin`

---

## 一键部署（生产）

### Dashboard

```bash
curl -sS -O https://raw.githubusercontent.com/kkk6769/PolarBear-Monitor/main/Run%20Folder%20(Build%20in%20there)/Linux%20Part/install.sh && chmod +x install.sh && sudo ./install.sh
```

交互式菜单：安装 Dashboard / Agent、更新 Dashboard（保留数据）、改端口、开关自启、卸载。

### Agent

```bash
# Linux
curl -fsSL https://raw.githubusercontent.com/kkk6769/PolarBear-Monitor/main/Run%20Folder%20(Build%20in%20there)/Linux%20Part/install-agent.sh | bash -s -- IP:PORT

# Windows PowerShell（以管理员身份运行）
irm https://raw.githubusercontent.com/kkk6769/PolarBear-Monitor/main/Run%20Folder%20(Build%20in%20there)/Windows%20Part/install-agent.ps1 | iex
Install-Agent -Server IP:PORT
```

---

## 配置

### Dashboard（环境变量）

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `POLARBEAR_HTTP_PORT` | `8000` | HTTP / WebSocket 端口 |
| `POLARBEAR_GRPC_PORT` | `8090` | gRPC 端口（Agent 连接此端口） |
| `POLARBEAR_DB_PATH` | `data/polarbear.db` | SQLite 数据库路径 |
| `POLARBEAR_ALERT_ENABLED` | `false` | 启用告警（下线/过载） |
| `POLARBEAR_ALERT_CPU` | `90` | CPU 告警阈值 (%) |
| `POLARBEAR_ALERT_MEM` | `90` | 内存告警阈值 (%) |
| `POLARBEAR_ALERT_DISK` | `90` | 磁盘告警阈值 (%) |
| `POLARBEAR_ALERT_DURATION` | `10` | 过载持续秒数 |
| `POLARBEAR_ALERT_OFFLINE_DURATION` | `10` | 下线持续秒数 |
| `POLARBEAR_ALERT_COOLDOWN` | `300` | 同项告警冷却秒数 |
| `POLARBEAR_FCM_CREDENTIALS` | `(空)` | FCM service-account.json 路径 |

> **手机推送（FCM）**：设 `POLARBEAR_ALERT_ENABLED=true`，并把 Firebase 的 `service-account.json`（含私钥，**切勿提交 git**）放到 `POLARBEAR_FCM_CREDENTIALS` 指定路径。安装脚本默认路径为 `/opt/polarbear/service-account.json`。

### Agent（agent.yaml）

```yaml
server: 127.0.0.1:8090       # Dashboard gRPC 地址
uuid: ""                      # Agent UUID（留空自动生成）
report_delay: 1               # 上报间隔（秒）
debug: false                  # 调试模式
```

环境变量覆盖：`NZ_SERVER` → `server`，`NZ_UUID` → `uuid`。

---

## 告警推送配置

> 触发条件：服务器下线、CPU / 内存 / 磁盘使用率超过阈值并持续一段时间，触发后经 FCM 推送到手机 App。

### 服务端

1. 到 [Firebase 控制台](https://console.firebase.google.com/) 建项目，在「项目设置 → 服务账号」生成并下载 `service-account.json`。
2. 把 `service-account.json` 放到服务器（`install.sh` 默认路径 `/opt/polarbear/service-account.json`）。
3. 用 `install.sh` 安装 / 更新会自动写好告警环境变量；手动部署则设置：
   ```bash
   POLARBEAR_ALERT_ENABLED=true
   POLARBEAR_ALERT_CPU=90                 # 阈值 %
   POLARBEAR_ALERT_MEM=90
   POLARBEAR_ALERT_DISK=90
   POLARBEAR_ALERT_DURATION=10            # 过载持续秒数
   POLARBEAR_ALERT_OFFLINE_DURATION=10    # 下线持续秒数
   POLARBEAR_ALERT_COOLDOWN=300           # 同项告警冷却秒数
   POLARBEAR_FCM_CREDENTIALS=/opt/polarbear/service-account.json
   ```
4. 重启：`systemctl restart polarbear-dashboard`，日志出现 `[alert] FCM notifier ready` 即成功。

### 手机端

安装配套 Android App（PolarBear Panel Mobile），填好 Dashboard 地址即可接收推送。App 源码与安装说明见：https://github.com/kkk6769/PolarBear-Monitor-for-Android

---

## 源码

```bash
git clone https://github.com/kkk6769/PolarBear-Monitor.git
cd PolarBear-Monitor
```

## 编译

```bash
# 1. 构建前端
cd frontend && npm install && npm run build

# 2. 编译 Go（全部平台）
make build-all

# 或单独编译
make agent-linux-amd64    # Linux Agent
make agent-windows-amd64  # Windows Agent
make dashboard-linux-amd64 # Linux Dashboard
```

产物输出至 `Run Folder (Build in there)/`，按平台分目录。

---

## API 参考

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/v1/servers` | 列出所有服务器（含实时状态） |
| `GET` | `/api/v1/server/:id` | 单台服务器详情 |
| `PATCH` | `/api/v1/server/:id` | 更新名称、备注、排序 |
| `DELETE` | `/api/v1/server/:id` | 删除离线服务器 |
| `PUT` | `/api/v1/reorder` | 批量调整排序 |
| `POST` | `/api/v1/admin/login` | 管理后台登录 |
| `POST` | `/api/v1/admin/logout` | 管理后台登出 |
| `GET` | `/api/v1/admin/check` | 检查登录状态 |
| `POST` | `/api/v1/push/register` | 注册 FCM 推送 token |
| `WS` | `/ws` | WebSocket 实时数据推送 |

---

## 项目结构

```
polarbear-monitor/
├── proto/
│   ├── monitor.proto          # Protobuf 定义（仅上报 RPC，无命令下发）
│   ├── monitor.pb.go          # 消息结构体（JSON 编码，手写）
│   ├── monitor_grpc.pb.go     # gRPC Client/Server 接口（手写）
│   └── json_codec.go          # 替换 gRPC 编码为 JSON
├── model/
│   ├── host.go                # Host 静态信息 + PB 互转
│   ├── state.go               # HostState 实时指标 + PB 互转
│   ├── server.go              # Server GORM 数据库模型
│   ├── api.go                 # ServerDisplay 前端展示 + ServerUpdateForm
│   ├── admin_setting.go       # AdminSetting 键值设置
│   ├── ip_cache.go            # IPCache IP 归属地缓存
│   └── format.go              # FormatBytes / FormatUptime 工具函数
├── agent/
│   ├── cmd/agent/main.go      # 入口：连接 gRPC → ReportSystemInfo → 流式 ReportSystemState
│   └── monitor/monitor.go     # 指标采集：gopsutil/v4（CPU/内存/磁盘/网络/负载）
├── dashboard/
│   ├── cmd/dashboard/
│   │   ├── main.go            # 入口：gRPC Server + HTTP API + WebSocket + 前端
│   │   ├── admin.html         # 管理后台页面（内嵌）
│   │   └── frontend-dist/
│   │       └── index.html     # 仪表盘页面（内嵌）
│   ├── api/                   # （预留）
│   ├── rpc/                   # （预留）
│   └── store/                 # （预留）
├── deploy/
│   ├── install.sh             # Linux 交互式总控脚本
│   ├── install-agent.sh       # Linux Agent 一键安装
│   └── install-agent.ps1      # Windows Agent 一键安装
├── Run Folder (Build in there)/
│   ├── Linux Part/            # Linux 编译产物 + 安装脚本
│   └── Windows Part/          # Windows 编译产物 + 安装脚本
├── Makefile
├── go.mod
├── go.sum
├── README.md
└── PROGRESS.md
```

---

## 设计决策

| 决策 | 说明 |
|------|------|
| **纯单向通信** | Agent 只上报，Dashboard 不下发任何命令——安全、简单 |
| **net/http 标准库** | 零额外 HTTP 框架依赖 |
| **JSON 编码 gRPC** | 替换默认 Protobuf 编码，方便调试、兼容非 Go 客户端 |
| **SQLite + GORM** | 单文件数据库，零运维 |
| **内嵌前端** | `embed.FS` 打包进二进制，单文件部署 |
| **React 19 前端** | Vite 8 + Tailwind v3 + Recharts + Framer Motion 构建的 SPA |
| **静态编译** | `CGO_ENABLED=0`，无 glibc 依赖，任意 Linux 可运行 |
| **~7 个直接依赖** | 尽量保持精简 |

## 已知限制

- 无 TLS 加密（建议配合 Nginx/Caddy 反向代理）
- 无长期历史数据（详情页仅有最近 60 秒实时折线图）
- 无多用户/权限系统
- OpenWrt 需手动配置 procd（参考 [PROGRESS.md](PROGRESS.md) 中的命令）
- 仅支持 systemd Linux（无 SysV/Upstart 自动配置）