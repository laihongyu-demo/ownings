<script setup>
import { onMounted, ref, computed } from 'vue'
import { api } from '../api.js'

const categories = ref([])
const rules = ref([])
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const message = ref('')

const newCat = ref({ name: '', kind: 'expense', parent_id: '' })
const newRule = ref({ match_type: 'merchant_contains', match_value: '', category_id: '', priority: 10 })

// 按层级展开成带 depth 的扁平列表，便于用缩进渲染树
function treeOf(kind) {
  const list = categories.value.filter((c) => c.kind === kind)
  const byParent = new Map()
  for (const c of list) {
    const key = c.parent_id ?? 0
    if (!byParent.has(key)) byParent.set(key, [])
    byParent.get(key).push(c)
  }
  const out = []
  const walk = (parentKey, depth) => {
    for (const c of byParent.get(parentKey) || []) {
      out.push({ ...c, depth })
      walk(c.id, depth + 1)
    }
  }
  walk(0, 0)
  return out
}

const expenseCats = computed(() => treeOf('expense'))
const incomeCats = computed(() => treeOf('income'))

// 可作为父级的分类：当前方向下的所有分类
const parentCandidates = computed(() =>
  categories.value.filter((c) => c.kind === newCat.value.kind),
)

const MATCH_LABEL = {
  merchant_contains: '商家名包含',
  amount_range: '金额区间',
  account: '指定账户',
}

