<script setup>
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { computed, onMounted, ref } from 'vue'
import { authorized, authChecked, refreshAuth } from './auth.js'

const route = useRoute()
const title = computed(() => route.meta.title || 'Ownings')
// 配对页本身不需要提示「未配对」
const showAuthBanner = computed(
  () => authChecked.value && !authorized.value && route.path !== '/pair',
)

onMounted(refreshAuth)

// 「物品」是分区入口，其下多个子页都应保持高亮；其余主导航按路径前缀判断。
function isNavActive(to) {
  return route.path === to || route.path.startsWith(`${to}/`)
}

const nav = [
  { to: '/overview', label: '总览' },
  { to: '/transactions', label: '流水' },
  { to: '/import', label: '导入' },
  { to: '/stats', label: '统计' },
  { to: '/categories', label: '分类' },
  { to: '/items', label: '物品' },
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
        class="flex-1 whitespace-nowrap rounded-xl px-1.5 py-2 text-center text-xs transition sm:px-3 sm:text-sm"
        :class="isNavActive(item.to) ? 'bg-ink text-white' : ''"
      >
        {{ item.label }}
      </RouterLink>
    </nav>

    <!-- 未配对设备的引导：不能让用户只看到一堆 401 -->
    <div
      v-if="showAuthBanner"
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
