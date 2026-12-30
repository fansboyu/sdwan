<script setup>
import { externalHost } from './egress.js'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { recent, enrollmentState } from './office.js'
import { CheckCircle2, Clipboard, Clock, KeyRound, Server, ShieldCheck, Waypoints } from '@lucide/vue'
import { locale, translate as tr } from './i18n.js'

const props = defineProps({ account: Object, apiBase: String, headers: Object })
const emit = defineEmits(['navigate'])
const issued = ref(null)
const owner = ref('')
const purpose = ref('client')
const now = ref(Date.now())
const timer = setInterval(() => { now.value = Date.now() }, 5000)
onUnmounted(() => clearInterval(timer))
const validCIDR = computed(() => approved.value[0]?.cidr || '192.168.50.0/24')
const controller = new URL(props.apiBase || location.origin, location.origin).origin
const items = ref([])
const verifications = ref([])
const message = ref('')
const error = ref('')
const busy = ref(false)
const hub = computed(() => props.account.main_site)
const hubOnline = computed(() => {
  return recent(hub.value?.last_seen_at, now.value)
})
const approved = computed(() => (props.account.subnet_routes || []).filter((route) =>
  !externalHost(route) && route.device_id === hub.value?.id && route.approved && route.advertised && route.status === 'active'))
const hubRoutes = computed(() => (props.account.subnet_routes || []).filter((route) =>
  !externalHost(route) && route.device_id === hub.value?.id && route.advertised))
const gatewaySummary = computed(() => {
  if (!hub.value) return '等待设置主站点'
  if (!hubRoutes.value.length) return '等待主站点发布 LAN 路由'
  if (hubRoutes.value.some((route) => !route.approved || route.status !== 'active')) return '路由尚未全部批准'
  if (hubRoutes.value.some((route) => !route.gateway_checked_at)) return '等待 Hub 上报转发检查'
  if (hubRoutes.value.some((route) => !route.gateway_enabled || route.gateway_error)) return 'Hub 转发配置异常'
  const probes = hubRoutes.value.flatMap((route) => {
    try { return JSON.parse(route.gateway_service_status || '[]') } catch { return [] }
  })
  if (probes.some((probe) => !probe.reachable)) return '有 LAN TCP 服务探测失败'
  if (!probes.length) return '转发已就绪，尚无 TCP 服务探测'
  return 'Hub 转发与 TCP 服务探测正常'
})
function routeHealth(route) {
  if (!route.approved || route.status !== 'active') return '待审批'
  if (!route.gateway_checked_at) return '等待 Hub 检查'
  if (!route.gateway_enabled || route.gateway_error) return '转发配置异常'
  let probes = []
  try { probes = JSON.parse(route.gateway_service_status || '[]') } catch {}
  if (probes.some((probe) => !probe.reachable)) return 'TCP 探测失败'
  return probes.length ? 'TCP 探测通过' : '等待 TCP 服务探测'
}

async function request(path = '', method = 'GET') {
  const response = await fetch(`${props.apiBase}/admin/enrollments${path}`, {
    method, headers: { ...props.headers, 'Content-Type': 'application/json' }, cache: 'no-store',
    body: method === 'POST' ? JSON.stringify({owner:owner.value.trim(), purpose:purpose.value}) : undefined,
  })
  if (!response.ok) throw new Error(tr(response.status === 404 ? '凭证已不处于可撤销状态，请刷新。' : '无法操作入网凭证，请重试。'))
  return response.status === 204 ? null : response.json()
}

async function run(action) {
  busy.value = true
  error.value = ''
  message.value = ''
  try { await action() } catch (err) { error.value = err.message } finally { busy.value = false }
}

function issue() {
  return run(async () => {
    issued.value = await request('', 'POST')
    owner.value = ''
    items.value = await request()
  })
}

function revoke(item) {
  return run(async () => {
    await request('/' + encodeURIComponent(item.id), 'DELETE')
    if (issued.value?.enrollment.id === item.id) issued.value = null
    items.value = await request()
  })
}

