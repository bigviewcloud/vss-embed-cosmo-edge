<template>
  <div class="vss-live">
    <canvas ref="canvas" :style="{ objectFit: fitMode }" aria-label="VSS 原画面"></canvas>
    <div v-if="message" class="vss-status" role="status">{{ message }}</div>
    <div class="vss-controls">
      <span :title="cameraName">{{ cameraName }}</span>
      <el-select model-value="" aria-label="算法叠加" size="small" @change="overlay">
        <el-option label="VSS 原画" value="" />
        <el-option v-for="task in enabled" :key="task.algorithmId" :label="resolveResourceAlgorithmName(task)" :value="task.algorithmId" />
      </el-select>
      <button type="button" @click="emit('update:fitMode', fitMode === 'cover' ? 'contain' : 'cover')">适应</button>
      <button type="button" @click="emit('fullScreen', { index, isFullScreen: isFullScreen === null })">全屏</button>
      <button type="button" @click="emit('stop', index)">关闭</button>
    </div>
  </div>
</template>
<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { resolveResourceAlgorithmName } from '@/utils/i18nResource'
import { vssRequest, loadPlayer } from './access'

const props = defineProps({ channelId: String, cameraName: String, runAlgorithmId: String,
  index: Number, taskList: Array, isFullScreen: [Boolean, Number, null], fitMode: String })
const emit = defineEmits(['runAlgorithmIdChange', 'stop', 'fullScreen', 'update:fitMode'])
const enabled = computed(() => (props.taskList || []).filter(t => t.enableStatus == 1))
const canvas = ref(), message = ref('')
let player, generation = 0, retry, timeout
function end() {
  generation++
  clearTimeout(retry); clearTimeout(timeout)
  if (player) { player.callback = null; player.destroy(); player = undefined }
}
function overlay(value) { emit('runAlgorithmIdChange', { channelId: props.channelId, index: props.index, runAlgorithmId: value }) }
async function start() {
  end()
  const current = generation
  message.value = '正在打开 VSS 实时流…'
  function failed(reason) {
    if (current !== generation) return
    end()
    message.value = reason
    retry = setTimeout(start, 4000)
  }
  try {
    await nextTick()
    const SDK = await loadPlayer()
    if (current !== generation) return
    const grant = await vssRequest('preview', {}, { channelId: props.channelId, channelName: props.cameraName })
    if (current !== generation) return
    const instance = player = new SDK()
    instance.callback = event => {
      if (current !== generation) return
      if (event.cmd === 66) { clearTimeout(timeout); message.value = '' }
      if (event.cmd === 64 || event.cmd === 65) failed('VSS 连接中断，正在重连…')
    }
    const base = (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/vss-access/socket/' + grant.ticket
    timeout = setTimeout(() => failed('等待 VSS 首帧超时，正在重连…'), 20000)
    const result = instance.startPlay(base, canvas.value, { sourceGuid: grant.sourceGuid,
      deviceGuid: grant.deviceGuid, streamHint: grant.streamHint, playType: 1, timeout: 15000 })
    if (result?.errorCode) failed('VSS 播放器启动失败，正在重试…')
  } catch (e) { failed(e.message) }
}
watch(() => props.channelId, start, { immediate: true, flush: 'post' })
onBeforeUnmount(end)
</script>
<style scoped>
.vss-live{position:relative;width:100%;height:100%;background:#101215}
canvas{display:block;width:100%;height:100%}
.vss-status{position:absolute;top:45%;width:100%;text-align:center;color:#fff}
.vss-controls{position:absolute;bottom:0;left:0;right:0;display:flex;align-items:center;gap:8px;padding:5px 8px;background:var(--el-bg-color);color:var(--el-text-color-primary);font-size:12px}
.vss-controls span{margin-right:auto;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.vss-controls .el-select{width:140px}
button{color:inherit;background:transparent;border:0;cursor:pointer}
</style>
