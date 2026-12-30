<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { Plus, RefreshCw, Trash2 } from '@lucide/vue'
import { translate as tr } from './i18n.js'
const props = defineProps({ apiBase: String, token: String })
const items = ref([])
const checks = ref([])
const name = ref('')
const target = ref('')
const busy = ref(false)
const error = ref('')
async function request(path, options = {}) {
  const r = await fetch(props.apiBase + path, { ...options, headers: { Authorization: 'Bearer ' + props.token, 'Content-Type': 'application/json' } })
  const data = await r.json()
  if (!r.ok) throw new Error(tr(data.error || '无法读取资源'))
  return data
}
async function refresh() {
  const [data, results] = await Promise.all([request('/admin/resources'), request('/admin/lan-verifications')])
  items.value = data.resources || []
  checks.value = Array.isArray(results) ? results : []
}
async function run(action) {
  if (busy.value) return
  busy.value = true
  try { await action(); error.value = '' } catch (e) { error.value = e.message } finally { busy.value = false }
}
async function create() {
  await request('/admin/resources', { method: 'POST', body: JSON.stringify({ name: name.value, target: target.value }) })
  name.value = ''; target.value = ''
  await refresh()
}
async function remove(item) {
  await request('/admin/resources/' + encodeURIComponent(item.id), { method: 'DELETE' })
  await refresh()
}
function status(item) {
  if (!item.route_active) return tr('路由未生效')
  const result = checks.value.find(x => x.target === item.target)
  if (!result) return tr('等待员工验证')
  if (Date.now() - Date.parse(result.checked_at) > 120000) return tr('员工验证已过期')
  return tr(result.reachable ? '员工端最近验证可达' : '员工端最近验证失败')
}
let timer
onMounted(() => { run(refresh); timer = setInterval(() => run(refresh), 15000) })
onUnmounted(() => clearInterval(timer))
</script>
<template>
  <section class="content-section resource-directory">
    <div class="section-heading"><div><h2>{{ tr('资源目录') }}</h2><p>{{ tr('全企业已入网设备共享的资源清单，不是按资源授权规则。') }}</p></div><button class="mini-action" :title="tr('刷新资源')" :disabled="busy" @click="run(refresh)"><RefreshCw :size="17"/></button></div>
    <form @submit.prevent="run(create)">
      <label>{{ tr('资源名称') }}<input v-model.trim="name" maxlength="80" :placeholder="tr('公司文件服务器')" required /></label>
      <label>{{ tr('私网 IPv4:端口') }}<input v-model.trim="target" placeholder="192.168.50.10:443" required /></label>
      <button class="action-button primary" :disabled="busy"><Plus :size="17"/>{{ tr('添加资源') }}</button>
    </form>
    <p v-if="error" class="text-warn" role="alert">{{ error }}</p>
    <div class="resource-row" v-for="item in items" :key="item.id">
      <strong>{{ item.name }}</strong><code>{{ item.target }}</code><span>{{ status(item) }}</span>
      <button class="mini-action danger-text" :disabled="busy" :title="tr('移出目录，不撤销网络访问')" @click="run(() => remove(item))"><Trash2 :size="17"/></button>
    </div>
    <p v-if="!items.length" class="table-empty">{{ tr('暂无资源') }}</p>
  </section>
</template>
<style scoped>
form { display: flex; gap: 14px; flex-wrap: wrap; align-items: end; margin-bottom: 20px }
label { display: grid; gap: 8px; flex: 1 1 220px; min-width: 0 }
input { width: 100%; min-width: 0; padding: 10px; font: inherit; color: inherit; background: var(--console-bg); border: 1px solid var(--console-border); border-radius: 6px }
.resource-row { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; padding: 16px 0; border-top: 1px solid var(--console-border); overflow-wrap: anywhere }
.resource-row button { margin-left: auto }
.resource-row code { overflow-wrap: anywhere }
</style>
