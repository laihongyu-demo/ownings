<script setup>
import { onMounted, ref, computed } from 'vue'
import { api, yuan, accountTypeLabel } from '../api.js'

// 移动端只读看板（需求 4.2：移动端看板简化）。
// 刻意不提供任何编辑入口——移动端一期的职责是「看」，录入留给速录与打卡（M2）。
const accounts = ref([])
const stats = ref(null)
const loading = ref(true)
const error = ref('')

const total = computed(() =>
  accounts.value.filter((a) => a.is_active).reduce((s, a) => s + a.balance_cents, 0),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api.listAccounts()
    accounts.value = res.accounts || []
    const now = new Date()
    const from = new Date(now.getFullYear(), now.getMonth(), 1).toISOString().slice(0, 10)
    const to = new Date(now.getFullYear(), now.getMonth() + 1, 0).toISOString().slice(0, 10)
    stats.value = await api.stats({ from, to })
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-3">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

    <section class="card">
      <p class="text-xs text-black/40">净资产</p>
      <p class="num mt-1 text-3xl font-semibold tracking-tight">¥ {{ yuan(total) }}</p>

      <div v-if="stats" class="mt-4 grid grid-cols-2 gap-3 border-t border-black/5 pt-3">
        <div>
          <p class="text-xs text-black/40">本月收入</p>
          <p class="num mt-0.5 text-lg font-medium text-emerald-600">+{{ yuan(stats.income_cents) }}</p>
        </div>
        <div>
          <p class="text-xs text-black/40">本月支出</p>
          <p class="num mt-0.5 text-lg font-medium text-rose-600">−{{ yuan(stats.expense_cents) }}</p>
        </div>
      </div>
    </section>

    <section class="card">
      <h2 class="mb-2 text-sm font-medium">账户</h2>
      <p v-if="loading" class="py-4 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="accounts.length === 0" class="py-4 text-center text-sm text-black/40">
        还没有账户
      </p>
      <ul v-else class="divide-y divide-black/5">
        <li v-for="a in accounts" :key="a.id" class="flex items-center justify-between py-2.5">
          <div>
            <p class="text-sm" :class="a.is_active ? '' : 'text-black/30 line-through'">{{ a.name }}</p>
            <p class="text-xs text-black/40">{{ accountTypeLabel(a.type) }}</p>
          </div>
          <p class="num text-sm" :class="a.balance_cents < 0 ? 'text-rose-600' : ''">
            {{ yuan(a.balance_cents) }}
          </p>
        </li>
      </ul>
    </section>

    <p class="pt-2 text-center text-xs text-black/30">移动端为只读视图 · 录入请用电脑或 M2 速录</p>
  </div>
</template>
