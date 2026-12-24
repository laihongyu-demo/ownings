<script setup>
import { RouterLink, RouterView } from 'vue-router'
</script>

<template>
  <div class="space-y-4">
    <!-- 物品模块的二级页签：主导航只保留一个「物品」入口 -->
    <nav
      class="inline-flex flex-wrap gap-1 rounded-xl bg-white p-1 text-xs shadow-sm ring-1 ring-black/5"
      aria-label="物品功能"
    >
      <RouterLink
        to="/items/categories"
        class="rounded-lg px-3 py-1.5 text-black/50 transition"
        active-class="bg-ink text-white"
      >
        类目模板
      </RouterLink>
      <RouterLink
        to="/items/locations"
        class="rounded-lg px-3 py-1.5 text-black/50 transition"
        active-class="bg-ink text-white"
      >
        位置管理
      </RouterLink>
    </nav>
    <RouterView />
  </div>
</template>
