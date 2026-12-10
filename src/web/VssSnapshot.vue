<template>
  <el-button :disabled="disabled" @click="open">从 VSS 通道抓图</el-button>
  <el-dialog v-model="visible" title="从 VSS 通道抓图" width="420px" append-to-body>
    <el-select v-model="selected" aria-label="抓图通道" placeholder="选择 VSS 通道" filterable :loading="loading">
      <el-option v-for="row in rows" :key="row.videoChannelId" :label="row.channelName" :value="row.videoChannelId" />
    </el-select>
    <p v-if="error" role="alert">{{ error }}</p>
    <template #footer><el-button type="primary" :disabled="!selected || loading" :loading="loading" @click="capture">抓取当前帧</el-button></template>
  </el-dialog>
</template>
<script setup>
import { getCurrentInstance, ref } from 'vue'
defineProps({ disabled: Boolean })
const emit = defineEmits(['frame'])
const api = getCurrentInstance().proxy.$API
const visible = ref(false), loading = ref(false), error = ref(''), rows = ref([]), selected = ref('')
async function open() {
  visible.value = true; loading.value = true; error.value = ''; selected.value = ''; rows.value = []
  try {
    for (let pageNum=1; ;pageNum++) {
      const { resData } = await api.getChannelList({ pageNum, pageSize: 100 })
      rows.value.push(...resData.rows.filter(row => row.channelType === 8))
      if (!resData.rows.length || pageNum*100 >= resData.total) break
    }
    if (rows.value.length === 1) selected.value = rows.value[0].videoChannelId
    if (!rows.value.length) error.value = '请先在视频接入中添加 VSS 通道'
  } catch { error.value = '读取通道失败' } finally { loading.value = false }
}
async function capture() {
  loading.value = true; error.value = ''
  try {
    const { resData } = await api.boxRecaptureImage({ videoChannelId: selected.value })
    if (!resData?.url) throw new Error()
    const url = new URL(resData.url, location.origin)
    // v1.2.0 returns a channel-named cached JPEG when a live capture times out.
    if (url.origin !== location.origin || decodeURIComponent(url.pathname).endsWith('/' + selected.value + '.jpg')) throw new Error()
    const response = await fetch(url, { cache: 'no-store' })
    if (!response.ok) throw new Error()
    const image = await response.blob()
    if (!image.size || !['image/jpeg','image/png','image/bmp'].includes(image.type)) throw new Error()
    const ext = { 'image/jpeg':'jpg', 'image/png':'png', 'image/bmp':'bmp' }[image.type]
    const raw = new File([image], selected.value + '-' + Date.now() + '.' + ext, { type: image.type })
    emit('frame', { name: raw.name, raw }); visible.value = false
  } catch { error.value = '抓图失败，请检查 VSS 通道是否在线后重试' } finally { loading.value = false }
}
</script>
