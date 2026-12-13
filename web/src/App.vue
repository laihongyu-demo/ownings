<script setup>
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { computed, onMounted, ref } from 'vue'
import { api } from './api.js'

const route = useRoute()
const title = computed(() => route.meta.title || 'Ownings')
const authorized = ref(true)
const checked = ref(false)

onMounted(async () => {
  try {
    const s = await api.authState()
    authorized.value = s.authorized
  } catch {
    // 状态接口本身出错时不阻塞页面，各页面会显示自己的错误
    authorized.value = true
  } finally {
    checked.value = true
  }
})

const nav = [
  { to: '/overview', label: '总览' },
  { to: '/transactions', label: '流水' },
  { to: '/import', label: '导入' },
  { to: '/stats', label: '统计' },
  { to: '/settings', label: '设置' },
]
</script>

<template>
  <div class="mx-auto flex min-h-screen max-w-5xl flex-col px-4 pb-16 pt-6 sm:px-6">
    <header class="mb-6 flex items-baseline justify-between">
      <div>
        <h1 class="text-lg font-semibold tracking-tight">Ownings</h1>
        <p class="text-xs text-black/40">{{ title }}</p>
      </div>
      <span class="text-xs text-black/30">钱与物，一本账</span>
    </header>

    <nav class="mb-6 flex gap-1 rounded-2xl bg-white p-1 shadow-sm ring-1 ring-black/5">
      <RouterLink
        v-for="item in nav"
        :key="item.to"
        :to="item.to"
        class="flex-1 rounded-xl px-3 py-2 text-center text-sm transition"
        active-class="bg-ink text-white"
      >
        {{ item.label }}
      </RouterLink>
    </nav>

    <!-- 未配对设备的引导：不能让用户只看到一堆 401 -->
    <div
      v-if="checked && !authorized"
      class="mb-6 rounded-2xl bg-amber-50 px-4 py-3 text-sm text-amber-800 ring-1 ring-amber-200"
    >
      这台设备尚未配对，无法读取数据。
      <RouterLink to="/pair" class="font-medium underline">输入配对码 →</RouterLink>
      　配对码请在运行服务的电脑上「设置 → 手机配对」生成。
    </div>

    <main class="flex-1">
      <RouterView />
    </main>
  </div>
</template>
