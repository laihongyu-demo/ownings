<script setup>
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, yuan } from '../api.js'

const items = ref([])
const categories = ref([])
const locations = ref([])
const loading = ref(true)
const error = ref('')

const categoryById = computed(() => new Map(categories.value.map((c) => [c.id, c])))
const locationById = computed(() => new Map(locations.value.map((l) => [l.id, l])))

function categoryName(id) {
  return categoryById.value.get(id)?.name ?? `类目 #${id}`
}

function locationName(id) {
  if (id === null || id === undefined) return '未定位'
  return locationById.value.get(id)?.name ?? `位置 #${id}`
}

function thumbUrl(item) {
  return item.main_photo_id ? `/api/item-photos/${item.main_photo_id}/thumb` : ''
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [itemsRes, catRes, locRes] = await Promise.all([
      api.listItems(false),
      api.listItemCategories(),
      api.listLocations(),
    ])
    items.value = itemsRes.items || []
    categories.value = catRes.categories || []
    locations.value = locRes.locations || []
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
          <h2 class="text-sm font-medium">物品档案</h2>
          <p class="mt-1 text-xs leading-relaxed text-black/50">
            {{
              items.length
                ? `共 ${items.length} 件正式档案，均已上传至少一张照片。`
                : '正式档案需要至少一张照片；无照片的物品会先进入草稿箱。'
            }}
          </p>
        </div>
        <RouterLink to="/items/new" class="btn-primary shrink-0">新建物品</RouterLink>
      </div>

      <p v-if="loading" class="py-8 text-center text-sm text-black/40">加载中…</p>
      <div
        v-else-if="items.length === 0"
        class="mt-5 rounded-xl border border-dashed border-black/10 px-4 py-8 text-center"
      >
        <p class="text-sm text-black/55">还没有正式档案</p>
        <p class="mt-1 text-xs leading-relaxed text-black/40">
          新建物品时可以暂不上传照片，之后在编辑页补照即可转正。
        </p>
        <div class="mt-3 flex flex-wrap items-center justify-center gap-2">
          <RouterLink to="/items/new" class="btn-primary">新建第一件物品</RouterLink>
          <RouterLink to="/items/drafts" class="btn-ghost">查看草稿箱</RouterLink>
        </div>
      </div>

      <ul v-else class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <li v-for="it in items" :key="it.id">
          <RouterLink
            :to="`/items/${it.id}/edit`"
            class="flex gap-3 rounded-xl bg-black/[0.02] p-3 ring-1 ring-black/5 transition hover:bg-black/[0.04]"
          >
            <img
              v-if="it.main_photo_id"
              :src="thumbUrl(it)"
              :alt="`${it.name} 主图`"
              loading="lazy"
              class="h-20 w-20 shrink-0 rounded-lg bg-black/5 object-cover"
            />
            <div v-else class="flex h-20 w-20 shrink-0 items-center justify-center rounded-lg bg-black/5 text-xs text-black/30">
              无照片
            </div>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="truncate text-sm font-medium">{{ it.name }}</span>
                <span
                  class="rounded-md px-1.5 py-0.5 text-[11px]"
                  :class="
                    it.item_type === 'asset'
                      ? 'bg-indigo-50 text-indigo-700'
                      : 'bg-emerald-50 text-emerald-700'
                  "
                >
                  {{ it.item_type === 'asset' ? '资产' : '消耗品' }}
                </span>
              </div>
              <p v-if="it.alias" class="mt-0.5 truncate text-xs text-black/40">{{ it.alias }}</p>
              <p class="mt-1 truncate text-xs text-black/45">
                {{ categoryName(it.category_id) }} · {{ locationName(it.location_id) }}
              </p>
              <p class="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-black/40">
                <span v-if="it.purchase_price_cents !== null && it.purchase_price_cents !== undefined" class="num">
                  ¥{{ yuan(it.purchase_price_cents) }}
                </span>
                <span v-if="it.purchase_date">购入 {{ it.purchase_date }}</span>
                <span>照片 {{ it.photo_count }} 张</span>
              </p>
            </div>
          </RouterLink>
        </li>
      </ul>
    </section>
  </div>
</template>
