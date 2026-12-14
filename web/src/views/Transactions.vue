<script setup>
import { onMounted, ref, computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, yuan, fmtDate, toLocalDate } from '../api.js'

const accounts = ref([])
const transactions = ref([])
const categories = ref([])
const loading = ref(true)
const error = ref('')
const saving = ref(false)
const filterAccount = ref('')
const filterCategory = ref('')
const filterTag = ref('')
const tags = ref([])
// 全局搜索词（走后端 LIKE，匹配自定义名称/商品名/商户/备注）
const search = ref('')
// 批量操作选中的交易 id
const selected = ref([])
const batchTag = ref('')
const batchCategory = ref('')
let searchTimer = null
// 正在行内编辑的交易 id（null 表示没有）
const editingId = ref(null)
const editForm = ref({ display_name: '', memo: '', category_id: '', tag_ids: [], new_tag: '' })

const form = ref({
  account_id: '',
  amount: '0.00',
  direction: 'expense',
  occur_date: toLocalDate(),
  merchant: '',
  memo: '',
  category_id: '',
})

const directionLabel = { income: '收入', expense: '支出', neutral: '中性' }
const directionClass = {
  income: 'text-emerald-600',
  expense: 'text-rose-600',
  neutral: 'text-black/40',
}

const categoryName = (id) => categories.value.find((c) => c.id === id)?.name ?? ''

// 选择器里按层级显示：二级分类显示为「父级 / 子级」
function catalogLabel(c) {
  if (!c.parent_id) return c.name
  const parent = categories.value.find((p) => p.id === c.parent_id)
  return parent ? parent.name + ' / ' + c.name : c.name
}

// 方向决定可选分类：支出只能选支出类，收入只能选收入类，中性两类都可以
const selectableCategories = computed(() => {
  const d = form.value.direction
  if (d === 'neutral') return categories.value
  return categories.value.filter((c) => c.kind === d)
})

// 切换方向后，原先选的分类可能不属于新方向，必须清掉
watch(
  () => form.value.direction,
  () => {
    if (!form.value.category_id) return
    const ok = selectableCategories.value.some((c) => String(c.id) === String(form.value.category_id))
    if (!ok) form.value.category_id = ''
  },
)

const filtered = computed(() =>
  transactions.value.filter((t) => {
    if (filterAccount.value && t.account_id !== Number(filterAccount.value)) return false
    if (filterCategory.value === 'uncategorized') return !t.category_id
    if (filterCategory.value && t.category_id !== Number(filterCategory.value)) return false
    if (filterTag.value && !(t.tags || []).some((x) => x.id === Number(filterTag.value))) return false
    return true
  }),
)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [accRes, txRes, catRes, tagRes] = await Promise.all([
      api.listAccounts(),
      api.listTransactions({ limit: 200, q: search.value || undefined }),
      api.listCategories(),
      api.listTags(),
    ])
    accounts.value = accRes.accounts || []
    transactions.value = txRes.transactions || []
    categories.value = catRes.categories || []
    tags.value = tagRes.tags || []
    // 重新加载后清空选择，避免选中已不在列表里的交易
    selected.value = []
    if (!form.value.account_id) {
      form.value.account_id = accounts.value.find((a) => a.is_active)?.id ?? ''
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

// 搜索防抖：输入停顿 300ms 才请求，避免逐字打请求
watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(load, 300)
})

// 按日期分组（列表已按时间倒序，这里保持顺序）
const groups = computed(() => {
  const out = []
  for (const t of filtered.value) {
    const key = fmtDate(t.occur_date)
    let g = out[out.length - 1]
    if (!g || g.date !== key) {
      g = { date: key, items: [], expense: 0, income: 0 }
      out.push(g)
    }
    g.items.push(t)
    if (t.direction === 'expense') g.expense += t.amount_cents
    if (t.direction === 'income' && !t.refund_of) g.income += t.amount_cents
  }
  return out
})

const allSelected = computed(
  () => filtered.value.length > 0 && selected.value.length === filtered.value.length,
)

function toggleSelect(id) {
  const i = selected.value.indexOf(id)
  if (i >= 0) selected.value.splice(i, 1)
  else selected.value.push(id)
}

