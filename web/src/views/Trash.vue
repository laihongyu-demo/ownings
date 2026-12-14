<script setup>
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, yuan, fmtDate } from '../api.js'

// 回收站每项形如 { transaction, expires_at, expired }
const items = ref([])
const loading = ref(true)
const error = ref('')
const selected = ref([])

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api.listTrash()
    items.value = res.items || []
    selected.value = []
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function toggle(id) {
  const i = selected.value.indexOf(id)
  if (i >= 0) selected.value.splice(i, 1)
  else selected.value.push(id)
}

async function restoreBatch(ids) {
  if (!ids.length) return
  try {
    await api.batchRestoreTrash(ids)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function purge(tx) {
  if (!confirm('永久删除这笔流水？此操作不可恢复。')) return
  try {
    await api.purgeTransaction(tx.id)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

    <section class="card">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-medium">回收站</h2>
          <p class="mt-1 text-xs text-black/50">
            删除的流水先到这里，可以随时恢复。超过保留期的记录会在下次打开时清理。
          </p>
        </div>
        <RouterLink to="/transactions" class="text-xs text-black/50 underline">← 返回流水</RouterLink>
      </div>

      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="items.length === 0" class="py-6 text-center text-sm text-black/40">回收站是空的</p>
      <template v-else>
        <div class="mt-3 flex items-center justify-between text-xs text-black/40">
          <span>{{ selected.length ? `已选 ${selected.length} 笔` : `共 ${items.length} 笔` }}</span>
          <button
            v-if="selected.length"
            class="btn-primary !px-3 !py-1"
            @click="restoreBatch(selected)"
          >
            恢复所选
          </button>
        </div>
        <ul class="mt-2 divide-y divide-black/5">
          <li v-for="it in items" :key="it.transaction.id" class="flex items-center gap-3 py-2">
            <input
              type="checkbox"
              :checked="selected.includes(it.transaction.id)"
              @change="toggle(it.transaction.id)"
            />
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm">
                {{ it.transaction.display_name || it.transaction.raw_description || it.transaction.merchant || '（无描述）' }}
              </p>
              <p class="text-xs text-black/40">保留至 {{ fmtDate(it.expires_at) }}</p>
            </div>
            <span class="num text-sm">{{ yuan(it.transaction.amount_cents) }}</span>
            <button class="text-xs text-black/50 underline" @click="restoreBatch([it.transaction.id])">恢复</button>
            <button class="text-xs text-rose-500" @click="purge(it.transaction)">永久删除</button>
          </li>
        </ul>
      </template>
    </section>
  </div>
</template>
