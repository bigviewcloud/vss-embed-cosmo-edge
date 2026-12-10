<template>
  <el-form-item label="VSS 平台">
    <el-select v-model="site" aria-label="VSS 平台" size="small" @change="changeSite">
      <el-option v-for="row in sites" :key="row.id" :label="row.name" :value="row.id" />
    </el-select>
  </el-form-item>
  <el-form-item label="视频源">
    <el-select v-model="source" aria-label="VSS 视频源" size="small" filterable :disabled="!site" @change="changeSource">
      <el-option v-for="row in sources" :key="row.id" :label="row.name" :value="row.id" />
    </el-select>
  </el-form-item>
  <el-form-item label="设备" prop="url">
    <el-select v-model="device" aria-label="VSS 设备" size="small" filterable :loading="loading" :disabled="!source" @change="selectDevice">
      <el-option v-for="row in devices" :key="row.id" :label="row.name" :value="row.id" />
    </el-select>
  </el-form-item>
  <el-form-item label="码流">
    <el-radio-group v-model="hint" size="small" @change="publish">
      <el-radio-button :value="1">主码流</el-radio-button>
      <el-radio-button :value="2">辅码流</el-radio-button>
    </el-radio-group>
  </el-form-item>
  <el-form-item v-if="error"><el-text type="danger">{{ error }}</el-text></el-form-item>
</template>

<script setup>
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { vssRequest } from './access'

const props = defineProps({ modelValue: String })
const emit = defineEmits(['update:modelValue', 'device-name'])
const initial = /^vss:\/\/([^/]+)\/([^/]+)\/([^/]+)\/([12])$/.exec(props.modelValue || '')
const site = ref(initial?.[1] || '')
const source = ref(initial?.[2] || '')
const device = ref(initial?.[3] || '')
const hint = ref(Number(initial?.[4] || 2))
const sites = ref([]), sources = ref([]), devices = ref([])
const error = ref(''), loading = ref(false)
let revision = 0

function publish() {
  emit('update:modelValue', site.value && source.value && device.value
    ? 'vss://' + [site.value, source.value, device.value, hint.value].join('/') : '')
}
function selectDevice() {
  publish()
  const row = devices.value.find(item => item.id === device.value)
  if (row) emit('device-name', row.name)
}
async function fetchDevices(current) {
  loading.value = true
  const rows = []
  try {
    let total = 0
    do {
      const page = await vssRequest('devices', { site: site.value, source: source.value, offset: rows.length })
      if (current !== revision) return
      rows.push(...page.items)
      total = page.total
    } while (rows.length < total)
    devices.value = rows
    if (device.value && !rows.some(row => row.id === device.value)) error.value = '已绑定的设备未出现在当前目录中'
  } catch (e) {
    if (current === revision) error.value = e.message
  } finally {
    if (current === revision) loading.value = false
  }
}
async function fetchSources(current) {
  try {
    const rows = await vssRequest('sources', { site: site.value })
    if (current !== revision) return
    sources.value = rows
    if (source.value) await fetchDevices(current)
  } catch (e) {
    if (current === revision) error.value = e.message
  }
}
function changeSite() {
  sources.value = []; devices.value = []; source.value = ''; device.value = ''; error.value = ''; loading.value = false
  publish(); fetchSources(++revision)
}
function changeSource() {
  devices.value = []; device.value = ''; error.value = ''
  publish(); fetchDevices(++revision)
}
onMounted(async () => {
  const current = ++revision
  try {
    const rows = await vssRequest('sites')
    if (current !== revision) return
    sites.value = rows
    if (!site.value && rows.length === 1) site.value = rows[0].id
    if (site.value) await fetchSources(current)
  } catch (e) {
    if (current === revision) error.value = e.message
  }
})
onBeforeUnmount(() => { revision++ })
</script>
