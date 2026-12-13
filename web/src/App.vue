<script setup>
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { computed } from 'vue'

const route = useRoute()
const title = computed(() => route.meta.title || 'Ownings')

const nav = [
  { to: '/overview', label: '总览' },
  { to: '/transactions', label: '流水' },
  { to: '/import', label: '导入' },
  { to: '/stats', label: '统计' },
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

    <main class="flex-1">
      <RouterView />
    </main>
  </div>
</template>
