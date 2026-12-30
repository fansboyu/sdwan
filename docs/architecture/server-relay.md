# 服务器端：中继服务

## 1. 当前准确状态

当前版本提供账户级 WireGuard Relay 池，并在单主站点拓扑下由 Controller 协调 Client-Hub 链路切换。

已经实现：

- Relay 数据表和 Token。
- 管理台创建、启用、禁用 Relay。
- `direct`、`auto`、`relay` 三种账户路径模式。
- `sdwan-relay-agent` 拉取 peer 并同步 `sdwan-relay`。
- Netmap 同时保留直连和 Relay 候选，并通过唯一 AllowedIPs 归属切换路径。
- Relay 心跳。
- 分层 Relay 健康状态：心跳、WireGuard 接口、Peer 同步、近期真实 Peer 握手。
- Direct 模式下保留不承载业务 AllowedIPs 的 Relay 探测 Peer，以便验证数据面。
- 同一账户可启用多个 Relay；每个 Relay 配置区域与优先级，并拥有该账户内唯一的 Relay 虚拟 IP。
- Controller 按真实 Relay 健康状态优先、再按管理员优先级选择候选 Relay。
- `peer_paths` 保存当前和目标 Relay ID；Relay-to-Relay 切换也必须经过两端准备确认、代次推进和目标 Relay ID 验证。
- 候选 Relay 在准备阶段仅承载自身虚拟 IP 探测路由；业务 AllowedIPs 仍归当前路径所有。目标 Relay 经双方握手准备后才接管业务路由。
- 候选 Relay 两端验证超时后被该链路排除 5 分钟，Controller 可尝试其他候选。
- Auto 模式在 Relay 故障时回退直连；强制 Relay 模式 fail-closed，不静默绕过 Relay。
- 30 秒直连失败切换、60 秒 Relay 最短驻留和 30 秒直连恢复。

尚未实现：

- 按 RTT、丢包、负载进行动态调度和 Relay 容量控制。
- 多 Hub、跨区域冗余、公共多租户 Relay。
- DERP-like 用户态流量中继协议。
- Relay 转发业务探测、流量统计和带宽计费。

主要代码：

```text
cmd/relay-agent/main.go
internal/relayagent/
internal/app/service.go
db/migrations/000004_add_relay_mode.up.sql
db/queries/relays.sql
```

## 2. 当前 MVP 架构

```mermaid
flowchart LR
    Admin["管理员"] --> Controller["Controller"]
    Controller --> RelayDB["relays / peer_paths"]
    RelayAgent["sdwan-relay-agent"] --> Controller
    RelayAgent --> WG["sdwan-relay WireGuard"]
    ClientA["客户端 A"] --> WG
    ClientB["客户端 B"] --> WG
    Main["主站点"] --> WG
```

Relay 是每个账户独立配置的逻辑节点：

- Relay 保存账户 ID、公钥、公网 endpoint、虚拟 IP 和状态。
- Relay Token 只允许该 Relay 拉取所属账户 peer。
- 同一账户可有多个活动 Relay；活动表示已登记并允许作为候选，不代表承载业务。
- 多 Relay 时 Controller 下发候选探测 Peer，只有当前路径拥有业务 AllowedIPs；切换到不同 Relay ID 也执行双端确认。

健康状态按控制面与数据面拆分：`offline` 表示心跳过期，`degraded` 表示接口/同步/错误状态异常，`awaiting_data_plane` 表示控制面已同步但尚未观察到近期真实 WireGuard 握手，`healthy` 则要求以上均正常且最近 120 秒至少有一个 Peer 握手。握手只能证明 WireGuard 对端有响应，不能证明任意用户业务端到端可达；Agent 的本地路径验证仍是业务切换的最终依据。

故障策略：`auto` 模式发现 Relay 健康失效时，在下一次 Controller Poll 协调中将期望路径转回 direct，并由两端后续 Poll/Netmap 应用完成收敛；它会跳过 Relay 最短驻留等待，但不是零中断切换。若 direct 也不可达，网络仍会中断。`relay` 强制模式保持 fail-closed，不把业务 AllowedIPs 静默放回 direct。`direct` 模式下 Relay 仅作为无业务路由的探测候选。

## 3. 控制流程

### 3.1 创建 Relay

管理员提交：

```text
name
region（可选）
priority（数值越小越优先）
public_key
endpoint
virtual_ip（自动从 100.254.253.1 开始分配，也可显式指定）
```

Controller 返回 Relay 元数据和明文 `relay_token`。数据库只保存 Token hash。

### 3.2 启用 Relay

- 启用 Relay 不会禁用同账户其他 Relay；多个活动节点共同构成候选池。
- 停用最后一个健康 Relay 时，如果账户处于自动或强制 Relay 模式，Controller 会拒绝停用，避免管理员误操作造成网络中断。
- 管理员修改区域/优先级后，Controller 重新评估候选并递增 Netmap 版本。
- Relay 状态变为 `active`。
- 启用 Relay 节点不会自动切换账户流量。
- 只有 `relay` 套餐具备 `enable_self_relay` 能力。

