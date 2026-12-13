<script setup>
import { onMounted, ref, computed } from 'vue'
import { RouterLink } from 'vue-router'
import { api, yuan, accountTypeLabel } from '../api.js'

const accounts = ref([])
const transactions = ref([])
const loading = ref(true)
const error = ref('')
const saving = ref(false)
const filterAccount = ref('')

const form = ref({
  account_id: '',
  amount: '0.00',
  direction: 'expense',
  occur_date: new Date().toISOString().slice(0, 10),
  merchant: '',
  memo: '',
})

const directionLabel = { income: '收入', expense: '支出', neutral: '中性' }
const directionClass = {
  income: 'text-emerald-600',
  expense: 'text-rose-600',
  neutral: 'text-black/40',
}

const filtered = computed(() =>
  filterAccount.value
    ? transactions.value.filter((t) => t.account_id === Number(filterAccount.value))
    : transactions.value,
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [accRes, txRes] = await Promise.all([api.listAccounts(), api.listTransactions({ limit: 100 })])
    accounts.value = accRes.accounts || []
    transactions.value = txRes.transactions || []
    if (!form.value.account_id && accounts.value.length) {
      form.value.account_id = accounts.value.find((a) => a.is_active)?.id ?? ''
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function submit() {
  saving.value = true
  error.value = ''
  try {
    await api.createTransaction({
      account_id: Number(form.value.account_id),
      amount_cents: Math.round(parseFloat(form.value.amount || '0') * 100),
      direction: form.value.direction,
      occur_date: form.value.occur_date,
      merchant: form.value.merchant,
      memo: form.value.memo,
    })
    form.value.amount = '0.00'
    form.value.merchant = ''
    form.value.memo = ''
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

async function remove(tx) {
  if (!confirm(`把这条 ${yuan(tx.amount_cents)} 的流水移入回收站？`)) return
  try {
    await api.deleteTransaction(tx.id)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

function accountName(id) {
  return accounts.value.find((a) => a.id === id)?.name ?? `#${id}`
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

    <p
      v-if="!loading && accounts.length === 0"
      class="rounded-xl bg-amber-50 px-4 py-3 text-sm text-amber-800"
    >
      还没有账户，流水必须记在某个账户下。
      <RouterLink to="/overview" class="font-medium underline">去总览创建账户 →</RouterLink>
    </p>

    <!-- 快速记账 -->
    <section class="card">
      <h2 class="mb-3 text-sm font-medium">记一笔</h2>
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div class="col-span-2 sm:col-span-1">
          <label class="label">账户</label>
          <select v-model="form.account_id" class="input">
            <option v-for="a in accounts.filter((x) => x.is_active)" :key="a.id" :value="a.id">
              {{ a.name }}
            </option>
          </select>
        </div>
        <div>
          <label class="label">金额（元）</label>
          <input v-model="form.amount" class="input num" inputmode="decimal" />
        </div>
        <div>
          <label class="label">方向</label>
          <select v-model="form.direction" class="input">
            <option value="expense">支出</option>
            <option value="income">收入</option>
            <option value="neutral">中性（不计收支）</option>
          </select>
        </div>
        <div>
          <label class="label">日期</label>
          <input v-model="form.occur_date" type="date" class="input" />
        </div>
        <div class="col-span-2">
          <label class="label">商户 / 备注</label>
          <input v-model="form.merchant" class="input" placeholder="便利店" />
        </div>
      </div>
      <div class="mt-3 flex justify-end">
        <button class="btn-primary" :disabled="saving || !form.account_id" @click="submit">
          {{ saving ? '保存中…' : '保存' }}
        </button>
      </div>
    </section>

    <!-- 流水列表 -->
    <section class="card">
      <div class="mb-3 flex items-center justify-between">
        <h2 class="text-sm font-medium">流水</h2>
        <select v-model="filterAccount" class="input w-40 text-xs">
          <option value="">全部账户</option>
          <option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.name }}</option>
        </select>
      </div>

      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="filtered.length === 0" class="py-6 text-center text-sm text-black/40">
        没有流水
      </p>
      <ul v-else class="divide-y divide-black/5">
        <li v-for="t in filtered" :key="t.id" class="group flex items-center justify-between py-3">
          <div class="min-w-0">
            <p class="truncate text-sm">
              {{ t.merchant || t.memo || '（无商户）' }}
              <span
                v-if="t.is_transfer"
                class="ml-1 rounded bg-black/5 px-1.5 py-0.5 text-[10px] text-black/50"
                >转账</span
              >
            </p>
            <p class="mt-0.5 text-xs text-black/40">
              {{ t.occur_date.slice(0, 10) }} · {{ accountName(t.account_id) }} ·
              {{ directionLabel[t.direction] }}
            </p>
          </div>
          <div class="flex items-center gap-3">
            <span class="num text-sm font-medium" :class="directionClass[t.direction]">
              {{ t.direction === 'expense' ? '−' : t.direction === 'income' ? '+' : '' }}{{ yuan(t.amount_cents) }}
            </span>
            <button
              class="rounded px-1 text-xs text-black/30 opacity-0 transition group-hover:opacity-100 hover:text-rose-600"
              title="移入回收站"
              @click="remove(t)"
            >
              删除
            </button>
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>
