<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Plus, RefreshCw, Trash2, Save } from '@lucide/vue'
import { locale, translate as tr } from './i18n.js'

const props = defineProps({ devices: Array, token: String })
const endpoint = (import.meta.env.VITE_API_BASE_URL || '') + '/admin/egress'
const state = ref({})
const draft = ref([])
const error = ref('')
const busy = ref(false)
const dirty = ref(false)
const ready = ref(false)
const members = computed(() => props.devices.filter(d => d.status === 'active' && d.site_role !== 'main_site'))
const changed = () => { dirty.value = true }
function add() {
  draft.value.push({group:'', target:'', port:443, primary:'wan', backup:'', members:[]})
  changed()
}
function remove(i) {
  draft.value.splice(i, 1)
  changed()
}
async function sync(save = false) {
  if (busy.value || (!save && dirty.value)) return
  busy.value = true
  try {
    const res = await fetch(endpoint, {
      method: save ? 'PUT' : 'GET',
      headers: { Authorization: 'Bearer ' + props.token, 'Content-Type': 'application/json' },
      body: save ? JSON.stringify({ revision: state.value.revision, policies: draft.value }) : undefined
    })
    const data = await res.json()
    if (!res.ok) throw new Error(tr(data.error || '出口策略同步失败'))
    if (!save && dirty.value) return
    draft.value = structuredClone(data.policies || [])
    state.value = data
    dirty.value = false
    ready.value = true
    error.value = ''
  } catch (e) { error.value = e.message }
  finally { busy.value = false }
}
function reset() { dirty.value = false; sync() }
function lineStatus(i) {
  if (dirty.value) return tr('尚未保存')
  const row = state.value.report?.results?.[i]
  if (!row) return tr('等待 Hub 应用')
  if (Date.now() - Date.parse(state.value.reported_at) > 60000) return tr('回报已过期')
  if (row.line) return (row.line === draft.value[i].primary ? `${tr('主线路')} · ` : `${tr('备用')} · `) + row.line
  if (row.reason === 'shared IP conflict') return tr('地址冲突')
  if (row.reason === 'no healthy line') return tr('无健康线路 · 已阻断')
  return tr(row.ips?.length ? '解析失败 · 保留阻断' : '解析或地址检查失败')
}
let timer
onMounted(() => { sync(); timer = setInterval(() => sync(), 10000) })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <section class="content-section exit-editor">
    <div class="section-heading">
      <div><h2>{{ tr('分组出口策略') }}</h2><p>{{ tr('版本') }} {{ state.revision || 0 }} · Hub {{ tr('回报') }}: {{ state.reported_at ? new Date(state.reported_at).toLocaleString(locale === 'en' ? 'en-US' : 'zh-CN') : tr('暂无') }}</p></div>
      <div class="exit-actions">
        <button class="mini-action" :disabled="busy" @click="reset"><RefreshCw :size="16" />{{ tr(dirty ? '放弃修改' : '刷新') }}</button>
        <button class="mini-action" :disabled="!ready || busy || draft.length >= 16" @click="add"><Plus :size="16" />{{ tr('添加策略') }}</button>
        <button class="action-button primary" :disabled="!dirty || busy" @click="sync(true)"><Save :size="16" />{{ tr('保存并下发') }}</button>
      </div>
    </div>
    <p v-if="error" role="alert" class="text-warn">{{ error }}</p>
    <p class="muted-copy">{{ tr('按设备授权，域名按 Hub 解析的 IPv4 全端口分流。线路均不可用时，Hub 阻断已知目标；未匹配的流量走本地。') }}</p>
    <p v-if="ready && !draft.length" class="table-empty">{{ tr('暂无分组策略') }}</p>
    <fieldset v-for="(rule, i) in draft" :key="i" :disabled="busy" @input="changed" @change="changed">
      <div class="exit-actions">
        <strong>{{ lineStatus(i) }}</strong>
        <code v-if="!dirty">{{ state.report?.results?.[i]?.ips?.join(' · ') }}</code>
        <button class="mini-action danger-text" :title="tr('删除策略，保存后生效')" :aria-label="tr('删除策略')" @click="remove(i)"><Trash2 :size="16"/></button>
      </div>
      <div class="exit-grid">
        <label>{{ tr('授权组名称') }}<input v-model.trim="rule.group" :placeholder="tr('研发组')" /></label>
        <label>{{ tr('域名或 IPv4') }}<input v-model.trim="rule.target" placeholder="office.example.com" /></label>
        <label>{{ tr('探测 TCP 端口') }}<input v-model.number="rule.port" type="number" min="1" max="65535" /></label>
        <label>{{ tr('主线路标识') }}<input v-model.trim="rule.primary" placeholder="wan" /></label>
        <label>{{ tr('备用线路标识') }}<input v-model.trim="rule.backup" :placeholder="tr('留空则故障阻断')" /></label>
      </div>
      <div class="exit-members">
        <strong>{{ tr('授权设备') }}</strong>
        <label v-for="d in members" :key="d.id"><input type="checkbox" v-model="rule.members" :value="d.id" />{{ d.hostname }} · {{ d.virtual_ip }}</label>
        <label v-for="id in rule.members.filter(id => !members.some(d => d.id === id))" :key="id"><input type="checkbox" v-model="rule.members" :value="id" />{{ tr('已失效') }} · {{ id }}</label>
      </div>
    </fieldset>
  </section>
</template>

<style scoped>
.exit-editor fieldset { min-width: 0; margin: 18px 0 0; padding: 18px 0 0; border: 0; border-top: 1px solid var(--console-border) }
.exit-actions, .exit-members { display: flex; align-items: center; gap: 12px; flex-wrap: wrap }
.exit-actions code { overflow-wrap: anywhere }
.exit-actions button, .exit-members label { display: inline-flex; gap: 6px; align-items: center }
.exit-actions .danger-text { margin-left: auto }
.exit-grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,165px),1fr)); gap: 14px; margin: 16px 0 }
.exit-grid label { display: grid; gap: 8px; min-width: 0 }
.exit-grid input { width: 100%; min-width: 0; padding: 10px; font: inherit; color: inherit; background: var(--console-bg); border: 1px solid var(--console-border); border-radius: 6px }
.exit-members input { width: 17px; height: 17px; margin: 0 }
.exit-members label { overflow-wrap: anywhere }
</style>
