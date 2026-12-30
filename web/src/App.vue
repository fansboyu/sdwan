<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { locale, translate as tr } from './i18n.js'
import { appliedGeneration, overlayStatus } from './path-status.js'
import { ArrowLeftRight, ClipboardList, GitFork, LayoutDashboard, Monitor, Moon, Radio, RefreshCw, Server, Settings, Sun, UserPlus } from '@lucide/vue'
import EnterpriseWorkspace from './EnterpriseWorkspace.vue'
import Onboarding from './Onboarding.vue'
import ResourceDirectory from './ResourceDirectory.vue'
import EgressPolicies from './EgressPolicies.vue'
import { Globe } from '@lucide/vue'
import { externalIPv4, externalHost } from './egress.js'

const apiBase = import.meta.env.VITE_API_BASE_URL || ''
const theme = ref(localStorage.getItem('theme') || 'light')
const adminToken = ref(localStorage.getItem('admin_token') || '')
const user = ref(null)
const account = ref(null)
const authMode = ref('login')
const email = ref('')
const password = ref('')
const emailCode = ref('')
const emailCodeSending = ref(false)
const emailCodeCooldown = ref(0)
const devices = ref([])
const deviceQuery = ref('')
const visibleDevices = computed(() => devices.value.filter(d => [d.hostname,d.virtual_ip,d.os,d.client_version].some(value => String(value||'').toLowerCase().includes(deviceQuery.value.trim().toLowerCase()))))
const selectedDevice = ref(null)
const error = ref('')
const relayForm = ref({ name: '', region: '', priority: 100, public_key: '', endpoint: '', virtual_ip: '' })
const relayToken = ref('')
const relayInstallCommand = 'curl -fsSL https://controller.englishlisten.cn/downloads/v1.2.12/install-relay.sh | sudo sh'
const activeView = ref('overview')
const targetIP = ref('')
const lastDashboardRefresh = ref(null)
const dashboardRefreshError = ref('')
let dashboardRefreshTimer = 0
let dashboardRefreshing = false
const visibleRoutes = computed(() => (account.value?.subnet_routes || []).filter(route =>
  externalHost(route) === (activeView.value === 'egress')))

const enterpriseNavigation = [
  { id: 'overview', label: '网络总览', icon: LayoutDashboard },
  { id: 'onboarding', label: '部署向导', icon: ClipboardList },
  { id: 'routes', label: '网关与路由', icon: GitFork },
  { id: 'egress', label: '业务出口', icon: Globe },
  { id: 'services', label: '内网服务', icon: Server },
  { id: 'devices', label: '成员设备', icon: Monitor },
  { id: 'paths', label: '连接诊断', icon: ArrowLeftRight },
  { id: 'relays', label: 'Relay', icon: Radio },
  { id: 'settings', label: '企业设置', icon: Settings },
]

const pageMeta = {
  egress: ['业务出口', '指定 IPv4 的全部端口经主站点转发，其他公网流量和 DNS 保持本地设置。'],
  overview: ['网络总览', '企业网络运行状态与关键链路'],
  onboarding: ['部署向导', '主站点、内网路由与员工接入'],
  devices: ['成员设备', '管理当前网络中的设备和主站点'],
  routes: ['网关与路由', '检查网关状态、审批 LAN 路由并查看服务探测'],
  services: ['内网服务', '查看主站点网关上报的 TCP 探测结果'],
  paths: ['连接诊断', '查看直连与 Relay 候选、当前路径和切换状态'],
  relays: ['Relay', '管理企业自建 Relay 和账户路径模式'],
  settings: ['企业设置', '查看地址池和设备入网凭证'],
}

function navigate(view) {
  activeView.value = view
  error.value = ''
  selectedDevice.value = null
}

async function refreshDashboard() {
  error.value = ''
  await loadDashboard()
}

const messages = {
  zh: {
    title: 'NexSpoke 控制器',
    emailOnly: '仅支持邮箱注册和登录',
    login: '登录',
    register: '注册',
    logout: '退出',
    email: '邮箱',
    password: '密码',
    passwordHint: '至少 8 位',
    authFailed: '认证失败',
    accountTitle: '账号网络',
    accountDesc: '第一版取消区域概念。每个账号默认获得一个 100.64.0.0/10 下的独立 /24 地址池，设备直接加入账号网络。',
    enrollmentToken: '设备入网 Token',
    tokenNote: '当前版本 Admin Token 同时作为设备首次入网 Token。设备注册成功后会获得独立 Device Token，后续轮询和网络视图不依赖 Admin Token。',
    addressPool: '地址池',
    devices: '设备',
    netmap: '网络视图',
    close: '关闭',
    deviceList: '设备节点',
    noDevices: '暂无设备',
    deviceDetail: '设备详情',
    hostname: '主机名',
    virtualIP: '虚拟 IP',
    os: '系统',
    arch: '架构',
    status: '状态',
    clientVersion: '客户端版本',
    lastSeen: '最后在线',
    createdAt: '创建时间',
    endpoints: 'Endpoint',
    publicKey: 'WireGuard 公钥',
    role: '角色',
    mainSite: '主站点',
    client: '客户端',
    noMainSite: '尚未设置主站点',
    setMainSite: '设为主站点',
    setMainSiteFailed: '设置主站点失败',
    actions: '操作',
    deleteDevice: '删除',
    confirmDeleteDevice: '确认删除这个设备节点吗？删除后该设备的 Device Token 会失效，需要重新注册。',
    deleteFailed: '删除设备失败',
    switchLanguage: 'English',
  },
  en: {
    title: 'NexSpoke Controller',
    emailOnly: 'Email-only registration and login',
    login: 'Login',
    register: 'Register',
    logout: 'Logout',
    email: 'Email',
    password: 'Password',
    passwordHint: 'At least 8 characters',
    authFailed: 'Authentication failed',
    accountTitle: 'Account Network',
    accountDesc: 'The first release removes regions. Each account receives an isolated /24 pool under 100.64.0.0/10, and devices join the account network directly.',
    enrollmentToken: 'Device Enrollment Token',
    tokenNote: 'In this version, the Admin Token also works as the first-time device enrollment token. Registered devices receive an independent Device Token.',
    addressPool: 'Address Pool',
    devices: 'Devices',
    netmap: 'Netmap',
    close: 'Close',
    deviceList: 'Device Nodes',
    noDevices: 'No devices yet',
    deviceDetail: 'Device Detail',
    hostname: 'Hostname',
    virtualIP: 'Virtual IP',
    os: 'OS',
    arch: 'Arch',
    status: 'Status',
    clientVersion: 'Client Version',
    lastSeen: 'Last Seen',
    createdAt: 'Created At',
    endpoints: 'Endpoint',
    publicKey: 'WireGuard Public Key',
    role: 'Role',
    mainSite: 'Main Site',
    client: 'Client',
    noMainSite: 'No main site selected',
    setMainSite: 'Set Main Site',
    setMainSiteFailed: 'Failed to set main site',
    actions: 'Actions',
    deleteDevice: 'Delete',
    confirmDeleteDevice: 'Delete this device node? Its Device Token will stop working and the device must register again.',
    deleteFailed: 'Failed to delete device',
    switchLanguage: '中文',
  },
}

