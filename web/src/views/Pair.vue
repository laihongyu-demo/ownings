<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, fmtDate } from '../api.js'
import { refreshAuth } from '../auth.js'

const route = useRoute()
const router = useRouter()
const code = ref(route.query.code || '')
const name = ref(suggestName())
const busy = ref(false)
const error = ref('')
const done = ref(null)

function suggestName() {
  const ua = navigator.userAgent
  if (/iPhone/.test(ua)) return 'iPhone'
  if (/iPad/.test(ua)) return 'iPad'
  if (/Android/.test(ua)) return 'Android 设备'
  return '我的设备'
}

async function claim() {
  busy.value = true
  error.value = ''
  try {
    done.value = await api.claimPairing({ code: code.value.trim(), device_name: name.value })
    // 配对成功后立刻刷新全局鉴权状态，否则 App 的「未配对」提示会一直挂着
    await refreshAuth()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  // 扫码进来时配对码已带在 URL 上，直接尝试配对，减少一次点击。
  if (code.value) claim()
})
</script>

<template>
  <div class="space-y-4">
    <section class="card">
      <h2 class="text-sm font-medium">设备配对</h2>
      <p class="mt-1 text-xs leading-relaxed text-black/50">
        配对后这台设备可以在局域网内直接访问，{{ 90 }} 天内免验证。
      </p>

      <p v-if="error" class="mt-3 rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">
        {{ error }}
      </p>

      <div v-if="done" class="mt-4 rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
        <p class="font-medium">配对成功</p>
        <p class="mt-1 text-xs">设备「{{ done.device.device_name }}」已登记，有效期至
          {{ fmtDate(done.expires_at) }}。</p>
        <button class="btn-primary mt-3" @click="router.push('/m')">进入移动看板 →</button>
      </div>

      <div v-else class="mt-4 space-y-3">
        <div>
          <label class="label">配对码</label>
          <input v-model="code" class="input num" placeholder="扫码自动填入，也可手输" />
        </div>
        <div>
          <label class="label">设备名称</label>
          <input v-model="name" class="input" />
        </div>
        <button class="btn-primary" :disabled="busy || !code" @click="claim">
          {{ busy ? '配对中…' : '完成配对' }}
        </button>
      </div>
    </section>
  </div>
</template>
