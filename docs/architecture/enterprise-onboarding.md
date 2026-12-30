# Enterprise onboarding

## v1.2.7 升级说明

正式 v1.2.6 在迁移 15 基础上执行 16。升级前备份数据库，确认存在
`device_enrollments`、`employee_lan_verifications` 以及 `peer_paths.endpoint_trial`。
部分实验分支将编号 13、14 用于公共 Relay 和诊断，并非正式迁移。
这些库需先单独核对和补齐正式表结构，不能只修改版本号。

部署向导中的用途、归属为管理员备注，不会自动授予 Hub 身份或访问权限。
凭证消费后记录实际主机名。成员设备可暂停、恢复普通客户端；暂停阻止后续
设备 API 请求，各节点需完成同步才能撤下旧 Peer。暂停不是离线即时断开。
已永久离职的员工应删除设备并撤销未使用的入网凭证。

员工端仍需主动运行验收命令。向导展示最近 20 个设备与目标组合，结果为历史观测。
Windows 托盘的「从剪贴板入网」对应旧版 Join from Clipboard。
本地实验库运行时可设置 LAB_ADMIN_PASSWORD，执行 `node simulation/office-smoke.mjs`
验证凭证、暂停和恢复；脚本会创建并删除一个测试设备，保留凭证记录。

自动模式中，进入直连可疑状态后，若双方都新上报了当前代次失败，
可疑等待期从 30 秒缩至 10 秒。该时间不包括故障发现、候选准备及配置应用。

In the enterprise console, open the deployment wizard. Issue a 30-minute
single-use credential for each device. The credential is displayed only on
creation. Revoke an unused credential if it is no longer needed. Revocation
does not remove a device that already enrolled; use the device page for that.

Linux registration accepts `--enrollment-token`. The existing Windows tray
can paste the same credential via Join from Clipboard. The registration API
still accepts legacy admin credentials for existing automation, but the
enterprise settings no longer display the admin session token.

Set a registered Linux device as the Hub. Enable LAN forwarding there and
approve the announced prefix in the enterprise console. To verify an actual
TCP service from an enrolled Linux employee device, run:

```bash
sudo sdwan-agent verify-lan --target 192.168.50.10:443
```

The command checks that the system routes the target through the NexSpoke
interface, attempts a TCP connection and reports its result with the device
credential. Refresh the result in the wizard. This is a timestamped TCP
observation for one device and target, not proof that the application works
for everyone. Hub probes and Overlay verification are separate signals.
