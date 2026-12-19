<script setup>
import { onMounted, ref, computed, reactive } from 'vue'
import { api, yuan, toLocalDate } from '../api.js'

const from = ref(monthStart(0))
const to = ref(monthEnd(0))
const data = ref(null)
const categories = ref([])
const loading = ref(false)
const error = ref('')
// 展开的顶层分类 id 集合
const expanded = reactive(new Set())

function monthStart(offset) {
  const d = new Date()
  return toLocalDate(new Date(d.getFullYear(), d.getMonth() + offset, 1))
}
function monthEnd(offset) {
  const d = new Date()
  return toLocalDate(new Date(d.getFullYear(), d.getMonth() + offset + 1, 0))
}

const catName = (id) => categories.value.find((c) => c.id === id)?.name ?? ''

// 按顶层分类汇总：默认视图就是「父级汇总」，点开才下钻到子级。
const roots = computed(() => {
  const rows = data.value?.by_category || []
  const map = new Map()

  for (const c of rows) {
    const rootKey = c.root_id ?? 0
    let group = map.get(rootKey)
    if (!group) {
      group = {
        key: rootKey,
        name: rootKey === 0 ? '未分类' : catName(rootKey) || `#${rootKey}`,
        expense: 0,
        income: 0,
        children: [],
      }
      map.set(rootKey, group)
    }
    group.expense += c.expense_cents
    group.income += c.income_cents
    // 子级明细：不是根自身的那些行
    if (c.category_id && c.category_id !== rootKey) group.children.push(c)
  }

  return [...map.values()].sort((a, b) => b.expense - a.expense)
})

const maxExpense = computed(() => Math.max(1, ...roots.value.map((r) => r.expense)))

function toggle(key) {
  if (expanded.has(key)) expanded.delete(key)
  else expanded.add(key)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [s, cats] = await Promise.all([
      api.stats({ from: from.value, to: to.value }),
      api.listCategories(),
    ])
    data.value = s
    categories.value = cats.categories || []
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
          <p v-if="data.gross_expense_cents > data.expense_cents" class="num text-[11px] text-black/40">
            毛额 {{ yuan(data.gross_expense_cents) }}
          </p>
        </div>
        <div>
          <p class="text-xs text-black/40">净额</p>
          <p class="num mt-1 text-xl font-semibold">{{ yuan(data.net_cents) }}</p>
        </div>
      </section>

      <section class="card">
        <h2 class="mb-3 text-sm font-medium">分类占比</h2>
        <p v-if="roots.length === 0" class="py-4 text-center text-sm text-black/40">
          该区间没有收支
        </p>
        <ul v-else class="space-y-2">
          <li v-for="r in roots" :key="r.key">
            <button class="block w-full text-left" @click="toggle(r.key)">
              <div class="flex items-baseline justify-between text-xs">
                <span>
                  <span v-if="r.children.length" class="mr-1 text-black/30">
                    {{ expanded.has(r.key) ? '▾' : '▸' }}
                  </span>
                  {{ r.name }}
                </span>
                <span class="num text-black/50">{{ yuan(r.expense) }}</span>
              </div>
              <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-black/5">
                <div
                  class="h-full rounded-full bg-ink/70"
                  :style="{ width: Math.max(2, (r.expense / maxExpense) * 100) + '%' }"
                />
              </div>
            </button>

            <!-- 下钻：子分类明细 -->
            <ul v-if="expanded.has(r.key) && r.children.length" class="mt-1.5 space-y-1 pl-4">
              <li v-for="c in r.children" :key="c.name" class="flex items-baseline justify-between text-xs text-black/50">
                <span>└ {{ c.name }}</span>
                <span class="num">{{ yuan(c.expense_cents) }}</span>
              </li>
            </ul>
          </li>
        </ul>
        <p class="mt-3 text-xs text-black/40">
          提示：分类按父级汇总显示，点击可展开子级。未分类占比高时，去「流水」给商户归类并勾选记住规则。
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