### 3.3 Relay Agent 同步

默认每 5 秒：

```text
GET /api/v1/relays/peers
  -> 返回账户内所有活动设备
  -> 主站点 peer 同时携带已批准子网 CIDR
  -> wg set sdwan-relay peer ... allowed-ips ...
POST /api/v1/relays/heartbeat
```

### 3.4 客户端下发

自动或强制 Relay 模式下客户端 netmap：

- `Peers` 包含直连和所有活动 Relay 候选。
- Relay 候选各自保留 Relay 虚拟 IP `/32` 用于 WireGuard 探测；业务 `/32` 和子网只分配给当前路径拥有者。
- Relay ID 与路径 generation 一起下发；Agent 回报实际承载业务的 Relay ID，Controller 验证双方目标一致后才完成切换。
- 非主站点客户端还会把已批准子网路由指向 Relay。
- 客户端使用 Relay 固定公网 endpoint 和 `PersistentKeepalive=25`。

这意味着账户内流量都先进入 Relay，再由 Relay 宿主机转发到目标 peer。

## 4. Relay 宿主机要求

当前 Relay Agent 只负责动态维护 WireGuard peer，不负责自动完成全部宿主机网络初始化。

宿主机需要预先具备：

- Linux 和 WireGuard 工具 `wg`。
- 已创建并启动的 `sdwan-relay` 接口。
- 固定公网 UDP 端口和防火墙放行。
- 正确的 Relay 私钥、公钥和公网 endpoint。
- 接口 Address 必须与 Controller 分配给该 Relay 的虚拟 IP 一致；同账户 Relay 虚拟 IP 不重复。
- `net.ipv4.ip_forward=1`。
- 允许 `sdwan-relay -> sdwan-relay` 的 peer 间转发规则。
- 如需访问主站点 LAN，需保证相关 CIDR 路由和 FORWARD 规则正确。

示意规则需要结合发行版防火墙调整：

```bash
sysctl -w net.ipv4.ip_forward=1
iptables -A FORWARD -i sdwan-relay -o sdwan-relay -j ACCEPT
```

Relay 转发 overlay 流量通常不需要对 overlay 地址做 NAT；访问实际 LAN 时，NAT 是否发生应由主站点子网网关策略决定。

## 5. 配置示例

`/etc/sdwan/relay-agent.json`：

```json
{
  "controller_url": "https://controller.englishlisten.cn",
  "relay_token": "relay-token-from-controller",
  "interface_name": "sdwan-relay",
  "sync_interval_seconds": 5,
}
```

运行：

```bash
sudo sdwan-relay-agent --config /etc/sdwan/relay-agent.json
```

## 6. 与发现服务的区别

| 项目 | 发现服务 | Relay 服务 |
|---|---|---|
| 主要目的 | 观察真实 endpoint | 转发客户端业务流量 |
| 范围 | 全平台公共 Bootstrap | 单账户 Relay |
| 数据面转发 | 不是主要职责 | 是 |
| Token | 全局 Bootstrap Token | 每个 Relay 独立 Token |
| 客户端配置 | 附加固定 Bootstrap peer | 自动模式下与直连 peer 同时保留 |
| 直连失败处理 | 提供 endpoint | Controller 状态机自动切换 |

## 7. 当前风险

- 健康排序尚未使用 RTT、丢包、带宽和 Relay 负载数据。
- 候选失效冷却是固定 5 分钟，尚无后台持续重探和容量调度。
- Relay Agent 复用了 Bootstrap 的 `WGManager`，日志和错误命名仍带 bootstrap 语义。
- 仓库提供 Linux amd64 Relay Agent 安装脚本和 systemd unit；WireGuard 接口、密钥、系统路由和防火墙仍需预先配置。
- 没有带宽、连接数、丢包、延迟和流量统计。
- 没有对恶意 peer、AllowedIPs 冲突和资源耗尽做完善防护。

## 8. 建议的正式实现路线

第一阶段：把现有 MVP 工程化。

- 增加 `sdwan-relay-agent.service` 和安装脚本。
- 自动检查 IP forwarding、防火墙和 WireGuard 接口。
- 增加 Relay 健康状态和心跳超时。
- Controller 在 Relay 不健康时拒绝开启模式或自动恢复直连 netmap。

第二阶段：增强现有 fallback。

- 增加主动连通性探测、延迟和丢包指标。
- 增加 Relay 故障时的紧急回直连策略。

后续运营能力（多 Relay 基础池和双端切换已在 v1.2.10 实现）：

- Relay 注册区域、容量和公网质量。
- 按 RTT、丢包和容量选择 Relay。
- 增加限速、流量统计、告警和审计。
