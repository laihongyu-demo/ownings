<script setup>
import { onMounted, ref, computed } from 'vue'
import { api, yuan, accountTypeLabel, ACCOUNT_TYPES, toLocalDate } from '../api.js'

const accounts = ref([])
const groups = ref([])
const stats = ref(null)
const loading = ref(true)
const error = ref('')
const showForm = ref(false)
const saving = ref(false)
const form = ref({
  name: '', type: 'debit', opening: '0.00', date: toLocalDate(), group_id: '',
  billing_day: '', due_day: '', balance_mode: 'ledger',
})
// 编辑中的账户（null 表示没有在编辑）
const editing = ref(null)
// 分组管理
const showGroupForm = ref(false)
const newGroup = ref({ name: '', kind: 'custom' })

// 总资产 = 所有启用账户余额之和。信用卡负余额自然作为减项（需求 7.15）。
const total = computed(() =>
  accounts.value.filter((a) => a.is_active).reduce((sum, a) => sum + a.balance_cents, 0),
)

// 按分组归集：分组顺序按接口返回，未分组放最后。
// 分组合计只统计启用账户（与「净资产」口径一致）。
const grouped = computed(() => {
  const byGroup = new Map()
  for (const g of groups.value) byGroup.set(g.id, { group: g, accounts: [] })
  const ungrouped = { group: null, accounts: [] }

  for (const a of accounts.value) {
    const bucket = a.group_id && byGroup.has(a.group_id) ? byGroup.get(a.group_id) : ungrouped
    bucket.accounts.push(a)
  }

  const totalOf = (bucket) =>
    bucket.accounts.filter((a) => a.is_active).reduce((s, a) => s + a.balance_cents, 0)

  const out = []
  for (const bucket of byGroup.values()) {
    if (bucket.accounts.length === 0) continue
    out.push({ ...bucket, sum: totalOf(bucket) })
  }
  if (ungrouped.accounts.length > 0) out.push({ ...ungrouped, sum: totalOf(ungrouped) })
  return out
})

function groupName(id) {
  return groups.value.find((g) => g.id === id)?.name ?? ''
}

const GROUP_KINDS = [
  { value: 'platform', label: '平台（支付宝/微信）' },
  { value: 'bank', label: '银行' },
  { value: 'custom', label: '自定义' },
]

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [accRes, groupRes] = await Promise.all([api.listAccounts(), api.listAccountGroups()])
    accounts.value = accRes.accounts || []
    groups.value = groupRes.groups || []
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
      group_id: form.value.group_id ? Number(form.value.group_id) : null,
      billing_day: form.value.billing_day ? Number(form.value.billing_day) : 0,
      due_day: form.value.due_day ? Number(form.value.due_day) : 0,
      balance_mode: form.value.balance_mode,
    })
    form.value = {
      name: '', type: 'debit', opening: '0.00', date: toLocalDate(), group_id: '',
      billing_day: '', due_day: '', balance_mode: 'ledger',
    }
    showForm.value = false
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

function startEdit(a) {
  editing.value = {
    id: a.id, name: a.name, type: a.type,
    description: a.description || '',
    group_id: a.group_id ? String(a.group_id) : '',
    billing_day: a.billing_day ?? '',
    due_day: a.due_day ?? '',
    balance_mode: a.balance_mode || 'ledger',
  }
}

async function saveEdit() {
  const e = editing.value
  if (!e) return
  saving.value = true
  error.value = ''
  try {
    await api.updateAccount(e.id, {
      name: e.name,
      type: e.type,
      description: e.description,
      group_id: e.group_id ? Number(e.group_id) : null,
      clear_group: !e.group_id,
      billing_day: e.billing_day ? Number(e.billing_day) : 0,
      due_day: e.due_day ? Number(e.due_day) : 0,
      balance_mode: e.balance_mode,
    })
    editing.value = null
    await load()
  } catch (err) {
    error.value = err.message
  } finally {
    saving.value = false
  }
}