function t(key) {
  return messages[locale.value][key] ?? tr(key)
}

function toggleLocale() {
  locale.value = locale.value === 'zh' ? 'en' : 'zh'
  localStorage.setItem('locale', locale.value)
}

function setTheme(value) {
  theme.value = value
  localStorage.setItem('theme', value)
}

function authHeaders() {
  return { Authorization: `Bearer ${adminToken.value}` }
}

function formatTime(value) {
  if (!value) return '-'
  return new Date(value).toLocaleString(locale.value === 'en' ? 'en-US' : 'zh-CN')
}

function gatewayServiceProbes(route) {
  try {
    const probes = JSON.parse(route.gateway_service_status || '[]')
    return Array.isArray(probes) ? probes : []
  } catch {
    return []
  }
}

function routeHistory(route) {
  try {
    const history = JSON.parse(route.gateway_history || '[]')
    return Array.isArray(history) ? history.slice(-5).reverse() : []
  } catch {
    return []
  }
}

function gatewayAdvice(route) {
  if (!route.gateway_checked_at) return tr('等待主站点 Agent 上报网关检查结果。')
  if (route.gateway_error?.includes('different LAN interface')) return tr('出口网卡与到 LAN 目标的实际路由网卡不一致；检查 out_interface。')
  if (!route.gateway_enabled) return tr('检查 IPv4 forwarding、WireGuard 接口、出口网卡和转发/NAT 规则。')
  if (!route.gateway_lan_reachable) return tr('网关到 LAN 探测目标不可达；检查目标地址、LAN 网关和本机路由。')
  const failedProbe = gatewayServiceProbes(route).find((probe) => !probe.reachable)
  if (failedProbe) return `${tr('LAN 可达，但服务探测失败；检查服务监听端口与主机防火墙。')} ${failedProbe.target}`
  if (route.gateway_error) return route.gateway_error
  return tr('网关基础转发与已配置服务探测均正常。')
}

function relayHealthLabel(status) {
  return tr(({ healthy: '数据面正常', awaiting_data_plane: '等待真实握手', degraded: '同步/接口异常', offline: '心跳超时' })[status] || '尚未上报状态')
}

function peerPathQuality(path) {
  return (account.value?.path_quality || []).filter((quality) =>
    (quality.device_id === path.main_site_device_id && quality.peer_device_id === path.client_device_id) ||
    (quality.device_id === path.client_device_id && quality.peer_device_id === path.main_site_device_id),
  )
}

function pathVerificationLabel(path) {
  const labels = { verified: '已验证', verifying: '验证中', failed: '探测失败', path_mismatch: '两端路径不一致' }
  return tr(labels[path.verification_state] || '等待 Agent 上报')
}

async function readPayload(response) {
  const text = await response.text()
  if (!text) return {}
  return JSON.parse(text)
}

async function loadMe() {
  if (!adminToken.value) return
  const response = await fetch(`${apiBase}/admin/auth/me`, {
    headers: authHeaders(),
  })
  if (!response.ok) {
    logout()
    return
  }
  const payload = await readPayload(response)
  user.value = payload.user || payload.admin_user
}

async function loadDashboard() {
  if (!adminToken.value || dashboardRefreshing) return
  dashboardRefreshing = true
  try {
    const [accountResp, devicesResp] = await Promise.all([
      fetch(`${apiBase}/admin/account`, { headers: authHeaders(), cache: 'no-store' }),
      fetch(`${apiBase}/admin/devices`, { headers: authHeaders(), cache: 'no-store' }),
    ])
    if (accountResp.status === 401 || devicesResp.status === 401) {
      logout()
      return
    }
    if (!accountResp.ok || !devicesResp.ok) throw new Error(tr('管理数据暂时无法刷新'))
    const nextAccount = await readPayload(accountResp)
    const devicePayload = await readPayload(devicesResp)
    account.value = nextAccount
    devices.value = devicePayload.devices || []
    lastDashboardRefresh.value = Date.now()
    dashboardRefreshError.value = ''
  } catch (err) {
    dashboardRefreshError.value = err.message
    if (!account.value) error.value = err.message
  } finally {
    dashboardRefreshing = false
  }
}

function auditActionLabel(action) {
  return tr(({ 'device.paused': '设备已暂停', 'device.resumed': '设备已恢复', 'device.deleted': '设备已删除',
    'site.main_changed': '主站点已变更', 'route.approved': '路由已批准', 'route.unapproved': '路由已撤销批准',
    'route.disabled': '路由已停用', 'relay.created': 'Relay 已创建', 'relay.enabled': 'Relay 已启用',
    'relay.disabled': 'Relay 已停用', 'relay.priority_updated': 'Relay 优先级已更新',
    'path.mode_changed': '连接模式已变更' })[action] || action)
}

