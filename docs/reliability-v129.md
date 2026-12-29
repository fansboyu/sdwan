# v1.2.9 单 Hub 运行与交付加固

## 范围

本版聚焦单企业一个 Linux Hub、员工 Linux/Windows 客户端，不扩展业务出口和多 Hub。
保留旧 Admin Token 入网接口兼容性，但向导、安装提示和 Windows 托盘默认使用独立一次性凭证。
撤销未使用凭证不等于停用已注册设备，后者应在设备列表暂停或删除。

## 运行行为

- agent.json 使用同目录临时文件、同步写入、原子替换。配置更新持有 OS 文件锁并比较 revision，
  冲突返回错误，调用方应重新读取。同步结果只更新运行字段，不覆盖并发修改的用户路由设置。
- Linux/Windows 已入网设备可用最近成功应用的 Netmap 启动。失联时不清空隧道；
  sync_state、last_sync_at、last_apply_at 区分控制同步与配置应用，不代表业务探测成功。
- 收到 401/403 后记录 revoked 并清理 Linux 隧道或关闭 Windows userspace tunnel。
  Controller 失联时无法即时撤销，界面中的暂停状态是期望状态，实际清理须等待设备或 Hub 成功同步。
  旧版客户端没有新清理行为，不能当作已升级客户端验收。
- Linux 恢复缺失的、保存在 SubnetGateways 的 LAN 转发/NAT 规则；不自动接管错误出接口。
  WireGuard 或防火墙规则被删除后，下次同步检查并恢复。业务出口规则不属于本版加固范围。
- 真实 Overlay 验证失败不再仅因旧握手存在而压制故障处理。恢复直连仍保留观察期。
- 新建链路代次高于旧应用报告；修复历史代次倒退。仅接受该设备所属当前链路、当前代次的上报。

## 管理员和员工操作

1. Linux 安装后，用独立凭证注册，运行 sdwan-agent doctor；必要时用 subnet-gateway enable 登记 LAN 网段。
2. 在部署向导确认 Hub、批准路由，再在「内网服务」登记资源名称和私网 IPv4:端口。
3. 资源目录是网络级共享清单，不是资源 ACL；移出目录不会撤销底层路由或连接。
   未批准或已停用的路由资源不下发给员工。仍需以网络/主机防火墙控制实际端口访问。
4. 员工可运行 sdwan-agent resources；Windows 使用 sdwan-service resources。
   执行 verify-lan --target IP:PORT 检查实际路由和 TCP，并向管理台上报。Windows 通过 Find-NetRoute 检查。
5. sdwan-agent diagnose --target IP:PORT --out support.json 生成结构化脱敏报告；
   Windows 托盘高级菜单可导出 support.json。报告不附带原始配置、Token、密钥、命令输出。
   新报告不包含资源地址和主机标识，但仍应在分享前审阅运行信息。

## 安装和升级

安装脚本要求下载目录中存在 SHA256SUMS，校验文件和二进制版本。替换前保留 .previous 文件。
校验和验证下载完整性，不替代发布签名。下载目录须同步发布产物，不能只提升推荐版本。
Windows 安装包仍需自行提供 Wintun、签名和真实机器验收，本版不声称完成签名。

Controller 使用同一 Compose 项目和数据库卷，两个不同的发行目录：

~~~sh
sudo bash deploy/upgrade-controller.sh /opt/sdwan-old /opt/sdwan-new existing-project compose.production.yml
~~~

脚本备份数据库、环境文件并标记旧镜像，先构建再切换，使用 /readyz 检查。
迁移未改变版本时支持自动回退镜像；迁移已改变版本时不盲目回退旧程序。
先保留新写入、确认备份时间和业务停机后，可显式恢复数据库：

~~~sh
sudo bash deploy/rollback-controller.sh /opt/sdwan-old existing-project /opt/sdwan-old/backups/TIMESTAMP --restore-database
~~~

这会停止 Controller/Web，另存当前数据库，再恢复备份；备份之后的改动不保留在运行数据库中。
不要在未确认停机窗口时使用。此版本新增 000018_resources；旧程序不保证能读取未来迁移版本。

## 验证与限制

- go test ./...；go test -race ./internal/agent ./internal/app。
- Windows amd64 编译服务、托盘、Agent；这不等于真实 Windows GUI/休眠/网络切换验收。
- simulation/test-reliability.ps1：Controller 中断、缓存 Hub 重启、规则恢复、暂停/恢复设备、目录和诊断。
- simulation/office-smoke.mjs：一次性凭证、撤销、生命周期 API。
- simulation/relay-failover.ps1：相同 LAN HTTP 服务上的断直连、中继切换、直连恢复、中继停止。
- simulation/prepare-migration-test.sh 用独立测试库演练 17→18；备份恢复到 17 后应再次验证迁移及账户保留。
- GitHub Actions 在干净环境测试、审计、构建。标签任务打包 Linux amd64/arm64 和 Windows 二进制及校验和，
  通过后产物在 Actions artifacts 和 GitHub Release 中，不自动改公网下载目录或生产服务器。

仍需后续真实多网络/Windows 硬件验收、签名分发和长期运行观测。本版不加入 SSO、细粒度资源 ACL、
组织架构、多 Hub 或公共 Relay 池，不应宣传为完整零信任平台。
