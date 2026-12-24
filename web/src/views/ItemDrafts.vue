<script setup>
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, fmtDate } from '../api.js'

const items = ref([])
const categories = ref([])
const loading = ref(true)
const error = ref('')

const categoryById = computed(() => new Map(categories.value.map((c) => [c.id, c])))

function categoryName(id) {
  return categoryById.value.get(id)?.name ?? `类目 #${id}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [itemsRes, catRes] = await Promise.all([
      api.listItems(true),
      api.listItemCategories(),
    ])
    items.value = itemsRes.items || []
    categories.value = catRes.categories || []
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">
      {{ error }}
    </p>

    <section class="card">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 class="text-sm font-medium">草稿箱</h2>
          <p class="mt-1 text-xs leading-relaxed text-black/50">
            无照片的物品暂存在这里，不会进入正式档案；补齐至少一张照片后自动转正。
          </p>
        </div>
        <RouterLink to="/items/new" class="btn-primary shrink-0">新建物品</RouterLink>
      </div>

      <p v-if="loading" class="py-8 text-center text-sm text-black/40">加载中…</p>
      <div
        v-else-if="items.length === 0"
        class="mt-5 rounded-xl border border-dashed border-black/10 px-4 py-8 text-center"
      >
        <p class="text-sm text-black/55">草稿箱是空的</p>
        <p class="mt-1 text-xs leading-relaxed text-black/40">
          新建物品时如果暂时没有照片，会先保存为草稿，随时可以回来补照片。
        </p>
        <div class="mt-3 flex flex-wrap items-center justify-center gap-2">
          <RouterLink to="/items/new" class="btn-primary">新建物品</RouterLink>
          <RouterLink to="/items/archive" class="btn-ghost">查看物品档案</RouterLink>
        </div>
      </div>

      <ul v-else class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <li v-for="it in items" :key="it.id">
          <RouterLink
            :to="`/items/${it.id}/edit`"
            class="flex gap-3 rounded-xl bg-black/[0.02] p-3 ring-1 ring-black/5 transition hover:bg-black/[0.04]"
          >
            <div class="flex h-20 w-20 shrink-0 flex-col items-center justify-center rounded-lg border border-dashed border-black/10 bg-white text-center text-[11px] leading-tight text-black/35">
              <span>尚无照片</span>
              <span class="mt-0.5 text-black/25">待补照</span>
            </div>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="truncate text-sm font-medium">{{ it.name }}</span>
                <span class="rounded-md bg-amber-50 px-1.5 py-0.5 text-[11px] text-amber-700">草稿</span>
              </div>
              <p v-if="it.alias" class="mt-0.5 truncate text-xs text-black/40">{{ it.alias }}</p>
              <p class="mt-1 truncate text-xs text-black/45">
                {{ categoryName(it.category_id) }} · {{ it.item_type === 'asset' ? '资产' : '消耗品' }}
              </p>
              <p class="mt-1 text-xs text-black/40">更新于 {{ fmtDate(it.updated_at) }}</p>
              <p class="mt-1 text-xs font-medium text-ink/70">去上传照片 / 继续编辑 →</p>
            </div>
          </RouterLink>
        </li>
      </ul>
    </section>
  </div>
</template>
