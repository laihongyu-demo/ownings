<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../api.js'

const categories = ref([])
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const message = ref('')

const formOpen = ref(false)
const editingId = ref(null)
const form = reactive({
  name: '',
  parent_id: '',
  default_item_type: 'asset',
  default_period_days: '',
  default_expire_warn_days: '',
  residual_percent: '',
  default_expiry_tracking: false,
  suggest_create_item: false,
})

const TYPE_LABEL = { asset: '资产', consumable: '消耗品' }

// 后端返回扁平列表，界面按 parent_id 组装成树（沿用交易分类页的做法）。
const byParent = computed(() => {
  const map = new Map()
  for (const c of categories.value) {
    const key = c.parent_id ?? 0
    if (!map.has(key)) map.set(key, [])
    map.get(key).push(c)
  }
  return map
})

const tree = computed(() => {
  const out = []
  const seen = new Set()
  const walk = (parentKey, depth) => {
    for (const c of byParent.value.get(parentKey) || []) {
      if (seen.has(c.id)) continue
      seen.add(c.id)
      out.push({ ...c, depth })
      walk(c.id, depth + 1)
    }
  }
  walk(0, 0)
  // 防御异常数据：万一有父级断开/成环的节点，也展示出来而不是让它隐形。
  for (const c of categories.value) {
    if (!seen.has(c.id)) {
      seen.add(c.id)
      out.push({ ...c, depth: 0 })
      walk(c.id, 1)
    }
  }
  return out
})

// 编辑时不能把自己或自己的后代选为上级，浏览器端先过滤掉，后端仍会校验。
const excludedParentIds = computed(() => {
  const excluded = new Set()
  if (editingId.value === null) return excluded
  excluded.add(editingId.value)
  const stack = [editingId.value]
  while (stack.length) {
    const id = stack.pop()
    for (const child of byParent.value.get(id) || []) {
      if (!excluded.has(child.id)) {
        excluded.add(child.id)
        stack.push(child.id)
      }
    }
  }
  return excluded
})

const parentOptions = computed(() =>
  tree.value.filter((c) => !excludedParentIds.value.has(c.id)),
)

function formatPercent(ratio) {
  return String(Number((ratio * 100).toFixed(6)))
}

function ratioLabel(c) {
  if (c.residual_ratio === null || c.residual_ratio === undefined) {
    return c.default_item_type === 'asset' ? '未设置（回落通用 10%）' : '未设置'
  }
  return `${formatPercent(c.residual_ratio)}%`
}

