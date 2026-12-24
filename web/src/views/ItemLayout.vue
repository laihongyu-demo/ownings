<script setup>
import { RouterLink, RouterView, useRoute } from 'vue-router'

const route = useRoute()
const tabs = [
  { to: '/items/archive', label: '物品档案' },
  { to: '/items/drafts', label: '草稿箱' },
  { to: '/items/categories', label: '类目模板' },
  { to: '/items/locations', label: '位置管理' },
]

function isActive(to) {
  // 新建/编辑页属于物品档案流程，保持「物品档案」页签高亮。
  if (to === '/items/archive') {
    return (
      route.path.startsWith('/items/archive') ||
      route.path === '/items/new' ||
      /^\/items\/\d+\/edit$/.test(route.path)
    )
  }
  return route.path === to || route.path.startsWith(`${to}/`)
}
</script>

<template>
  <div class="space-y-4">
    <!-- 物品模块的二级页签：主导航只保留一个「物品」入口 -->
    <nav
      class="inline-flex flex-wrap gap-1 rounded-xl bg-white p-1 text-xs shadow-sm ring-1 ring-black/5"
      aria-label="物品功能"
    >
      <RouterLink
        v-for="tab in tabs"
        :key="tab.to"
        :to="tab.to"
        class="rounded-lg px-3 py-1.5 transition"
        :class="isActive(tab.to) ? 'bg-ink text-white' : 'text-black/50 hover:bg-black/[0.04]'"
      >
        {{ tab.label }}
      </RouterLink>
    </nav>
    <RouterView />
  </div>
</template>
