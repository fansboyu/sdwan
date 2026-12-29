# 指定业务出口（单 Linux Hub）

## 分组策略（推荐）

企业端「业务出口」中添加策略，填写组名、设备、目标、探测 TCP 端口、主线路和可选备用线路。
每条策略独立保存一组设备 ID，同名组不会自动关联。单企业最多 16 条，保存即下发。
仅设备组授权，不是员工身份认证。不要同时启用旧版全企业外部路由。

1. Controller 应用迁移 000017。GET /admin/egress 读策略和最近回报，PUT /admin/egress
   提交 revision 和完整 policies 列表，过期版本须刷新。清空列表撤销全部。
2. 在 Linux Hub 开启 IPv4 转发、安装 iproute2、iptables 和 iptables-restore。
   在 /etc/sdwan/egress-lines.json 中配置本地线路白名单，文件仅允许管理员修改。例如：

~~~json
{
  "wan": {"interface":"eth0", "mark":0},
  "dedicated": {"interface":"eth1", "mark":173}
}
~~~

3. 线路须已有路由和回程。mark 0 使用普通路由；非零标记由站点管理员预配策略路由，
   例如确保标记 173 经已有路由表 173 走 eth1。核对与现有 VPN、QoS 和防火墙标记的冲突。
   实验拓扑示例见 simulation/lines.sh。此功能不建立国际线路。
4. Hub 每次轮询重新解析 IPv4，检查地址、绑定出接口和标记探测 TCP，选取第一条能连通
   所有解析地址的线路。应用 SDWAN_EXIT 链后下次轮询回报结果，Controller 据此更新
   组内设备 Netmap。来源设备由 Overlay IP 匹配，其他设备即使自行添加目标路由也会被 Hub 拒绝。
   主线路恢复后新连接优先使用主线路，旧连接可能需要重建。
5. Relay 模式要求升级自建 Linux Relay Agent，保留转发能力并预留规则优先级 13079、
   表 51879、协议号 197。只匹配中继接口入站流量，目的 /32 指向 Hub，不在 Relay 做业务 NAT。
   单网络命名空间只部署一套此类 Relay。

### 适用边界

- 解析使用 Hub DNS，不接管客户端 DNS，也不是应用层代理。最多 16 个 IPv4；所有端口共用路径。
  客户端 DNS 返回不同地址、CDN 漂移、AAAA、首次解析及策略更新的收敛窗口可能走本地。
  不适合作为强制全端防泄漏方案。
- 双线失败时保留已下发目标并在 Hub 阻断。解析失败保留同代上次已知 IP 并阻断；
  冲突的共享 IP 会阻断相关策略。未下发的地址无此保障。回报时间仅代表 Hub 最近上报。
- 内网访问仍走原有 LAN 路由。撤销后允许本地直出。禁用或替换 Hub 前要先清空策略并等待其应用。

### 双线路 Docker 回归

以已正常运行、内网 HTTP 已批准、路径模式为 direct 的 sdwan-lab 为基础：

~~~powershell
$files = @('-p','sdwan-lab','-f','docker-compose.yml','-f','docker-compose.simulation.yml','-f','docker-compose.simulation-egress.yml','-f','docker-compose.simulation-relay.yml','-f','docker-compose.simulation-lines.yml')
docker compose @files build controller business ordinary
docker compose @files up -d --no-deps --no-build controller
docker compose @files up -d --no-deps --no-build main-hub branch-east lab-relay business ordinary backup-gateway
~~~

在企业端仅添加一条策略：组名 Design，设备 branch-east，目标 office.demo.test，端口 8080，
主线路 wan，备用 dedicated。待 Relay 健康且 Hub 回报正常后运行
`powershell -NoProfile -File simulation/test-lines.ps1`。脚本对实验 Hub 注入探测失败，
检查来源 .2 → .4 → 超时 → .2，最后强制中继并阻断直连，退出时恢复 direct。
普通目标 .20 的来源应始终是 .3，LAN HTTP 仍可用。

## 旧版全员固定地址（单 Hub，直连）

员工端将批准的单个外部 IPv4 作为 /32 交给 WireGuard。Linux Hub 按已有路由转发，
对来自企业 Overlay、发往该目标且经指定接口出去的流量做 MASQUERADE。
不创建上游隧道，不改默认路由和 DNS。企业出口设备仍需把此流量送到预期线路。

## 操作

1. 更新 Linux Hub Agent 和员工 Agent。确认 Hub 是主站点且已同步。先在 Hub
   用 ip route get 检查目标，确认实际出口及回程。不要选择控制器、Hub 公网或中继地址。
2. 企业控制台「业务出口」输入固定 IP，在 Hub 执行生成的命令。
   可加 --out-interface 指定预期接口，不匹配时会拒绝，不会强制选路。
3. 刷新页面，确认目标、发布设备与出口后批准。员工同步后，用目标服务日志验证来源。
4. 先在控制台撤销批准，等待员工路由撤回，再在 Hub 执行 disable 删除 NAT 和转发规则。

示例仅使用文档地址：

~~~sh
sudo sdwan-agent business-egress enable --target 198.51.100.10
sudo sdwan-agent business-egress status --target 198.51.100.10
sudo sdwan-agent business-egress disable --target 198.51.100.10
~~~

面向整个企业、同一 IP 全端口。页面按外部 /32 分类，也会列出历史外部主机路由。
不是强制访问控制，撤销后可从本地访问。域名多 IP、IPv6、按员工授权均不在本版范围。
Hub 重启或防火墙重载后检查 status，规则缺失时重新 enable。变更出口接口先撤销并清理。
旧版固定地址不自动管理 Relay 主机路由。公网前需验证真实线路出口 IP。

## Docker 复测

前提：sdwan-lab 基础实验已运行，Controller 端口 18181，主站点 LAN
192.168.250.0/24 已批准，使用直连，10.254.10.6 可供 branch-east 使用。
以下操作重建实验 Hub 和分支，保留其配置卷。不要在生产项目运行。

~~~powershell
$files = @('-p','sdwan-lab','-f','docker-compose.yml','-f','docker-compose.simulation.yml','-f','docker-compose.simulation-egress.yml')
docker compose @files build business ordinary
docker compose @files up -d --no-deps --no-build main-hub branch-east business ordinary
powershell -NoProfile -File simulation/test-egress.ps1
~~~

隔离网络中，198.51.100.10 是指定业务，.20 是普通目标。
预期业务 HTTP 来源按待批准、已批准、撤销依次为 .3、.2、.3；
普通目标始终为 .3，内网 HTTP 可访问，分支默认路由保持不变。