async function load() {
  loading.value = true
  try {
    const res = await api.listItemCategories()
    categories.value = res.categories || []
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function openCreate(parentId = '') {
  error.value = ''
  message.value = ''
  editingId.value = null
  Object.assign(form, {
    name: '',
    parent_id: parentId || '',
    default_item_type: 'asset',
    default_period_days: '',
    default_expire_warn_days: '',
    residual_percent: '',
    default_expiry_tracking: false,
    suggest_create_item: false,
  })
  formOpen.value = true
}

function openEdit(c) {
  error.value = ''
  message.value = ''
  editingId.value = c.id
  Object.assign(form, {
    name: c.name,
    parent_id: c.parent_id ?? '',
    default_item_type: c.default_item_type,
    default_period_days: c.default_period_days ?? '',
    default_expire_warn_days: c.default_expire_warn_days ?? '',
    // ρ=0 是合法已设置值，必须显示为 0；只有 null/undefined 才留空。
    residual_percent:
      c.residual_ratio === null || c.residual_ratio === undefined
        ? ''
        : formatPercent(c.residual_ratio),
    default_expiry_tracking: !!c.default_expiry_tracking,
    suggest_create_item: !!c.suggest_create_item,
  })
  formOpen.value = true
}

function closeForm() {
  formOpen.value = false
  editingId.value = null
}

function parseOptionalPositiveInt(raw, label) {
  const s = String(raw ?? '').trim()
  if (s === '') return null
  const n = Number(s)
  if (!Number.isSafeInteger(n) || n <= 0) {
    throw new Error(`${label}必须是正整数，或留空`)
  }
  return n
}

function parseRatioPercent(raw) {
  const s = String(raw ?? '').trim()
  if (s === '') return null
  const n = Number(s)
  if (!Number.isFinite(n) || n < 0 || n > 100) {
    throw new Error('残值比例 ρ 必须在 0 到 100 之间（0 合法），或留空')
  }
  return n / 100
}

function buildPayload() {
  const name = form.name.trim()
  if (!name) throw new Error('类目名称不能为空')
  let parentId = null
  if (form.parent_id !== '' && form.parent_id !== null) {
    parentId = Number(form.parent_id)
    if (!Number.isSafeInteger(parentId) || parentId <= 0) {
      throw new Error('上级类目选择无效')
    }
  }
  return {
    name,
    parent_id: parentId,
    default_item_type: form.default_item_type,
    default_period_days: parseOptionalPositiveInt(form.default_period_days, '预期周期'),
    default_expire_warn_days: parseOptionalPositiveInt(form.default_expire_warn_days, '临期提醒天数'),
    residual_ratio: parseRatioPercent(form.residual_percent),
    default_expiry_tracking: !!form.default_expiry_tracking,
    suggest_create_item: !!form.suggest_create_item,
  }
}

async function save() {
  busy.value = true
  error.value = ''
  message.value = ''
  const wasEditing = editingId.value !== null
  try {
    const payload = buildPayload()
    if (wasEditing) {
      await api.updateItemCategory(editingId.value, payload)
    } else {
      await api.createItemCategory(payload)
    }
    message.value = wasEditing ? `已保存类目「${payload.name}」` : `已创建类目「${payload.name}」`
    closeForm()
    await load()
  } catch (e) {
    // 保留表单内容，让用户修正后可以重试；错误原因如实展示。
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(c) {
  if (!window.confirm(`删除类目「${c.name}」？`)) return
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    await api.deleteItemCategory(c.id)
    if (editingId.value === c.id) closeForm()
    message.value = `已删除类目「${c.name}」`
    await load()
  } catch (e) {
    // 有子类目时后端会拒绝，把原因显示给用户，不静默失败。
    error.value = e.message
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">
      {{ error }}
    </p>
    <p v-if="message" role="status" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <section class="card">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 class="text-sm font-medium">物品类目模板</h2>
          <p class="mt-1 text-xs leading-relaxed text-black/50">
            类目决定物品建档时带出的默认值：物品类型、预期周期、临期提醒、残值比例 ρ、效期跟踪开关、是否建议建物品；建档时可逐项覆盖。
          </p>
          <p class="mt-1 text-xs text-black/40">
            这里管的是物品类目，与流水里的「分类」是两棵独立的树，互不影响。
          </p>
        </div>
        <button class="btn-primary shrink-0" :disabled="busy" @click="openCreate('')">
          新增顶级类目
        </button>
      </div>

      <div
        v-if="formOpen"
        class="mt-4 rounded-xl bg-black/[0.03] p-4 ring-1 ring-black/5"
      >
        <h3 class="text-sm font-medium">{{ editingId !== null ? '编辑类目' : '新增类目' }}</h3>
        <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="ic-name">名称</label>
            <input id="ic-name" v-model="form.name" class="input" placeholder="例如：电子/数码" />
          </div>
          <div>
            <label class="label" for="ic-parent">上级类目</label>
            <select id="ic-parent" v-model="form.parent_id" class="input">
              <option value="">（顶级类目）</option>
              <option v-for="c in parentOptions" :key="c.id" :value="c.id">
                {{ '　'.repeat(c.depth) }}{{ c.name }}
              </option>
            </select>
          </div>
          <div>
            <label class="label" for="ic-type">物品类型</label>
            <select id="ic-type" v-model="form.default_item_type" class="input">
              <option value="asset">资产（长期使用、按时间折旧）</option>
              <option value="consumable">消耗品（按件消耗、计数管理）</option>
            </select>
          </div>
          <div>
            <label class="label" for="ic-period">预期周期（天）</label>
            <input
              id="ic-period"
              v-model="form.default_period_days"
              type="number"
              min="1"
              step="1"
              class="input"
              placeholder="留空 = 未设置"
            />
          </div>
          <div>
            <label class="label" for="ic-warn">临期提醒天数（天）</label>
            <input
              id="ic-warn"
              v-model="form.default_expire_warn_days"
              type="number"
              min="1"
              step="1"
              class="input"
              placeholder="留空 = 未设置"
            />
          </div>
          <div>
            <label class="label" for="ic-ratio">残值比例 ρ（%）</label>
            <input
              id="ic-ratio"
              v-model="form.residual_percent"
              type="number"
              min="0"
              max="100"
              step="any"
              class="input"
              placeholder="留空 = 未设置"
            />
            <p class="mt-1 text-[11px] text-black/40">
              资产类留空时回落通用 10%；填 0 表示归零折旧，留空与 0 不同。
            </p>
          </div>
          <label class="flex items-start gap-2 text-sm sm:col-span-1">
            <input v-model="form.default_expiry_tracking" type="checkbox" class="mt-1" />
            <span>
              <span class="font-medium">效期跟踪默认开启</span>
              <span class="block text-xs text-black/45">按批次管理效期，主要用于消耗品</span>
            </span>
          </label>
          <label class="flex items-start gap-2 text-sm sm:col-span-1">
            <input v-model="form.suggest_create_item" type="checkbox" class="mt-1" />
            <span>
              <span class="font-medium">建议建物品</span>
              <span class="block text-xs text-black/45">该类目在收件箱/交易匹配中可提示建档</span>
            </span>
          </label>
        </div>
        <div class="mt-4 flex justify-end gap-2">
          <button class="btn-ghost" :disabled="busy" @click="closeForm">取消</button>
          <button class="btn-primary" :disabled="busy || !form.name.trim()" @click="save">
            {{ busy ? '保存中…' : editingId !== null ? '保存修改' : '创建类目' }}
          </button>
        </div>
      </div>

      <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
      <div
        v-else-if="tree.length === 0"
        class="mt-5 rounded-xl border border-dashed border-black/10 px-4 py-8 text-center"
      >
        <p class="text-sm text-black/50">还没有物品类目。先建一个顶级类目，再往下细分。</p>
        <button class="btn-primary mt-3" :disabled="busy" @click="openCreate('')">
          新增第一个类目
        </button>
      </div>
      <ul v-else class="mt-4 divide-y divide-black/5">
        <li
          v-for="c in tree"
          :key="c.id"
          class="py-3"
          :style="{ paddingLeft: c.depth * 22 + 'px' }"
        >
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span v-if="c.depth > 0" class="text-xs text-black/25">└</span>
                <span class="break-all text-sm font-medium">{{ c.name }}</span>
                <span
                  class="rounded-md px-1.5 py-0.5 text-[11px]"
                  :class="
                    c.default_item_type === 'asset'
                      ? 'bg-indigo-50 text-indigo-700'
                      : 'bg-emerald-50 text-emerald-700'
                  "
                >
                  {{ TYPE_LABEL[c.default_item_type] || c.default_item_type }}
                </span>
              </div>
              <div class="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-xs text-black/45">
                <span>
                  预期周期：{{
                    c.default_period_days ? `${c.default_period_days} 天` : '未设置'
                  }}
                </span>
                <span>ρ：{{ ratioLabel(c) }}</span>
                <span>
                  临期提醒：{{
                    c.default_expire_warn_days ? `提前 ${c.default_expire_warn_days} 天` : '未设置'
                  }}
                </span>
                <span :class="c.default_expiry_tracking ? 'text-amber-700' : ''">
                  效期跟踪：{{ c.default_expiry_tracking ? '默认开' : '默认关' }}
                </span>
                <span v-if="c.suggest_create_item" class="text-sky-700">建议建物品</span>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1 text-xs">
              <button
                class="rounded-lg px-2 py-1 text-black/50 transition hover:bg-black/5 hover:text-ink"
                :disabled="busy"
                @click="openCreate(c.id)"
              >
                添加子类目
              </button>
              <button
                class="rounded-lg px-2 py-1 text-black/50 transition hover:bg-black/5 hover:text-ink"
                :disabled="busy"
                @click="openEdit(c)"
              >
                编辑
              </button>
              <button
                class="rounded-lg px-2 py-1 text-rose-500 transition hover:bg-rose-50"
                :disabled="busy"
                @click="remove(c)"
              >
                删除
              </button>
            </div>
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>