function categoryName(id) {
  return categories.value.find((c) => c.id === id)?.name ?? `#${id}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [c, r] = await Promise.all([api.listCategories(), api.listRules()])
    categories.value = c.categories || []
    rules.value = r.rules || []
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function addCategory() {
  if (!newCat.value.name.trim()) return
  busy.value = true
  error.value = ''
  try {
    const parent = newCat.value.parent_id
      ? categories.value.find((c) => String(c.id) === String(newCat.value.parent_id))
      : null
    await api.createCategory({
      name: newCat.value.name.trim(),
      // 子分类继承父分类的收支类型，避免出现「支出下挂着收入子类」
      kind: parent ? parent.kind : newCat.value.kind,
      parent_id: parent ? parent.id : null,
    })
    newCat.value.name = ''
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function removeCategory(c) {
  if (!confirm(`删除分类「${c.name}」？`)) return
  try {
    await api.deleteCategory(c.id)
    await load()
  } catch (e) {
    // 有交易或规则引用时后端会拒绝，把原因如实展示
    error.value = e.message
  }
}

async function addRule() {
  const r = newRule.value
  if (!r.match_value.trim() || !r.category_id) return
  busy.value = true
  error.value = ''
  try {
    await api.createRule({
      match_type: r.match_type,
      match_value: r.match_value.trim(),
      category_id: Number(r.category_id),
      priority: Number(r.priority) || 0,
    })
    newRule.value.match_value = ''
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function removeRule(rule) {
  if (!confirm('删除这条规则？')) return
  try {
    await api.deleteRule(rule.id)
    await load()
  } catch (e) {
    error.value = e.message
  }
}

async function applyNow() {
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    const res = await api.applyRules()
    message.value = `已给 ${res.classified} 笔未分类交易套用规则`
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>
    <p v-if="message" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <!-- 分类 -->
    <section class="card">
      <h2 class="text-sm font-medium">分类</h2>
      <p class="mt-1 text-xs text-black/50">
        已预置一套通用类目，可自行增删。分类决定统计页的「收支分布」怎么分组。
      </p>

      <p v-if="loading" class="py-4 text-center text-sm text-black/40">加载中…</p>
      <template v-else>
        <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <p class="mb-2 text-xs font-medium text-black/40">支出类（{{ expenseCats.length }}）</p>
            <ul class="flex flex-wrap gap-2">
              <li
                v-for="c in expenseCats"
                :key="c.id"
                class="group flex items-center gap-1 rounded-lg bg-black/[0.04] px-2.5 py-1 text-sm"
                :style="{ marginLeft: c.depth * 18 + 'px' }"
              >
                <span v-if="c.depth > 0" class="text-[10px] text-black/25">└</span>
                {{ c.name }}
                <button
                  class="text-xs text-black/20 opacity-0 transition group-hover:opacity-100 hover:text-rose-600"
                  @click="removeCategory(c)"
                >
                  ×
                </button>
              </li>
            </ul>
          </div>
          <div>
            <p class="mb-2 text-xs font-medium text-black/40">收入类（{{ incomeCats.length }}）</p>
            <ul class="flex flex-wrap gap-2">
              <li
                v-for="c in incomeCats"
                :key="c.id"
                class="group flex items-center gap-1 rounded-lg bg-emerald-50 px-2.5 py-1 text-sm text-emerald-800"
                :style="{ marginLeft: c.depth * 18 + 'px' }"
              >
                <span v-if="c.depth > 0" class="text-[10px] text-black/25">└</span>
                {{ c.name }}
                <button
                  class="text-xs text-black/20 opacity-0 transition group-hover:opacity-100 hover:text-rose-600"
                  @click="removeCategory(c)"
                >
                  ×
                </button>
              </li>
            </ul>
          </div>
        </div>

        <div class="mt-4 flex flex-wrap items-end gap-2 border-t border-black/5 pt-4">
          <div class="flex-1">
            <label class="label">新增分类</label>
            <input v-model="newCat.name" class="input" placeholder="例如：宠物" @keyup.enter="addCategory" />
          </div>
          <div>
            <label class="label">父级分类（可选，建二级分类时选）</label>
            <select v-model="newCat.parent_id" class="input w-40">
              <option value="">（作为一级分类）</option>
              <option v-for="c in parentCandidates" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </div>
          <div>
            <label class="label">类型</label>
            <select v-model="newCat.kind" class="input w-28">
              <option value="expense">支出</option>
              <option value="income">收入</option>
            </select>
          </div>
          <button class="btn-primary" :disabled="busy || !newCat.name.trim()" @click="addCategory">
            添加
          </button>
        </div>
      </template>
    </section>

    <!-- 规则 -->
    <section class="card">
      <div class="flex items-start justify-between">
        <div>
          <h2 class="text-sm font-medium">自动分类规则</h2>
          <p class="mt-1 text-xs text-black/50">
            命中规则的未分类交易会被自动归类。规则只在「套用」时对未分类交易生效，
            不会改动你手工归过类的交易。
          </p>
        </div>
        <button class="btn-ghost shrink-0" :disabled="busy" @click="applyNow">套用规则</button>
      </div>

      <p v-if="rules.length === 0" class="py-4 text-center text-sm text-black/40">
        还没有规则。建议先在流水里给几笔交易手工归类并勾选「记住」，或在此直接添加。
      </p>
      <ul v-else class="mt-3 divide-y divide-black/5">
        <li v-for="r in rules" :key="r.id" class="flex items-center justify-between py-2 text-sm">
          <span>
            <span class="text-black/40">{{ MATCH_LABEL[r.match_type] || r.match_type }}</span>
            <span class="mx-1 font-medium">{{ r.match_value }}</span>
            <span class="text-black/40">→</span>
            <span class="ml-1">{{ categoryName(r.category_id) }}</span>
            <span class="ml-2 text-xs text-black/30">优先级 {{ r.priority }}</span>
          </span>
          <button class="text-xs text-black/30 hover:text-rose-600" @click="removeRule(r)">删除</button>
        </li>
      </ul>

      <div class="mt-4 flex flex-wrap items-end gap-2 border-t border-black/5 pt-4">
        <div>
          <label class="label">匹配方式</label>
          <select v-model="newRule.match_type" class="input w-32">
            <option value="merchant_contains">商家名包含</option>
            <option value="amount_range">金额区间</option>
            <option value="account">指定账户 ID</option>
          </select>
        </div>
        <div class="flex-1">
          <label class="label">
            {{ newRule.match_type === 'amount_range' ? '区间（分，如 1000-5000）' : '关键词或值' }}
          </label>
          <input v-model="newRule.match_value" class="input" placeholder="例如：肯德基" />
        </div>
        <div>
          <label class="label">归到分类</label>
          <select v-model="newRule.category_id" class="input w-32">
            <option value="">选择…</option>
            <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.name }}</option>
          </select>
        </div>
        <button
          class="btn-primary"
          :disabled="busy || !newRule.match_value.trim() || !newRule.category_id"
          @click="addRule"
        >
          添加规则
        </button>
      </div>
    </section>
  </div>
</template>