function handleDashboardVisibility() {
  if (document.visibilityState === 'visible' && adminToken.value) loadDashboard()
}

async function submitAuth() {
  error.value = ''
  const path = authMode.value === 'login' ? '/admin/auth/login' : '/admin/auth/register'
  const body = { email: email.value, password: password.value }
  if (authMode.value === 'register') {
    body.email_code = emailCode.value
  }
  const response = await fetch(`${apiBase}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const payload = await readPayload(response)
  if (!response.ok) {
    error.value = tr(payload.error || t('authFailed'))
    return
  }
  adminToken.value = payload.token
  user.value = payload.user || payload.admin_user
  localStorage.setItem('admin_token', payload.token)
  password.value = ''
  emailCode.value = ''
  await loadDashboard()
}

async function sendEmailCode() {
  error.value = ''
  if (!email.value) {
    error.value = tr('请先输入邮箱')
    return
  }
  emailCodeSending.value = true
  const response = await fetch(`${apiBase}/admin/auth/email-code`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: email.value, purpose: 'register' }),
  })
  const payload = await readPayload(response)
  emailCodeSending.value = false
  if (!response.ok) {
    error.value = tr(payload.error || '验证码发送失败，请稍后重试')
    return
  }
  emailCodeCooldown.value = payload.cooldown_seconds || 60
  const timer = window.setInterval(() => {
    emailCodeCooldown.value -= 1
    if (emailCodeCooldown.value <= 0) {
      window.clearInterval(timer)
      emailCodeCooldown.value = 0
    }
  }, 1000)
}

function logout() {
  deviceQuery.value = ''
  adminToken.value = ''
  user.value = null
  account.value = null
  devices.value = []
  selectedDevice.value = null
  lastDashboardRefresh.value = null
  dashboardRefreshError.value = ''
  localStorage.removeItem('admin_token')
}

async function selectDevice(device) {
  const response = await fetch(`${apiBase}/admin/devices/${device.id}`, {
    headers: authHeaders(),
  })
  if (!response.ok) {
    error.value = t('authFailed')
    return
  }
  selectedDevice.value = await readPayload(response)
}

async function togglePause(device) {
  const paused = device.status === 'active'
  if (!confirm(`${tr('确认')} ${tr(paused ? '暂停' : '恢复')} ${device.hostname}? ${tr('配置将在节点同步后更新。')}`)) return
  try {
    const response = await fetch(`${apiBase}/admin/devices/${encodeURIComponent(device.id)}/status`, {
      method:'POST',headers:{...authHeaders(),'Content-Type':'application/json'},body:JSON.stringify({paused}),
    })
    if (!response.ok) throw new Error(tr('设备状态未更新，请检查设备配额和当前状态。'))
    selectedDevice.value = null
    await refreshDashboard()
  } catch (err) { error.value = tr(err.message) }
}

async function deleteDevice(device) {
  error.value = ''
  if (!window.confirm(t('confirmDeleteDevice'))) return
  const response = await fetch(`${apiBase}/admin/devices/${device.id}`, {
    method: 'DELETE',
    headers: authHeaders(),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || t('deleteFailed'))
    return
  }
  if (selectedDevice.value?.device?.id === device.id) {
    selectedDevice.value = null
  }
  await loadDashboard()
}

function roleLabel(role) {
  return role === 'main_site' ? t('mainSite') : t('client')
}

async function setMainSite(device) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/devices/${device.id}/main-site`, {
    method: 'POST',
    headers: authHeaders(),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || t('setMainSiteFailed'))
    return
  }
  if (selectedDevice.value?.device?.id === device.id) {
    selectedDevice.value = await readPayload(response)
  }
  await loadDashboard()
}

function deviceLabel(deviceID) {
  const device = devices.value.find((item) => item.id === deviceID)
  if (!device) return deviceID
  return `${device.hostname} / ${device.virtual_ip}`
}

function subnetGatewayLabel(route) {
  if (!route.gateway_checked_at) return tr('未上报')
  if (route.gateway_enabled && !route.gateway_error && route.gateway_lan_reachable) return tr('网关正常')
  if (route.gateway_enabled) return tr('部分异常')
  return tr('未启用')
}

function subnetGatewayDetail(route) {
  const parts = []
  if (route.gateway_out_interface) parts.push(`${tr('出口')} ${route.gateway_out_interface}`)
  if (route.gateway_route_interface && route.gateway_route_interface !== route.gateway_out_interface) {
    parts.push(`${tr('实际')} ${route.gateway_route_interface}`)
  }
  if (route.gateway_lan_target) {
    parts.push(`${route.gateway_lan_target} ${tr(route.gateway_lan_reachable ? '可达' : '不可达')}`)
  }
  if (route.gateway_error) parts.push(route.gateway_error)
  return parts.join(' · ') || tr('等待主站点上报 subnet-gateway 状态')
}

async function approveSubnetRoute(route, approved) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/subnet-routes/${route.id}/approval`, {
    method: 'POST',
    headers: { ...authHeaders(), 'Content-Type': 'application/json' },
    body: JSON.stringify({ approved }),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || '子网路由审批失败')
    return
  }
  await loadDashboard()
}

async function disableSubnetRoute(route) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/subnet-routes/${route.id}/disable`, {
    method: 'POST',
    headers: authHeaders(),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || '子网路由停用失败')
    return
  }
  await loadDashboard()
}

async function createRelay() {
  error.value = ''
  relayToken.value = ''
  const response = await fetch(`${apiBase}/admin/relays`, {
    method: 'POST',
    headers: { ...authHeaders(), 'Content-Type': 'application/json' },
    body: JSON.stringify(relayForm.value),
  })
  if (response.status === 401) {
    logout()
    return
  }
  const payload = await readPayload(response)
  if (!response.ok) {
    error.value = tr(payload.error || 'Relay 创建失败')
    return
  }
  relayToken.value = payload.relay_token
  relayForm.value = { name: '', region: '', priority: 100, public_key: '', endpoint: '', virtual_ip: '' }
  await loadDashboard()
}