async function copy() {
  try {
    await navigator.clipboard.writeText(issued.value.token)
    message.value = tr('已复制')
  } catch {
    error.value = tr('无法写入剪贴板，请手动复制。')
  }
}

function status(item) {
  return enrollmentState(item, now.value)
}
const date = (value) => new Date(value).toLocaleString(locale.value === 'en' ? 'en-US' : 'zh-CN')
async function refreshRecords() {
  items.value = await request()
  if (issued.value && !items.value.some(item => item.id === issued.value.enrollment.id && status(item)==='可使用')) issued.value = null
}
function loadVerifications() {
  return run(async () => {
    const response = await fetch(`${props.apiBase}/admin/lan-verifications`, { headers: props.headers, cache: 'no-store' })
    if (!response.ok) throw new Error(tr('无法读取员工端验证结果。'))
    verifications.value = await response.json()
  })
}
onMounted(async () => {
  await run(async () => { items.value = await request() })
  await loadVerifications()
})
</script>

<template>
  <section class="content-section setup">
    <div class="section-heading"><div><h2>{{ tr('部署进度') }}</h2></div></div>
    <ol class="steps">
      <li><Server :size="20" /><div><strong>{{ tr('主站点 Hub') }}</strong><span>{{ tr(hubOnline ? '已上线' : hub ? '近期未上报' : '待设置') }}<template v-if="hub"> · {{ hub.hostname }}</template></span></div><button class="text-action" @click="emit('navigate', 'devices')">{{ tr('查看设备') }}</button></li>
      <li><Waypoints :size="20" /><div><strong>{{ tr('批准内网路由') }}</strong><span>{{ approved.length ? `${approved.length} ${tr('条已生效')}` : tr('待批准') }} · {{ tr(gatewaySummary) }}</span><span v-for="route in hubRoutes" :key="route.id"><code>{{ route.cidr }}</code> · {{ tr(routeHealth(route)) }}</span></div><button class="text-action" @click="emit('navigate', 'routes')">{{ tr('查看路由') }}</button></li>
      <li><ShieldCheck :size="20" /><div><strong>{{ tr('员工端访问验证') }}</strong><span>{{ tr(!verifications.length ? '待验证 · Hub 探测不等于员工端可达' : verifications[0].reachable ? '最近一次员工端 TCP 探测通过' : '最近一次员工端 TCP 探测未通过') }}</span><span v-if="verifications.length">{{ verifications[0].device }} · {{ verifications[0].target }} · {{ date(verifications[0].checked_at) }}</span></div><button class="text-action" :disabled="busy" @click="loadVerifications">{{ tr('刷新结果') }}</button></li>
    </ol>
    <details v-if="verifications.length" class="setup-commands">
      <summary>{{ tr('按员工设备与目标查看最近结果') }}（{{ verifications.length }}）</summary>
      <p v-for="row in verifications" :key="row.device_id + row.target">{{ row.device }} · {{ row.target }} · {{ tr(row.reachable ? 'TCP 可达' : 'TCP 失败') }} · {{ date(row.checked_at) }}</p>
    </details>
    <details class="setup-commands">
      <summary>{{ tr('Linux Hub 与员工端验收命令') }}</summary>
      <p>{{ tr('示例网段和目标请按实际环境核对。每台设备单独创建凭证，注册后仍需管理员指定主站点。') }}</p>
      <ol>
        <li>{{ tr('在 Linux 安装 Agent，创建一次性凭证后注册，再启动服务。') }}<pre><code>sudo sdwan-agent register --controller {{ controller }} --enrollment-token TOKEN
sudo systemctl enable --now sdwan-agent</code></pre></li>
        <li>{{ tr('在「成员设备」设为主站点，发布网段并开启转发，再到「网关与路由」批准。') }}<pre><code>sudo sdwan-agent routes add {{ validCIDR }}
