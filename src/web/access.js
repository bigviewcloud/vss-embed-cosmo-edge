export async function vssRequest(path, params = {}, body) {
  const url = new URL('/vss-access/api/' + path, location.origin)
  for (const [key, value] of Object.entries(params)) url.searchParams.set(key, value)
  const response = await fetch(url, {
    method: body ? 'POST' : 'GET',
    headers: { mtk: localStorage.getItem('mtk') || '', 'Content-Type': 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
    cache: 'no-store'
  })
  const result = await response.json()
  if (!response.ok) throw new Error(result.error || '请求 VSS 接入服务失败')
  return result
}

let sdkReady
export function loadPlayer() {
  if (!sdkReady) {
    sdkReady = (async () => {
      for (const file of ['common.js', 'webgl.js', 'BigviewPlayer.js']) {
        const url = '/js/videoPlay/' + file
        if (document.querySelector('script[data-vss-loaded="' + file + '"]')) continue
        await new Promise((resolve, reject) => {
          const tag = document.createElement('script')
          tag.src = url
          tag.onload = () => { tag.dataset.vssLoaded = file; resolve() }
          tag.onerror = () => { tag.remove(); reject(new Error('VSS 播放器加载失败')) }
          document.head.appendChild(tag)
        })
      }
      return window.BigviewPlayer
    })().catch(error => { sdkReady = undefined; throw error })
  }
  return sdkReady
}
