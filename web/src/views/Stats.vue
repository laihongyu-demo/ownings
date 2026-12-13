<script setup>
import { onMounted, ref, computed } from 'vue'
import { api, yuan } from '../api.js'

const from = ref(monthStart(0))
const to = ref(monthEnd(0))
const data = ref(null)
const loading = ref(false)
const error = ref('')

function monthStart(offset) {
  const d = new Date()
  return new Date(d.getFullYear(), d.getMonth() + offset, 1).toISOString().slice(0, 10)
}
function monthEnd(offset) {
  const d = new Date()
  return new Date(d.getFullYear(), d.getMonth() + offset + 1, 0).toISOString().slice(0, 10)
}

const maxExpense = computed(() =>
  Math.max(1, ...(data.value?.by_category || []).map((c) => c.expense_cents)),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await api.stats({ from: from.value, to: to.value })
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function preset(kind) {
  if (kind === 'thisMonth') {
    from.value = monthStart(0)
    to.value = monthEnd(0)
  } else if (kind === 'lastMonth') {
    from.value = monthStart(-1)
    to.value = monthEnd(-1)
  } else if (kind === 'thisYear') {
    const d = new Date()
    from.value = `${d.getFullYear()}-01-01`
    to.value = `${d.getFullYear()}-12-31`
  }
  load()
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

    <section class="card">
      <div class="flex flex-wrap items-end gap-3">
        <div>
          <label class="label">起</label>
          <input v-model="from" type="date" class="input w-40" />
        </div>
        <div>
          <label class="label">止</label>
          <input v-model="to" type="date" class="input w-40" />
        </div>
        <button class="btn-primary" @click="load">查询</button>
        <div class="ml-auto flex gap-1 text-xs">
          <button class="btn-ghost !px-2 !py-1" @click="preset('thisMonth')">本月</button>
          <button class="btn-ghost !px-2 !py-1" @click="preset('lastMonth')">上月</button>
          <button class="btn-ghost !px-2 !py-1" @click="preset('thisYear')">今年</button>
        </div>
      </div>
    </section>

    <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>

    <template v-else-if="data">
      <section class="card grid grid-cols-3 gap-3 text-sm">
        <div>
          <p class="text-xs text-black/40">收入</p>
          <p class="num mt-1 text-xl font-semibold text-emerald-600">{{ yuan(data.income_cents) }}</p>
        </div>
        <div>
          <p class="text-xs text-black/40">支出</p>
          <p class="num mt-1 text-xl font-semibold text-rose-600">{{ yuan(data.expense_cents) }}</p>
        </div>
        <div>
          <p class="text-xs text-black/40">净额</p>
          <p class="num mt-1 text-xl font-semibold">{{ yuan(data.net_cents) }}</p>
        </div>
      </section>

      <section class="card">
        <h2 class="mb-3 text-sm font-medium">分类占比</h2>
        <p v-if="data.by_category.length === 0" class="py-4 text-center text-sm text-black/40">
          该区间没有收支
        </p>
        <ul v-else class="space-y-2">
          <li v-for="c in data.by_category" :key="c.name">
            <div class="flex items-baseline justify-between text-xs">
              <span>{{ c.name }}</span>
              <span class="num text-black/50">{{ yuan(c.expense_cents) }}</span>
            </div>
            <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-black/5">
              <div
                class="h-full rounded-full bg-ink/70"
                :style="{ width: Math.max(2, (c.expense_cents / maxExpense) * 100) + '%' }"
              />
            </div>
          </li>
        </ul>
        <p class="mt-3 text-xs text-black/40">
          提示：未分类占比高时，去「流水」给商户归类并勾选记住规则，下次会自动归好。
        </p>
      </section>

      <section class="card">
        <h2 class="mb-3 text-sm font-medium">按月</h2>
        <table class="w-full text-sm">
          <thead class="text-left text-xs text-black/40">
            <tr>
              <th class="py-1 font-normal">月份</th>
              <th class="py-1 text-right font-normal">收入</th>
              <th class="py-1 text-right font-normal">支出</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="m in data.by_month" :key="m.month" class="border-t border-black/5">
              <td class="py-1.5">{{ m.month }}</td>
              <td class="num py-1.5 text-right text-emerald-600">{{ yuan(m.income_cents) }}</td>
              <td class="num py-1.5 text-right text-rose-600">{{ yuan(m.expense_cents) }}</td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>
  </div>
</template>