function toggleSelectAll() {
  if (allSelected.value) selected.value = []
  else selected.value = filtered.value.map((t) => t.id)
}

async function batchDelete() {
  if (selected.value.length === 0) return
  if (!confirm(`把选中的 ${selected.value.length} 笔移入回收站？可在回收站恢复。`)) return
  try {
    await api.batchDeleteTransactions(selected.value)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function batchApplyCategory() {
  if (!batchCategory.value || selected.value.length === 0) return
  try {
    if (batchCategory.value === '__clear__') {
      await api.batchSetCategory(selected.value, { clear_category: true })
    } else {
      await api.batchSetCategory(selected.value, { category_id: Number(batchCategory.value) })
    }
    batchCategory.value = ''
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function batchApplyTag(mode) {
  if (!batchTag.value || selected.value.length === 0) return
  try {
    await api.batchSetTags(selected.value, { tag_ids: [Number(batchTag.value)], mode })
    batchTag.value = ''
    await load()
  } catch (e) {
    error.value = e.message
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
      category_id: form.value.category_id ? Number(form.value.category_id) : null,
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

// 给一笔支出登记退款：生成收入方向的关联交易，统计时按冲减处理。
async function refund(tx) {
  const input = prompt('退款金额（元）', (tx.amount_cents / 100).toFixed(2))
  if (input === null) return
  const cents = Math.round(parseFloat(input) * 100)
  if (!Number.isFinite(cents) || cents <= 0) {
    error.value = '退款金额不合法'
    return
  }
  try {
    await api.refundTransaction(tx.id, {
      amount_cents: cents,
      occur_date: toLocalDate(),
    })
    await load()
  } catch (e) {
    error.value = e.message
  }
}

const accountName = (id) => accounts.value.find((a) => a.id === id)?.name ?? `#${id}`

// 主标题优先级：用户自定义名称 > 平台原始商品名 > 商户 > 备注
function headline(t) {
  return t.display_name || t.raw_description || t.merchant || t.memo || '（无描述）'
}

function startEdit(t) {
  editingId.value = t.id
  editForm.value = {
    display_name: t.display_name || '',
    memo: t.memo || '',
    category_id: t.category_id ? String(t.category_id) : '',
    tag_ids: (t.tags || []).map((x) => x.id),
    new_tag: '',
  }
}

// 行内新建标签并立即勾选
async function addTagInEdit() {
  const name = editForm.value.new_tag.trim()
  if (!name) return
  try {
    const tag = await api.createTag(name)
    if (!tags.value.some((x) => x.id === tag.id)) tags.value.push(tag)
    if (!editForm.value.tag_ids.includes(tag.id)) editForm.value.tag_ids.push(tag.id)
    editForm.value.new_tag = ''
  } catch (e) {
    error.value = e.message
  }
}

function toggleTagInEdit(id) {
  const i = editForm.value.tag_ids.indexOf(id)
  if (i >= 0) editForm.value.tag_ids.splice(i, 1)
  else editForm.value.tag_ids.push(id)
}

// 保存行内编辑：名称、分类、备注。归类改错了随时能再改。
async function saveEdit(t) {
  const f = editForm.value
  const remember =
    f.category_id && !t.category_id && t.merchant
      ? confirm(`记住规则：以后「${t.merchant}」自动归到这个分类？`)
      : false
  try {
    await api.updateTransaction(t.id, {
      display_name: f.display_name,
      memo: f.memo,
      category_id: f.category_id ? Number(f.category_id) : null,
      clear_category: !f.category_id,
    })
    await api.setTransactionTags(t.id, f.tag_ids)
    if (remember) {
      await api.setTransactionCategory(t.id, {
        category_id: Number(f.category_id),
        remember_keyword: t.merchant,
      })
    }
    editingId.value = null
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
        <div>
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
        <div class="col-span-2 sm:col-span-2">
          <label class="label">分类</label>
          <select v-model="form.category_id" class="input">
            <option value="">未分类</option>
            <option v-for="c in selectableCategories" :key="c.id" :value="c.id">{{ catalogLabel(c) }}</option>
          </select>
        </div>
        <div class="col-span-2">
          <label class="label">商户</label>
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
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-medium">
          流水
          <RouterLink to="/trash" class="ml-2 text-xs font-normal text-black/40 underline">
            回收站
          </RouterLink>
        </h2>
        <div class="flex flex-wrap gap-2">
          <input
            v-model="search"
            class="input w-44 text-xs"
            placeholder="搜索商户 / 商品 / 备注"
          />
          <select v-model="filterAccount" class="input w-32 text-xs">
            <option value="">全部账户</option>
            <option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.name }}</option>
          </select>
          <select v-model="filterCategory" class="input w-32 text-xs">
            <option value="">全部分类</option>
            <option value="uncategorized">未分类</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ catalogLabel(c) }}</option>
          </select>
          <select v-model="filterTag" class="input w-28 text-xs">
            <option value="">全部标签</option>
            <option v-for="tg in tags" :key="tg.id" :value="tg.id">{{ tg.name }}</option>
          </select>
        </div>
      </div>

      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <p v-else-if="filtered.length === 0" class="py-6 text-center text-sm text-black/40">
        没有流水
      </p>
      <div v-else class="space-y-4">
        <!-- 批量操作条 -->
        <div v-if="selected.length" class="flex flex-wrap items-center gap-2 rounded-xl bg-ink/[0.04] p-2 text-xs">
          <span class="text-black/60">已选 {{ selected.length }} 笔</span>
          <select v-model="batchCategory" class="input w-32 !py-1 text-xs">
            <option value="">批量改分类…</option>
            <option value="__clear__">清空分类</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ catalogLabel(c) }}</option>
          </select>
          <button v-if="batchCategory" class="text-black/60 underline" @click="batchApplyCategory">应用</button>
          <select v-model="batchTag" class="input w-28 !py-1 text-xs">
            <option value="">批量标签…</option>
            <option v-for="tg in tags" :key="tg.id" :value="tg.id">{{ tg.name }}</option>
          </select>
          <button v-if="batchTag" class="text-black/60 underline" @click="batchApplyTag('add')">加上</button>
          <button v-if="batchTag" class="text-black/60 underline" @click="batchApplyTag('remove')">去掉</button>
          <button class="ml-auto text-rose-600" @click="batchDelete">移入回收站</button>
          <button class="text-black/40" @click="selected = []">取消选择</button>
        </div>
        <div class="flex items-center gap-2 text-xs text-black/40">
          <input type="checkbox" :checked="allSelected" @change="toggleSelectAll" />
          <span>全选</span>
        </div>

        <div v-for="g in groups" :key="g.date">
          <div class="flex items-baseline justify-between border-b border-black/5 pb-1">
            <span class="text-xs font-medium text-black/50">{{ g.date }}</span>
            <span class="num text-xs text-black/40">
              支出 {{ yuan(g.expense) }}<span v-if="g.income"> · 收入 {{ yuan(g.income) }}</span>
            </span>
          </div>
          <ul class="divide-y divide-black/5">
        <li v-for="t in g.items" :key="t.id" class="group py-3">
          <div class="flex items-start justify-between gap-3">
            <div class="flex min-w-0 items-start gap-2">
              <input
                type="checkbox"
                class="mt-1"
                :checked="selected.includes(t.id)"
                @change="toggleSelect(t.id)"
              />
              <div class="min-w-0">
              <!-- 主行：描述性信息 -->
              <p class="truncate text-sm">
                {{ headline(t) }}
                <span
                  v-if="t.raw_category"
                  class="ml-1 rounded bg-black/[0.06] px-1.5 py-0.5 text-[10px] text-black/50"
                  >{{ t.raw_category }}</span
                >
                <span
                  v-if="t.is_transfer"
                  class="ml-1 rounded bg-black/5 px-1.5 py-0.5 text-[10px] text-black/50"
                  >转账</span
                >
                <span
                  v-if="t.refund_of"
                  class="ml-1 rounded bg-blue-50 px-1.5 py-0.5 text-[10px] text-blue-600"
                  >退款 · 冲减原支出 #{{ t.refund_of }}</span
                >
                <span
                  v-for="tg in t.tags || []"
                  :key="tg.id"
                  class="ml-1 rounded bg-violet-50 px-1.5 py-0.5 text-[10px] text-violet-600"
                  >#{{ tg.name }}</span
                >
              </p>
              <!-- 副行：元信息 -->
              <p class="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-xs text-black/40">
                <span>{{ fmtDate(t.occur_date) }}</span>
                <span>·</span>
                <span>{{ accountName(t.account_id) }}</span>
                <span>·</span>
                <span>{{ directionLabel[t.direction] }}</span>
                <span>·</span>
                <span :class="t.category_id ? 'text-black/60' : 'text-amber-600'">
                  {{ t.category_id ? categoryName(t.category_id) : '未分类' }}
                </span>
                <span>·</span>
                <span>{{ t.source === 'import' ? '导入' : '手记' }}</span>
              </p>
              <p v-if="t.memo && t.memo !== headline(t)" class="mt-0.5 truncate text-xs text-black/30">
                备注：{{ t.memo }}
              </p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <span class="num text-sm font-medium" :class="directionClass[t.direction]">
                {{ t.direction === 'expense' ? '−' : t.direction === 'income' ? '+' : '' }}{{ yuan(t.amount_cents) }}
              </span>
            </div>
          </div>

          <!-- 行内编辑：自定义名称 / 改分类 / 备注 -->
          <div v-if="editingId === t.id" class="mt-2 space-y-2 rounded-xl bg-black/[0.03] p-3">
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div class="sm:col-span-2">
                <label class="label">名称（留空则用平台原始描述）</label>
                <input v-model="editForm.display_name" class="input" placeholder="给这笔起个名字" />
              </div>
              <div>
                <label class="label">分类</label>
                <select v-model="editForm.category_id" class="input">
                  <option value="">未分类</option>
                  <option v-for="c in categories" :key="c.id" :value="c.id">{{ catalogLabel(c) }}</option>
                </select>
              </div>
              <div class="sm:col-span-3">
                <label class="label">备注</label>
                <input v-model="editForm.memo" class="input" placeholder="可选" />
              </div>
              <div class="sm:col-span-3">
                <label class="label">标签（可多个，仅用于筛选，不影响统计）</label>
                <div class="flex flex-wrap items-center gap-1.5">
                  <button
                    v-for="tg in tags"
                    :key="tg.id"
                    type="button"
                    class="rounded-lg px-2 py-1 text-xs ring-1 transition"
                    :class="
                      editForm.tag_ids.includes(tg.id)
                        ? 'bg-violet-100 text-violet-700 ring-violet-300'
                        : 'bg-white text-black/50 ring-black/10'
                    "
                    @click="toggleTagInEdit(tg.id)"
                  >
                    #{{ tg.name }}
                  </button>
                  <input
                    v-model="editForm.new_tag"
                    class="input w-28 !py-1 text-xs"
                    placeholder="新建标签"
                    @keyup.enter="addTagInEdit"
                  />
                  <button
                    v-if="editForm.new_tag.trim()"
                    type="button"
                    class="text-xs text-black/50 underline"
                    @click="addTagInEdit"
                  >
                    添加
                  </button>
                </div>
              </div>
            </div>
            <div class="flex justify-end gap-2">
              <button class="btn-ghost !px-3 !py-1" @click="editingId = null">取消</button>
              <button class="btn-primary !px-3 !py-1" @click="saveEdit(t)">保存</button>
            </div>
          </div>

          <!-- 悬停操作 -->
          <div
            v-else
            class="mt-1 flex items-center gap-3 opacity-0 transition group-hover:opacity-100"
          >
            <button class="text-xs text-black/30 hover:text-ink" @click="startEdit(t)">编辑</button>
            <button
              v-if="t.direction === 'expense' && !t.is_transfer"
              class="text-xs text-black/30 hover:text-ink"
              @click="refund(t)"
            >
              退款
            </button>
            <button class="text-xs text-black/30 hover:text-rose-600" @click="remove(t)">删除</button>
          </div>
        </li>
      </ul>
        </div>
      </div>
    </section>
  </div>
</template>
