<script setup>
import { onMounted, ref, computed } from 'vue'
import { api, yuan, accountTypeLabel, ACCOUNT_TYPES, toLocalDate } from '../api.js'

const accounts = ref([])
const stats = ref(null)
const loading = ref(true)
const error = ref('')
const showForm = ref(false)
const saving = ref(false)
const form = ref({ name: '', type: 'debit', opening: '0.00', date: today() })
// 编辑中的账户（null 表示没有在编辑）
const editing = ref(null)

function today() {
  return toLocalDate()
}

// 总资产 = 所有启用账户余额之和。信用卡负余额自然作为减项（需求 7.15）。
const total = computed(() =>
  accounts.value.filter((a) => a.is_active).reduce((sum, a) => sum + a.balance_cents, 0),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api.listAccounts()
    accounts.value = res.accounts || []
    const now = new Date()
    const from = toLocalDate(new Date(now.getFullYear(), now.getMonth(), 1))
    const to = toLocalDate(new Date(now.getFullYear(), now.getMonth() + 1, 0))
    stats.value = await api.stats({ from, to })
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
    const cents = Math.round(parseFloat(form.value.opening || '0') * 100)
    await api.createAccount({
      name: form.value.name,
      type: form.value.type,
      opening_balance_cents: cents,
      opening_date: form.value.date,
    })
    form.value = { name: '', type: 'debit', opening: '0.00', date: today() }
    showForm.value = false
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

onMounted(load)

function startEdit(a) {
  editing.value = { id: a.id, name: a.name, type: a.type, description: a.description || '' }
}

async function saveEdit() {
  const e = editing.value
  if (!e) return
  saving.value = true
  error.value = ''
  try {
    await api.updateAccount(e.id, { name: e.name, type: e.type, description: e.description })
    editing.value = null
    await load()
  } catch (err) {
    error.value = err.message
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

    <!-- 净资产 + 本月收支 -->
    <section class="card">
      <div class="flex items-start justify-between">
        <div>
          <p class="text-xs text-black/40">净资产（启用账户合计）</p>
          <p class="num mt-1 text-3xl font-semibold tracking-tight">
            ¥ {{ yuan(total) }}
          </p>
        </div>
        <button class="btn-ghost" @click="showForm = !showForm">
          {{ showForm ? '取消' : '新建账户' }}
        </button>
      </div>

      <div v-if="stats" class="mt-5 grid grid-cols-3 gap-3 border-t border-black/5 pt-4 text-sm">
        <div>
          <p class="text-xs text-black/40">本月收入</p>
          <p class="num mt-0.5 text-base font-medium text-emerald-600">+{{ yuan(stats.income_cents) }}</p>
        </div>
        <div>
          <p class="text-xs text-black/40">本月支出</p>
          <p class="num mt-0.5 text-base font-medium text-rose-600">−{{ yuan(stats.expense_cents) }}</p>
        </div>
        <div>
          <p class="text-xs text-black/40">本月净额</p>
          <p class="num mt-0.5 text-base font-medium">{{ yuan(stats.net_cents) }}</p>
        </div>
      </div>
    </section>

    <!-- 空状态：账户是记账的前置条件，不能让用户自己去找入口 -->
    <section v-if="!loading && accounts.length === 0 && !showForm" class="card text-center">
      <p class="text-sm font-medium">还没有账户</p>
      <p class="mx-auto mt-1 max-w-md text-xs leading-relaxed text-black/50">
        账户是记账的起点——账单导入、流水、统计都挂在账户上。
        先建一个（比如「支付宝」「招商储蓄卡」），再导入账单。
      </p>
      <button class="btn-primary mt-4" @click="showForm = true">创建第一个账户</button>
    </section>

    <!-- 新建账户 -->
    <section v-if="showForm" class="card">
      <h2 class="mb-3 text-sm font-medium">新建账户</h2>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label class="label">名称</label>
          <input v-model="form.name" class="input" placeholder="招商储蓄卡" />
        </div>
        <div>
          <label class="label">类型</label>
          <select v-model="form.type" class="input">
            <option v-for="t in ACCOUNT_TYPES" :key="t.value" :value="t.value">{{ t.label }}</option>
          </select>
        </div>
        <div>
          <label class="label">期初余额（元，信用卡填负数）</label>
          <input v-model="form.opening" class="input num" inputmode="decimal" />
        </div>
        <div>
          <label class="label">期初日期</label>
          <input v-model="form.date" type="date" class="input" />
        </div>
      </div>
      <div class="mt-4 flex justify-end">
        <button class="btn-primary" :disabled="saving || !form.name" @click="submit">
          {{ saving ? '保存中…' : '保存' }}
        </button>
      </div>
    </section>

    <!-- 账户列表 -->
    <section class="card">
      <h2 class="mb-3 text-sm font-medium">账户</h2>
      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="accounts.length === 0" class="py-6 text-center text-sm text-black/40">
        还没有账户，先建一个吧
      </p>
      <ul v-else class="divide-y divide-black/5">
        <li v-for="a in accounts" :key="a.id" class="py-3">
          <!-- 查看态 -->
          <div v-if="editing?.id !== a.id" class="group flex items-center justify-between">
            <div class="min-w-0">
              <p class="text-sm font-medium" :class="a.is_active ? '' : 'text-black/30 line-through'">
                {{ a.name }}
              </p>
              <p class="truncate text-xs text-black/40">
                {{ accountTypeLabel(a.type) }}
                <span v-if="a.description"> · {{ a.description }}</span>
                <span v-if="!a.is_active"> · 已停用</span>
              </p>
            </div>
            <div class="flex items-center gap-3">
              <p
                class="num text-sm font-medium"
                :class="a.balance_cents < 0 ? 'text-rose-600' : ''"
              >
                {{ yuan(a.balance_cents) }}
              </p>
              <button
                class="text-xs text-black/30 opacity-0 transition group-hover:opacity-100 hover:text-ink"
                @click="startEdit(a)"
              >
                编辑
              </button>
            </div>
          </div>

          <!-- 编辑态 -->
          <div v-else class="space-y-2">
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <div>
                <label class="label">名称</label>
                <input v-model="editing.name" class="input" />
              </div>
              <div>
                <label class="label">类型</label>
                <select v-model="editing.type" class="input">
                  <option v-for="t in ACCOUNT_TYPES" :key="t.value" :value="t.value">{{ t.label }}</option>
                </select>
              </div>
              <div class="sm:col-span-2">
                <label class="label">描述（可选）</label>
                <input v-model="editing.description" class="input" placeholder="例如：工资卡 / 尾号 0645" />
              </div>
            </div>
            <div class="flex justify-end gap-2">
              <button class="btn-ghost" @click="editing = null">取消</button>
              <button class="btn-primary" :disabled="saving || !editing.name.trim()" @click="saveEdit">
                {{ saving ? '保存中…' : '保存' }}
              </button>
            </div>
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>