// 快照模式账户：定期更新结余，收益由前后两次快照倒算
async function updateSnapshot(a) {
  const input = prompt(
    `「${a.name}」当前结余（元）\n填入最新持仓市值，收益会自动按上次结余倒算`,
    (a.balance_cents / 100).toFixed(2),
  )
  if (input === null) return
  const cents = Math.round(parseFloat(input) * 100)
  if (!Number.isFinite(cents)) {
    error.value = '结余金额不合法'
    return
  }
  try {
    const res = await api.addSnapshot(a.id, { balance_cents: cents, date: toLocalDate() })
    const gain = res.snapshot?.gain_cents ?? 0
    alert(`已更新结余。相对上次的收益：${yuan(gain)}`)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function createGroup() {
  if (!newGroup.value.name.trim()) return
  saving.value = true
  error.value = ''
  try {
    await api.createAccountGroup({ name: newGroup.value.name.trim(), kind: newGroup.value.kind })
    newGroup.value = { name: '', kind: 'custom' }
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

async function removeGroup(g) {
  if (!confirm(`删除分组「${g.name}」？（组内账户会先移出）`)) return
  try {
    await api.deleteAccountGroup(g.id)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

// 分组默认账户：按组导入时未命中分流规则的记录落到这里
async function setGroupDefault(g, accountId) {
  try {
    if (accountId) {
      await api.updateAccountGroup(g.id, { default_account_id: Number(accountId) })
    } else {
      await api.updateAccountGroup(g.id, { clear_default: true })
    }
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

    <!-- 空状态：账户是记账的前置条件 -->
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
          <label class="label">所属分组（可选）</label>
          <select v-model="form.group_id" class="input">
            <option value="">不分组</option>
            <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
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
        <div>
          <label class="label">余额模式</label>
          <select v-model="form.balance_mode" class="input">
            <option value="ledger">流水推算（默认）</option>
            <option value="snapshot">快照为准（基金等）</option>
          </select>
        </div>
        <template v-if="form.type === 'credit_card'">
          <div>
            <label class="label">账单日（1–28，可选）</label>
            <input v-model="form.billing_day" type="number" min="1" max="28" class="input" />
          </div>
          <div>
            <label class="label">还款日（1–28，可选）</label>
            <input v-model="form.due_day" type="number" min="1" max="28" class="input" />
          </div>
        </template>
      </div>
      <div class="mt-4 flex justify-end">
        <button class="btn-primary" :disabled="saving || !form.name" @click="submit">
          {{ saving ? '保存中…' : '保存' }}
        </button>
      </div>
    </section>

    <!-- 账户列表（按分组） -->
    <section class="card">
      <div class="mb-3 flex items-center justify-between">
        <h2 class="text-sm font-medium">账户</h2>
        <button class="text-xs text-black/40 hover:text-ink" @click="showGroupForm = !showGroupForm">
          {{ showGroupForm ? '取消' : '管理分组' }}
        </button>
      </div>

      <!-- 新建分组 -->
      <div v-if="showGroupForm" class="mb-4 rounded-xl bg-black/[0.03] p-3">
        <div class="flex flex-wrap items-end gap-2">
          <div class="flex-1">
            <label class="label">新建分组</label>
            <input v-model="newGroup.name" class="input" placeholder="例如：支付宝 / 招商银行" />
          </div>
          <div>
            <label class="label">类型</label>
            <select v-model="newGroup.kind" class="input w-40">
              <option v-for="k in GROUP_KINDS" :key="k.value" :value="k.value">{{ k.label }}</option>
            </select>
          </div>
          <button class="btn-primary" :disabled="saving || !newGroup.name.trim()" @click="createGroup">
            添加
          </button>
        </div>
        <ul v-if="groups.length" class="mt-3 divide-y divide-black/5">
          <li
            v-for="g in groups"
            :key="g.id"
            class="flex flex-wrap items-center gap-2 py-2 text-xs"
          >
            <span class="min-w-20 font-medium">{{ g.name }}</span>
            <select
              :value="g.default_account_id || ''"
              class="input !py-1 text-xs"
              style="width: 11rem"
              @change="setGroupDefault(g, $event.target.value)"
            >
              <option value="">默认账户：未设置</option>
              <option
                v-for="a in accounts.filter((x) => x.group_id === g.id)"
                :key="a.id"
                :value="a.id"
              >
                {{ a.name }}
              </option>
            </select>
            <button
              class="text-black/20 opacity-0 transition group-hover:opacity-100 hover:text-rose-600"
              @click="removeGroup(g)"
            >
              ×
            </button>
          </li>
        </ul>
      </div>

      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="accounts.length === 0" class="py-6 text-center text-sm text-black/40">
        还没有账户，先建一个吧
      </p>
      <div v-else class="space-y-5">
        <div v-for="bucket in grouped" :key="bucket.group ? bucket.group.id : 'ungrouped'">
          <!-- 分组头：名称 + 合计 -->
          <div class="flex items-baseline justify-between border-b border-black/5 pb-1">
            <span class="text-xs font-medium text-black/50">
              {{ bucket.group ? bucket.group.name : '未分组' }}
            </span>
            <span class="num text-xs font-medium text-black/60">{{ yuan(bucket.sum) }}</span>
          </div>

          <ul class="divide-y divide-black/5">
            <li v-for="a in bucket.accounts" :key="a.id" class="py-3">
              <!-- 查看态 -->
              <div v-if="editing?.id !== a.id" class="group flex items-center justify-between">
                <div class="min-w-0">
                  <p class="text-sm font-medium" :class="a.is_active ? '' : 'text-black/30 line-through'">
                    {{ a.name }}
                  </p>
                  <p class="truncate text-xs text-black/40">
                    {{ accountTypeLabel(a.type) }}
                    <span v-if="a.description"> · {{ a.description }}</span>
                    <span v-if="a.balance_mode === 'snapshot'"> · 快照模式</span>
                    <span v-if="!a.is_active"> · 已停用</span>
                  </p>
                </div>
              <div class="flex items-center gap-3">
                <button
                  v-if="a.balance_mode === 'snapshot' && a.is_active"
                  class="text-xs text-black/40 underline"
                  @click="updateSnapshot(a)"
                >
                  更新结余
                </button>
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
                  <div>
                    <label class="label">所属分组</label>
                    <select v-model="editing.group_id" class="input">
                      <option value="">不分组</option>
                      <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
                    </select>
                  </div>
                  <div>
                    <label class="label">描述（可选）</label>
                    <input v-model="editing.description" class="input" placeholder="例如：工资卡 / 尾号 0645" />
                  </div>
                  <div>
                    <label class="label">余额模式</label>
                    <select v-model="editing.balance_mode" class="input">
                      <option value="ledger">流水推算（默认）</option>
                      <option value="snapshot">快照为准（基金等）</option>
                    </select>
                  </div>
                  <template v-if="editing.type === 'credit_card'">
                    <div>
                      <label class="label">账单日（1–28）</label>
                      <input v-model="editing.billing_day" type="number" min="1" max="28" class="input" />
                    </div>
                    <div>
                      <label class="label">还款日（1–28）</label>
                      <input v-model="editing.due_day" type="number" min="1" max="28" class="input" />
                    </div>
                  </template>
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
        </div>
      </div>
    </section>
  </div>
</template>
