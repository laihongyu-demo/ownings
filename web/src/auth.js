// 鉴权状态的单一来源。
//
// 之前把 authorized 放在 App.vue 里，只在挂载时查一次，
// 结果在配对页配对成功后，App 的「未配对」提示要等刷新才消失。
// 抽成模块级 ref 后，任何页面都能主动触发刷新。
import { ref } from 'vue'
import { api, setUnauthorizedHandler } from './api.js'

export const authorized = ref(true)
export const authChecked = ref(false)
export const isLocal = ref(false)

// 任何接口返回 401（令牌被吊销/过期）都立刻反映到界面，不必等刷新。
setUnauthorizedHandler(() => {
  authorized.value = false
  authChecked.value = true
})

let inflight = null

// refreshAuth 重新查询鉴权状态。并发调用会复用同一次请求。
export async function refreshAuth() {
  if (inflight) return inflight
  inflight = (async () => {
    try {
      const s = await api.authState()
      authorized.value = s.authorized
      isLocal.value = s.local
    } catch {
      // 状态接口本身出错时不要把人挡在外面，各页面会显示自己的错误
      authorized.value = true
    } finally {
      authChecked.value = true
      inflight = null
    }
  })()
  return inflight
}
