<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api.js'

const session = ref(null)
const devices = ref([])
const busy = ref(false)
const error = ref('')
const message = ref('')

async function loadDevices() {
  try {
    const res = await api.listDevices()
    devices.value = res.devices || []
  } catch (e) {
    error.value = e.message
  }
}

async function generate() {
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    session.value = await api.createPairing()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function revoke(d) {
  if (!confirm(`吊销设备「${d.device_name}」？吊销后需要重新扫码配对。`)) return
  try {
    await api.revokeDevice(d.id)
    message.value = `已吊销「${d.device_name}」`
    await loadDevices()
  } catch (e) {
    error.value = e.message
  }
}

async function revokeAll() {
  if (!confirm('吊销全部设备？所有手机都需要重新扫码。')) return
  try {
    const res = await api.revokeAllDevices()
    message.value = `已吊销 ${res.revoked} 台设备`
    await loadDevices()
  } catch (e) {
    error.value = e.message
  }
}

function fmt(t) {
  return t ? t.slice(0, 16).replace('T', ' ') : '—'
}

onMounted(loadDevices)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>
    <p v-if="message" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <section class="card">
      <h2 class="text-sm font-medium">手机配对</h2>
      <p class="mt-1 text-xs leading-relaxed text-black/50">
        手机与电脑连同一个 WiFi，扫描下方二维码即可访问。配对后 {{ 90 }} 天内免验证。
        二维码 5 分钟内有效，只能用一次。
      </p>

      <button class="btn-primary mt-4" :disabled="busy" @click="generate">
        {{ busy ? '生成中…' : session ? '重新生成' : '生成配对二维码' }}
      </button>

      <div v-if="session" class="mt-4 flex flex-col items-center gap-3 rounded-xl bg-black/[0.03] p-4">
        <img :src="session.qr_data_url" alt="配对二维码" class="h-56 w-56 rounded-lg bg-white p-2" />
        <p class="break-all text-center text-xs text-black/50">{{ session.url }}</p>
        <p class="text-xs text-black/40">有效期至 {{ fmt(session.expires_at) }}</p>
      </div>
    </section>

    <section class="card">
      <div class="mb-3 flex items-center justify-between">
        <h2 class="text-sm font-medium">已配对设备</h2>
        <button
          v-if="devices.some((d) => d.active)"
          class="text-xs text-black/40 hover:text-rose-600"
          @click="revokeAll"
        >
          全部吊销
        </button>
      </div>

      <p v-if="devices.length === 0" class="py-4 text-center text-sm text-black/40">
        还没有配对设备
      </p>
      <ul v-else class="divide-y divide-black/5">
        <li v-for="d in devices" :key="d.id" class="flex items-center justify-between py-3">
          <div>
            <p class="text-sm" :class="d.active ? '' : 'text-black/30 line-through'">
              {{ d.device_name }}
            </p>
            <p class="text-xs text-black/40">
              配对 {{ fmt(d.paired_at) }} · 最近 {{ fmt(d.last_seen_at) }}
              <span v-if="d.revoked"> · 已吊销</span>
              <span v-else-if="!d.active"> · 已过期</span>
            </p>
          </div>
          <button
            v-if="d.active"
            class="text-xs text-black/40 hover:text-rose-600"
            @click="revoke(d)"
          >
            吊销
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