sudo sdwan-agent subnet-gateway enable --lan-cidr {{ validCIDR }}</code></pre></li>
        <li>{{ tr('使用已入网的 Linux 员工节点验证目标 TCP 端口。') }}<pre><code>sudo sdwan-agent verify-lan --target 192.168.50.10:443</code></pre></li>
      </ol>
    </details>
  </section>
  <p class="access-boundary-note">{{ tr('当前账号内设备默认互通；路由审批控制是否下发网段，不是逐员工访问授权。敏感网络请先使用网络侧防火墙限制来源。') }}</p>
  <section class="content-section setup">
    <div class="section-heading"><div><h2>{{ tr('一次性设备入网凭证') }}</h2><p>{{ tr('仅用于注册一台设备，30 分钟后失效。') }}</p></div><button class="action-button primary" :disabled="busy" @click="issue"><KeyRound :size="17" /> {{ tr('创建凭证') }}</button></div>
    <p v-if="error" role="alert">{{ error }}</p><p v-if="message" role="status">{{ message }}</p>
    <div class="fields">
      <label>{{ tr('用途') }} <select v-model="purpose"><option value="client">{{ tr('员工设备') }}</option><option value="hub">{{ tr('主站点部署') }}</option></select></label>
      <label>{{ tr('归属备注') }} <input v-model="owner" maxlength="64" :placeholder="tr('员工姓名或站点名称')" /></label>
      <button class="text-action" :disabled="busy" @click="run(refreshRecords)">{{ tr('刷新记录') }}</button>
    </div>
    <div v-if="issued && status(issued.enrollment)==='可使用'" class="credential">
      <strong>{{ tr('仅在本次显示') }}</strong><code>{{ issued.token }}</code>
      <button class="mini-action" @click="copy"><Clipboard :size="16" /> {{ tr('复制') }}</button>
      <button class="text-action" @click="issued = null">{{ tr('隐藏') }}</button>
    </div>
    <ul class="issued-list">
      <li v-for="item in items" :key="item.id">
        <span><CheckCircle2 v-if="item.used_at" :size="16" /><Clock v-else :size="16" /> {{ tr(status(item)) }}</span>
        <span>{{ tr(item.purpose === 'hub' ? '主站点部署' : '员工设备') }} · {{ item.owner || tr('未备注') }} · {{ item.registered_name || item.id.slice(-6) }} · {{ item.used_at ? date(item.used_at) + ' ' + tr('使用') : date(item.expires_at) + ' ' + tr('到期') }}</span>
        <button v-if="status(item) === '可使用'" class="mini-action" :disabled="busy" @click="revoke(item)">{{ tr('撤销') }}</button>
      </li>
    </ul>
    <p v-if="!items.length && !busy && !error" class="table-empty">{{ tr('暂无入网凭证') }}</p>
  </section>
</template>

<style scoped>
.steps,.issued-list { list-style:none; padding:0; margin:0; }
.steps li,.issued-list li { display:grid; grid-template-columns:auto minmax(0,1fr) auto; gap:12px; align-items:center; padding:14px 0; border-top:1px solid var(--console-border); }
.steps li > div { display:grid; gap:4px; }
.steps span,.issued-list span { color:var(--console-muted); font-size:14px; }
.issued-list span,.action-button,.mini-action { display:inline-flex; align-items:center; gap:7px; }
.credential { display:flex; flex-wrap:wrap; align-items:center; gap:10px; margin:12px 0; padding:12px; border:1px solid var(--console-border); border-radius:6px; }
.credential code { overflow-wrap:anywhere; min-width:0; }
.section-heading { flex-wrap:wrap; }
.fields {display:flex;align-items:center;gap:16px;flex-wrap:wrap;margin:14px 0}
.fields input,.fields select {font:inherit;color:var(--console-text);background:var(--console-side);padding:8px;max-width:100%;border:1px solid var(--console-border);border-radius:6px}
.issued-list span,.setup-commands p {overflow-wrap:anywhere}
.issued-list span:nth-child(2) {display:block}
.setup-commands { border-top:1px solid var(--console-border); padding-top:14px; }
.setup-commands summary { cursor:pointer; }
.setup-commands pre { overflow-x:auto; font-size:13px; }
</style>