async function copyRelayInstallCommand() {
  try {
    await navigator.clipboard.writeText(relayInstallCommand)
  } catch {
    error.value = tr('无法访问剪贴板，请手动复制部署命令。')
  }
}

async function enableRelay(relay) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/relays/${relay.id}/enable`, {
    method: 'POST',
    headers: authHeaders(),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || 'Relay 启用失败')
    return
  }
  await loadDashboard()
}

async function disableRelay(relay) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/relays/${relay.id}/disable`, {
    method: 'POST',
    headers: authHeaders(),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = tr(payload.error || 'Relay 停用失败')
    return
  }
  await loadDashboard()
}

async function saveRelayPriority(relay) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/relays/${relay.id}/priority`, {
    method: 'PUT',
    headers: { ...authHeaders(), 'Content-Type': 'application/json' },
    body: JSON.stringify({ region: relay.region || '', priority: Number(relay.priority) || 0 }),
  })
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = payload.error || tr('Relay 优先级更新失败')
    return
  }
  await loadDashboard()
}

async function setPathMode(mode) {
  error.value = ''
  const response = await fetch(`${apiBase}/admin/path-mode`, {
    method: 'POST',
    headers: { ...authHeaders(), 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode }),
  })
  if (response.status === 401) {
    logout()
    return
  }
  if (!response.ok) {
    const payload = await readPayload(response)
    error.value = payload.error || '连接模式切换失败'
    return
  }
  await loadMe()
  await loadDashboard()
}

onMounted(async () => {
  await loadMe()
  await loadDashboard()
  dashboardRefreshTimer = window.setInterval(() => {
    if (document.visibilityState === 'visible') loadDashboard()
  }, 15000)
  document.addEventListener('visibilitychange', handleDashboardVisibility)
})

onUnmounted(() => {
  window.clearInterval(dashboardRefreshTimer)
  document.removeEventListener('visibilitychange', handleDashboardVisibility)
})
</script>

<template>
  <main :class="user ? 'app-shell enterprise-shell' : 'login-shell'" :data-theme="user ? theme : 'dark'">
    <section class="login-page" v-if="!user">
      <div class="login-brand"><span class="brand-mark">N</span><span>{{ tr('NexSpoke 控制台') }}</span><button class="console-text-button" type="button" @click="toggleLocale">{{ t('switchLanguage') }}</button></div>
      <div class="login-visual" aria-hidden="true"><span class="wave wave-one"></span><span class="wave wave-two"></span><span class="wave wave-three"></span></div>
      <section class="login-hero">
        <p class="login-ribbon">{{ tr('欢迎登录 NexSpoke 控制台') }}</p>
        <h1>{{ tr('不受网络限制') }}<br />{{ tr('安全访问本地资源') }}</h1>
        <p>{{ tr('多地设备互联协同，轻松管理私有网络、主站点和安全接入。') }}</p>
        <div class="login-dashes"><span></span><span></span></div>
      </section>
      <section class="login-card">
        <div class="login-logo">S</div>
        <h2>{{ authMode === 'login' ? tr('账号密码登录') : tr('注册控制台账号') }}</h2>
        <div class="login-tabs">
          <button :class="{ active: authMode === 'login' }" type="button" @click="authMode = 'login'">{{ tr('登录') }}</button>
          <button :class="{ active: authMode === 'register' }" type="button" @click="authMode = 'register'">{{ tr('注册') }}</button>
        </div>
        <form class="auth-form login-form" @submit.prevent="submitAuth">
          <label class="login-field"><span>@</span><input v-model="email" type="email" autocomplete="email" :placeholder="tr('请输入邮箱')" required /></label>
          <div class="code-row" v-if="authMode === 'register'">
            <label class="login-field code-field"><span>#</span><input v-model="emailCode" inputmode="numeric" autocomplete="one-time-code" :placeholder="tr('请输入邮箱验证码')" required /></label>
            <button class="code-button" type="button" :disabled="emailCodeSending || emailCodeCooldown > 0" @click="sendEmailCode">{{ emailCodeCooldown > 0 ? `${emailCodeCooldown}s` : (emailCodeSending ? tr('发送中') : tr('发送验证码')) }}</button>
          </div>
          <label class="login-field"><span>⌁</span><input v-model="password" type="password" :autocomplete="authMode === 'login' ? 'current-password' : 'new-password'" :placeholder="tr('请输入密码')" required /></label>
          <div class="login-options">
            <label><input type="checkbox" /><span>{{ tr('30天内自动登录') }}</span></label>
            <button class="link-button" type="button" @click="authMode = authMode === 'login' ? 'register' : 'login'">{{ authMode === 'login' ? tr('创建账号') : tr('返回登录') }}</button>
          </div>
          <button class="login-submit" type="submit">{{ authMode === 'login' ? tr('登录') : tr('注册') }}</button>
        </form>
        <p class="login-agreement">{{ tr('登录即同意《用户协议》和《隐私政策》') }}</p>
        <p class="error login-error" v-if="error">{{ error }}</p>
      </section>
    </section>

    <template v-else>
      <header class="console-topbar">
        <div class="console-brand"><span class="console-mark">N</span><span>NexSpoke</span></div>
        <div class="console-context"><span>{{ tr('当前企业网络') }}</span><strong>{{ user.email }}</strong></div>
        <div class="console-actions">
          <span class="controller-health">{{ tr('企业管理端') }}</span>
          <div class="theme-switch" role="group" :aria-label="tr('界面主题')">
            <button type="button" :class="{ selected: theme === 'dark' }" :aria-pressed="theme === 'dark'" :aria-label="tr('暗黑风格')" :title="tr('暗黑风格')" @click="setTheme('dark')"><Moon :size="16" aria-hidden="true" /></button>
            <button type="button" :class="{ selected: theme === 'light' }" :aria-pressed="theme === 'light'" :aria-label="tr('明亮风格')" :title="tr('明亮风格')" @click="setTheme('light')"><Sun :size="16" aria-hidden="true" /></button>
          </div>
          <span v-if="lastDashboardRefresh" class="dashboard-freshness" :class="{ 'text-warn': dashboardRefreshError }" :title="dashboardRefreshError || ''">{{ dashboardRefreshError ? tr('数据刷新失败') : tr('最近刷新') }} {{ formatTime(lastDashboardRefresh) }}</span>
          <button class="console-icon-button" type="button" :aria-label="tr('刷新数据')" :title="tr('刷新数据')" @click="refreshDashboard"><RefreshCw :size="18" aria-hidden="true" /></button>
          <button class="console-text-button" type="button" @click="toggleLocale">{{ t('switchLanguage') }}</button>
          <button class="user-menu" type="button" @click="logout"><span class="user-avatar">{{ user.email?.slice(0, 1).toUpperCase() }}</span><span>{{ tr('退出') }}</span></button>
        </div>
      </header>

      <div class="console-layout">
        <aside class="console-sidebar" :aria-label="tr('企业管理导航')">
          <p class="sidebar-caption">{{ tr('企业工作台') }}</p>
          <button v-for="item in enterpriseNavigation" :key="item.id" class="console-nav-item" :class="{ active: activeView === item.id }" :aria-current="activeView === item.id ? 'page' : undefined" type="button" @click="navigate(item.id)">
            <component :is="item.icon" class="nav-symbol" :size="19" aria-hidden="true" />{{ tr(item.label) }}
          </button>
          <div class="sidebar-network">
            <span class="network-dot"></span><span>{{ tr('企业网络') }}</span>
            <code>{{ account?.user?.overlay_cidr || tr('加载中') }}</code>
          </div>
        </aside>

        <section class="console-content">
          <header class="page-heading">
            <div><p class="page-eyebrow">{{ user.email }}</p><h1>{{ tr(pageMeta[activeView][0]) }}</h1><p class="page-description">{{ tr(pageMeta[activeView][1]) }}</p></div>
            <div class="page-heading-actions">
              <span v-if="account" class="sync-label">Netmap v{{ account.user.netmap_version }}</span>
              <button v-if="account && (activeView === 'overview' || activeView === 'devices')" class="action-button primary enrollment-action" type="button" @click="navigate('onboarding')"><UserPlus :size="18" /> {{ tr('设备接入') }}</button>
            </div>
          </header>

          <p class="console-error" role="alert" v-if="error">{{ error }}</p>


          <EnterpriseWorkspace v-if="account && (activeView === 'overview' || activeView === 'services')" :key="activeView"
            :account="account" :devices="devices" :view="activeView" :device-label="deviceLabel" :format-time="formatTime" @navigate="navigate" />
          <Onboarding v-if="account && activeView === 'onboarding'" :account="account" :api-base="apiBase" :headers="authHeaders()" @navigate="navigate" />
          <ResourceDirectory v-if="account && activeView === 'services'" :api-base="apiBase" :token="adminToken"/>

          <template v-if="account && activeView === 'devices'">
            <section class="content-section">
              <input v-model="deviceQuery" type="search" :aria-label="tr('搜索设备')" :placeholder="tr('搜索设备名、虚拟 IP、系统或版本')" class="device-filter" />
              <p v-if="devices.length && !visibleDevices.length">{{ tr('没有匹配的设备') }}</p>
              <div class="section-heading"><div><h2>{{ tr('设备节点') }}</h2><p>{{ tr('主站点负责对外发布 LAN 路由，客户端接入企业 Overlay。') }}</p></div><span class="section-meta">{{ devices.length }} / {{ account.user.max_devices }} {{ tr('个设备') }}</span></div>
              <div class="data-table">
                <div class="data-row device-table-head"><span>{{ tr('设备') }}</span><span>{{ tr('虚拟 IP') }}</span><span>{{ tr('角色') }}</span><span>{{ tr('客户端版本') }}</span><span>{{ tr('最近在线') }}</span><span>{{ tr('操作') }}</span></div>
                <div class="data-row device-table-row" v-for="device in visibleDevices" :key="device.id" @click="selectDevice(device)">
                  <span class="device-name"><span class="device-glyph">{{ device.os?.slice(0, 1).toUpperCase() || 'D' }}</span><span><strong>{{ device.hostname }}</strong><small>{{ device.os }} · {{ device.arch || tr('架构未知') }}</small></span></span>
                  <code>{{ device.virtual_ip }}</code><span><span class="role-label" :class="{ hub: device.site_role === 'main_site' }">{{ device.status === 'paused' ? tr('已暂停') : roleLabel(device.site_role) }}</span></span><span>{{ device.client_version || 'unknown' }}</span><span>{{ formatTime(device.last_seen_at) }}</span>
                  <span class="inline-actions">
                    <button v-if="device.site_role === 'client' && ['active','paused'].includes(device.status)" class="mini-action" type="button" @click.stop="togglePause(device)">{{ device.status === 'paused' ? tr('恢复') : tr('暂停') }}</button>
                    <button v-if="device.site_role === 'client' && device.status === 'active'" class="mini-action" type="button" @click.stop="setMainSite(device)">{{ tr('设为主站点') }}</button>
                    <button class="mini-action danger-text" type="button" @click.stop="deleteDevice(device)">{{ tr('删除') }}</button>
                  </span>
                </div>
                <div class="table-empty" v-if="!devices.length">{{ t('noDevices') }}</div>
              </div>
            </section>
            <section class="content-section detail-section" v-if="selectedDevice">
              <div class="section-heading"><div><h2>{{ selectedDevice.device.hostname }}</h2><p>{{ tr('设备详情与 Endpoint') }}</p></div><button class="text-action" type="button" @click="selectedDevice = null">{{ t('close') }}</button></div>
              <dl class="detail-grid"><dt>{{ tr('虚拟 IP') }}</dt><dd>{{ selectedDevice.device.virtual_ip }}</dd><dt>{{ tr('状态') }}</dt><dd>{{ tr(selectedDevice.device.status) }}</dd><dt>{{ tr('角色') }}</dt><dd>{{ roleLabel(selectedDevice.device.site_role) }}</dd><dt>{{ tr('公钥') }}</dt><dd><code>{{ selectedDevice.device.public_key }}</code></dd></dl>
              <div class="endpoint-list"><div v-for="endpoint in selectedDevice.endpoints || []" :key="endpoint.id" class="endpoint-row"><span>{{ tr(endpoint.endpoint_type) }}</span><code>{{ endpoint.address }}</code><small>{{ tr(endpoint.source) }} · {{ formatTime(endpoint.updated_at) }}</small></div><span v-if="!selectedDevice.endpoints?.length" class="muted-copy">{{ tr('暂无 Endpoint') }}</span></div>
            </section>
          </template>

          <template v-if="account && ['routes', 'egress'].includes(activeView)">
            <EgressPolicies v-if="activeView === 'egress'" :devices="devices" :token="adminToken" />
            <details v-if="activeView === 'egress'" class="content-section">
              <summary>{{ tr('旧版固定目标 · 全企业授权') }}</summary>
              <p>{{ tr('与分组策略互斥。请先撤销旧路由并清理 Hub 规则，再启用分组策略。') }}</p>
              <label>{{ tr('业务 IPv4') }} <input v-model.trim="targetIP" placeholder="198.51.100.10" maxlength="15" /></label>
              <template v-if="externalIPv4(targetIP)">
                <p>{{ tr('发布') }} <code>sudo sdwan-agent business-egress enable --target {{ targetIP }}</code></p>
                <p>{{ tr('撤销批准后清理') }} <code>sudo sdwan-agent business-egress disable --target {{ targetIP }}</code></p>
              </template>
              <p v-else-if="targetIP" class="text-warn">{{ tr('请输入单个外部 IPv4 地址，不支持域名、内网地址或网段。') }}</p>
            </details>
            <section class="content-section route-conflicts" v-if="(account.route_conflicts || []).length">
              <div class="section-heading"><div><h2>{{ tr('子网冲突记录') }}</h2><p>{{ tr('同一企业内重叠的 LAN CIDR 会阻止发布；不同企业间的相同私网段不构成冲突。') }}</p></div><span class="section-meta">{{ account.route_conflicts.filter((item) => !item.resolved_at).length }} {{ tr('项待处理') }}</span></div>
              <div class="route-conflict-row" v-for="item in account.route_conflicts" :key="item.id"><span class="route-status" :class="item.resolved_at ? 'approved' : 'waiting'">{{ item.resolved_at ? tr('已解决') : tr('待处理') }}</span><code>{{ item.cidr }}</code><span>{{ tr(item.details) }}</span><small>{{ deviceLabel(item.device_id) }} · {{ formatTime(item.created_at) }}</small></div>
            </section>
            <section class="content-section">
              <div class="section-heading"><div><h2>{{ tr(activeView === 'egress' ? '外部单地址路由' : '已发布的 LAN 路由') }}</h2><p>{{ tr('批准路由才会加入客户端 Netmap；网关状态与服务探测用于辅助诊断。') }}</p></div></div>
              <div class="data-table">
                <div class="data-row route-table-head"><span>{{ tr('网段') }}</span><span>{{ tr('发布设备') }}</span><span>{{ tr('审批') }}</span><span>{{ tr('网关诊断') }}</span><span>TCP {{ tr('服务') }}</span><span>{{ tr('操作') }}</span></div>
                <div class="data-row route-table-row" v-for="route in visibleRoutes" :key="route.id">
                  <code>{{ route.cidr }}</code><span>{{ deviceLabel(route.device_id) }}</span><span class="route-status" :class="route.approved ? 'approved' : 'waiting'">{{ route.approved ? tr('已批准') : tr('待审批') }}</span>
                  <span class="gateway-cell"><strong :class="subnetGatewayLabel(route) === '网关正常' ? 'text-good' : 'text-warn'">{{ subnetGatewayLabel(route) }}</strong><small>{{ subnetGatewayDetail(route) }}</small></span>
                  <span class="probe-cell"><small v-for="probe in gatewayServiceProbes(route)" :key="probe.target" :class="probe.reachable ? 'text-good' : 'text-warn'">{{ probe.target }} · {{ probe.reachable ? `${probe.latency_ms} ms` : tr(probe.error || '不可达') }}</small><span v-if="!gatewayServiceProbes(route).length" class="muted-copy">{{ tr('未配置') }}</span></span>
                  <span class="inline-actions"><button class="mini-action" type="button" :disabled="route.approved && route.status === 'active'" @click="approveSubnetRoute(route, true)">{{ tr('批准') }}</button><button class="mini-action" type="button" :disabled="!route.approved" @click="approveSubnetRoute(route, false)">{{ tr('撤销批准') }}</button><button class="mini-action danger-text" type="button" :disabled="!route.advertised" @click="disableSubnetRoute(route)">{{ tr('停用') }}</button></span>
                  <span class="gateway-advice">{{ tr('建议') }}：{{ gatewayAdvice(route) }}</span>
                  <details class="route-history" v-if="routeHistory(route).length"><summary>{{ tr('运行状态历史') }}（{{ routeHistory(route).length }}）</summary><div v-for="event in routeHistory(route)" :key="`${event.at}-${event.event}`"><strong>{{ tr(event.event === 'route_created' ? '路由发布' : event.event === 'route_state_changed' ? '审批/发布状态变化' : '网关健康变化') }}</strong><span>{{ tr(event.status) }} · {{ tr(event.gateway_enabled ? '网关已启用' : '网关未启用') }} · {{ event.lan_target || tr('未配置探测目标') }} {{ tr(event.lan_reachable ? '可达' : '不可达') }}</span><small>{{ formatTime(event.at) }}<template v-if="event.gateway_error"> · {{ tr(event.gateway_error) }}</template></small></div></details>
                </div>
                <div class="table-empty" v-if="!visibleRoutes.length">{{ tr('暂无') }} {{ tr(activeView === 'egress' ? '业务出口' : '内网路由') }}</div>
              </div>
            </section>
          </template>

          <template v-if="account && activeView === 'paths'">
            <section class="content-section">
              <div class="section-heading"><div><h2>{{ tr('路径策略') }}</h2><p>{{ tr('自动模式在直连连续异常后切换到 Relay，直连恢复后再切回。') }}</p></div><span class="health-pill" :class="account.relay_healthy ? 'healthy' : 'unavailable'">Relay {{ relayHealthLabel(account.active_relay?.health_status) }}</span></div>
              <p class="relay-health-hint" v-if="account.active_relay && !account.relay_healthy">{{ tr(account.active_relay.health_status === 'awaiting_data_plane' ? 'Relay 已完成控制面同步；Agent 正在验证真实 WireGuard 握手，验证通过后才允许切换策略。' : '暂不允许切换路径') }}{{ account.active_relay.health_status !== 'awaiting_data_plane' ? `: ${account.active_relay.last_error || tr('请检查 Relay 接口、同步状态与最近心跳。')}` : '' }}</p>
              <div class="segmented-control" role="group" :aria-label="tr('连接路径模式')"><button :class="{ selected: account.user.path_mode === 'direct' }" type="button" @click="setPathMode('direct')">{{ tr('直连优先') }}</button><button :class="{ selected: account.user.path_mode === 'auto' }" type="button" :disabled="!account.relay_healthy" @click="setPathMode('auto')">{{ tr('自动 fallback') }}</button><button :class="{ selected: account.user.path_mode === 'relay' }" type="button" :disabled="!account.relay_healthy" @click="setPathMode('relay')">{{ tr('强制 Relay') }}</button></div>
              <div class="data-table">
                <div class="data-row path-table-head"><span>{{ tr('客户端 / 主站点') }}</span><span>{{ tr('控制器策略') }}</span><span>{{ tr('实际路径 / 验证') }}</span><span>{{ tr('路径质量') }}</span><span>{{ tr('最后握手') }}</span><span>{{ tr('流量') }}</span></div>
                <template v-for="path in account.peer_paths || []" :key="path.client_device_id">
                  <div class="data-row path-table-row"><span><strong>{{ deviceLabel(path.client_device_id) }}</strong><small>{{ deviceLabel(path.main_site_device_id) }}</small></span><span>{{ tr(path.current_path) }} → {{ tr(path.desired_path) }}<small>{{ tr('目标代次') }} {{ path.generation }}</small><small v-if="path.hub_endpoint">{{ tr('Controller 直连候选') }} · Hub {{ path.hub_endpoint }} · {{ tr('分支') }} {{ path.client_endpoint }}</small><small>{{ tr('分支') }}: {{ appliedGeneration(path.client_applied_generation, path.generation) }}</small><small>Hub: {{ appliedGeneration(path.hub_applied_generation, path.generation) }}</small></span><span><strong>{{ tr(path.verified_path || '未确认') }}</strong><small :class="overlayStatus(path) === 'Overlay 已验证' ? 'text-good' : path.verification_state === 'failed' || path.verification_state === 'path_mismatch' ? 'text-warn' : ''">{{ tr(overlayStatus(path)) }}</small><small v-if="path.verified_at">{{ tr('最近验证') }} {{ formatTime(path.verified_at) }}</small><small>{{ tr('分支到 LAN：未采集') }}</small><small v-if="path.verification_error">{{ tr(path.verification_error) }}</small></span><span>{{ peerPathQuality(path).map((quality) => `${tr(quality.path_type)}${quality.current_path ? ` ${tr('当前')}` : ` ${tr('候选')}`}`).join(' / ') || tr('等待 Agent 上报') }}<small v-for="q in peerPathQuality(path).filter(item => item.endpoint)" :key="q.device_id + ':' + q.peer_device_id + ':' + q.path_type">{{ deviceLabel(q.device_id) }} {{ tr('上报') }}: {{ q.endpoint }}</small></span><span>{{ formatTime(peerPathQuality(path)[0]?.latest_handshake_at) }}</span><span>{{ peerPathQuality(path)[0]?.rx_bytes || 0 }} B {{ tr('收') }} / {{ peerPathQuality(path)[0]?.tx_bytes || 0 }} B {{ tr('发') }}</span></div>
                </template>
                <div class="table-empty" v-if="!(account.peer_paths || []).length">{{ tr('当前没有需要展示的路径状态。') }}</div>
              </div>
            </section>
          </template>

          <template v-if="account && activeView === 'relays'">
            <section class="content-section">
              <div class="section-heading"><div><h2>{{ tr('企业自建 Relay') }}</h2><p>{{ tr('控制器按健康状态和优先级选择主用节点；备用节点只参与探测，双端确认新 Relay 后才承载业务。') }}</p></div><span class="health-pill" :class="account.relay_healthy ? 'healthy' : 'unavailable'">{{ account.relay_healthy ? tr('服务可用') : tr('未检测到健康 Relay') }}</span></div>
              <div class="relay-deploy-note"><strong>{{ tr('部署准备') }}</strong><span>{{ tr('Relay 主机需先配置并启动 WireGuard 接口，开放公网 UDP 端口，并启用 IPv4 转发。创建时填写该主机生成的 WireGuard 公钥和公网 Endpoint。') }} {{ tr('每台 Relay 的 WireGuard Address 必须使用各自分配的虚拟 IP。') }}</span><code>sudo sh -c 'umask 077; wg genkey &gt; /etc/wireguard/sdwan-relay.key; wg pubkey &lt; /etc/wireguard/sdwan-relay.key &gt; /etc/wireguard/sdwan-relay.pub'</code><small>{{ tr('随后读取公钥') }}：<code>sudo cat /etc/wireguard/sdwan-relay.pub</code></small></div>
              <form class="relay-create-form" @submit.prevent="createRelay">
                <label><span>{{ tr('Relay 名称') }}</span><input v-model="relayForm.name" :placeholder="tr('例如：华东中继')" /></label>
                <label><span>{{ tr('区域') }}</span><input v-model="relayForm.region" :placeholder="tr('例如：华东')" /></label>
                <label><span>{{ tr('优先级') }}</span><input v-model.number="relayForm.priority" type="number" min="0" max="10000" /></label>
                <label><span>WireGuard {{ tr('公钥') }}</span><input v-model="relayForm.public_key" placeholder="Relay public key" required /></label>
                <label><span>{{ tr('公网 Endpoint') }}</span><input v-model="relayForm.endpoint" placeholder="relay.example.com:51873" required /></label>
                <label><span>{{ tr('虚拟 IP（可选）') }}</span><input v-model="relayForm.virtual_ip" :placeholder="tr('默认 100.254.253.1')" /></label>
                <button class="action-button primary" type="submit">{{ tr('创建 Relay') }}</button>
              </form>
              <div class="one-time-token" v-if="relayToken"><strong>{{ tr('Relay Token（仅显示一次）') }}</strong><code>{{ relayToken }}</code><span>{{ tr('在已启动 WireGuard 接口的 Relay 主机运行安装命令，再按提示粘贴 Token。') }}</span><div class="relay-install-command"><code>{{ relayInstallCommand }}</code><button class="mini-action" type="button" @click="copyRelayInstallCommand">{{ tr('复制命令') }}</button></div></div>
              <div class="data-table">
                <div class="data-row relay-table-head"><span>Relay</span><span>{{ tr('区域 / 优先级') }}</span><span>{{ tr('虚拟 IP') }}</span><span>Endpoint</span><span>{{ tr('运行状态') }}</span><span>{{ tr('同步 / 版本') }}</span><span>{{ tr('操作') }}</span></div>
                <div class="data-row relay-table-row" v-for="relay in account.relays || []" :key="relay.id"><span><strong>{{ relay.name || tr('未命名 Relay') }} <span v-if="account.active_relay?.id === relay.id" class="relay-role-label">{{ tr('主用') }}</span><span v-else-if="relay.status === 'active'" class="relay-role-label standby">{{ tr('备用候选') }}</span></strong><small>{{ relay.id }}</small></span><span class="relay-priority-fields"><input v-model="relay.region" :aria-label="tr('区域')" :placeholder="tr('区域')" /><input v-model.number="relay.priority" :aria-label="tr('优先级')" type="number" min="0" max="10000" /></span><code>{{ relay.virtual_ip }}</code><code>{{ relay.endpoint }}</code><span class="route-status" :class="relay.health_status === 'healthy' ? 'approved' : 'waiting'">{{ tr(relay.status) }} · {{ relayHealthLabel(relay.health_status) }}</span><span>{{ relay.synced_peer_count }} peers · {{ relay.handshake_peer_count }} {{ tr('有握手') }}<small>{{ tr('最近握手') }} {{ formatTime(relay.last_handshake_at) }} · {{ relay.version || tr('版本未知') }}</small></span><span class="inline-actions"><button class="mini-action" type="button" @click="saveRelayPriority(relay)">{{ tr('保存排序') }}</button><button class="mini-action" type="button" :disabled="relay.status === 'active'" @click="enableRelay(relay)">{{ tr('启用') }}</button><button class="mini-action danger-text" type="button" :disabled="relay.status !== 'active'" @click="disableRelay(relay)">{{ tr('停用') }}</button></span></div>
                <div class="table-empty" v-if="!(account.relays || []).length">{{ tr('暂无 Relay。') }}</div>
              </div>
            </section>
          </template>

          <template v-if="account && activeView === 'settings'">
            <section class="content-section settings-grid">
              <div class="settings-block"><div class="section-heading"><div><h2>{{ tr('网络信息') }}</h2><p>{{ tr('当前账号网络的基础配置。') }}</p></div></div><dl class="detail-grid"><dt>{{ tr('账号') }}</dt><dd>{{ user.email }}</dd><dt>{{ tr('Overlay 地址池') }}</dt><dd><code>{{ account.user.overlay_cidr }}</code></dd><dt>{{ tr('设备上限') }}</dt><dd>{{ account.user.max_devices }}</dd><dt>Netmap {{ tr('版本') }}</dt><dd>v{{ account.user.netmap_version }}</dd><dt>{{ tr('主站点') }}</dt><dd>{{ account.main_site ? `${account.main_site.hostname} / ${account.main_site.virtual_ip}` : tr('尚未设置') }}</dd></dl></div>
              <div class="settings-block"><div class="section-heading"><div><h2>{{ tr('设备入网凭证') }}</h2><p>{{ tr('在部署向导中创建、查看或撤销一次性凭证。') }}</p></div><button class="text-action" type="button" @click="navigate('onboarding')">{{ tr('打开部署向导') }}</button></div></div>
            </section>
            <section class="content-section" aria-labelledby="audit-title">
              <div class="section-heading"><div><h2 id="audit-title">{{ tr('管理操作记录') }}</h2><p>{{ tr('最近 50 条会影响网络配置的管理员操作。') }}</p></div></div>
              <div class="audit-log-list" v-if="(account.audit_logs || []).length">
                <div class="audit-log-row" v-for="item in account.audit_logs" :key="item.id">
                  <strong>{{ auditActionLabel(item.action) }}</strong>
                  <span>{{ Object.entries(item.detail || {}).map(([key, value]) => `${key}: ${value}`).join(' · ') }}</span>
                  <time :datetime="item.created_at">{{ formatTime(item.created_at) }}</time>
                </div>
              </div>
              <p v-else class="table-empty">{{ tr('暂无管理操作记录') }}</p>
            </section>
          </template>
        </section>
      </div>

    </template>
  </main>
</template>

<style scoped>
.device-filter {width:min(340px,100%);margin-bottom:14px;padding:10px;font:inherit;background:var(--console-side);color:var(--console-text);border:1px solid var(--console-border);border-radius:6px}
.enterprise-shell .enrollment-action { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
.enterprise-shell .page-heading-actions { flex-wrap: wrap; }
.enterprise-shell .console-content { min-width: 0; }
@media (max-width: 600px) {
  .enterprise-shell .page-heading { align-items: flex-start; flex-wrap: wrap; }
}
</style>
