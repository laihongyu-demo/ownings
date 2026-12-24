<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../api.js'

const locations = ref([])
const loading = ref(true)
const busy = ref(false)
const error = ref('')
const message = ref('')
const selectedId = ref(null)

const formOpen = ref(false)
const editingId = ref(null)
const form = reactive({
  name: '',
  parent_id: '',
  note: '',
  location_code: '',
  stocktake_cycle_days: '',
})

const byId = computed(() => new Map(locations.value.map((l) => [l.id, l])))

// 后端返回扁平列表，前端按 parent_id 组装成树（沿用类目/交易分类页的做法）。
const byParent = computed(() => {
  const map = new Map()
  for (const l of locations.value) {
    const key = l.parent_id ?? 0
    if (!map.has(key)) map.set(key, [])
    map.get(key).push(l)
  }
  return map
})

const tree = computed(() => {
  const out = []
  const seen = new Set()
  const walk = (parentKey, depth) => {
    for (const l of byParent.value.get(parentKey) || []) {
      if (seen.has(l.id)) continue
      seen.add(l.id)
      out.push({ ...l, depth })
      walk(l.id, depth + 1)
    }
  }
  walk(0, 0)
  // 防御异常数据：若有父级断开/成环的节点，也展示出来而不是让它隐形。
  for (const l of locations.value) {
    if (!seen.has(l.id)) {
      seen.add(l.id)
      out.push({ ...l, depth: 0 })
      walk(l.id, 1)
    }
  }
  return out
})

// 编辑时不能把自己或自己的后代选为上级；后端仍会兜底校验。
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
  tree.value.filter((l) => !excludedParentIds.value.has(l.id)),
)

const selected = computed(() =>
  selectedId.value === null ? null : byId.value.get(selectedId.value) ?? null,
)

function pathOf(l) {
  const names = []
  const seen = new Set()
  let cur = l
  while (cur && !seen.has(cur.id)) {
    seen.add(cur.id)
    names.unshift(cur.name)
    cur =
      cur.parent_id === null || cur.parent_id === undefined
        ? null
        : byId.value.get(cur.parent_id)
  }
  return names.join(' / ')
}

async function load(preferredId) {
  loading.value = true
  try {
    const res = await api.listLocations()
    locations.value = res.locations || []
    if (preferredId !== undefined) selectedId.value = preferredId
    if (!locations.value.some((l) => l.id === selectedId.value)) {
      selectedId.value = locations.value.length ? locations.value[0].id : null
    }
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function selectLocation(id) {
  if (formOpen.value && id === selectedId.value) return
  selectedId.value = id
  formOpen.value = false
  editingId.value = null
  error.value = ''
  message.value = ''
}

function openCreate(parentId = '') {
  error.value = ''
  message.value = ''
  editingId.value = null
  Object.assign(form, {
    name: '',
    parent_id: parentId || '',
    note: '',
    location_code: '',
    stocktake_cycle_days: '',
  })
  formOpen.value = true
}

function openEdit(l) {
  error.value = ''
  message.value = ''
  editingId.value = l.id
  selectedId.value = l.id
  Object.assign(form, {
    name: l.name,
    parent_id: l.parent_id ?? '',
    note: l.note || '',
    location_code: l.location_code || '',
    stocktake_cycle_days: l.stocktake_cycle_days ?? '',
  })
  formOpen.value = true
}

function cancelForm() {
  formOpen.value = false
  editingId.value = null
  error.value = ''
}

function buildPayload() {
  const name = form.name.trim()
  if (!name) throw new Error('位置名称不能为空')
  let parentId = null
  if (form.parent_id !== '' && form.parent_id !== null) {
    parentId = Number(form.parent_id)
    if (!Number.isSafeInteger(parentId) || parentId <= 0) {
      throw new Error('上级位置选择无效')
    }
  }
  const rawCycle = String(form.stocktake_cycle_days ?? '').trim()
  let cycleDays = null
  if (rawCycle !== '') {
    const n = Number(rawCycle)
    if (!Number.isInteger(n) || n < 1 || n > 3650) {
      throw new Error('盘点周期必须是 1～3650 天的整数，或留空跟随全局')
    }
    cycleDays = n
  }
  return {
    name,
    parent_id: parentId,
    note: form.note.trim(),
    location_code: form.location_code.trim(),
    stocktake_cycle_days: cycleDays,
  }
}

async function save() {
  busy.value = true
  error.value = ''
  message.value = ''
  const wasEditing = editingId.value !== null
  try {
    const payload = buildPayload()
    let saved
    if (wasEditing) {
      saved = await api.updateLocation(editingId.value, payload)
    } else {
      saved = await api.createLocation(payload)
    }
    message.value = wasEditing ? `已保存位置「${payload.name}」` : `已创建位置「${payload.name}」`
    formOpen.value = false
    editingId.value = null
    await load(saved?.id)
  } catch (e) {
    // 保留表单内容，让用户修正后可以重试；后端返回的原因如实展示。
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(l) {
  if (!window.confirm(`删除位置「${l.name}」？`)) return
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    await api.deleteLocation(l.id)
    message.value = `已删除位置「${l.name}」`
    await load(l.parent_id ?? null)
  } catch (e) {
    // 有子位置时后端会拒绝，把原因显示给用户，不静默失败。
    error.value = e.message
  } finally {
    busy.value = false
  }
}

onMounted(() => load())
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">
      {{ error }}
    </p>
    <p v-if="message" role="status" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
      <!-- 左侧：位置树 -->
      <section class="card">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="text-sm font-medium">位置树</h2>
            <p class="mt-1 text-xs text-black/45">
              {{ locations.length ? `共 ${locations.length} 个位置` : '按空间层级组织物品存放处' }}
            </p>
          </div>
          <button class="btn-primary shrink-0 !px-3 !py-1.5" :disabled="busy" @click="openCreate('')">
            新增顶级位置
          </button>
        </div>

        <p v-if="loading" class="py-6 text-center text-sm text-black/40">加载中…</p>
        <div
          v-else-if="tree.length === 0"
          class="mt-4 rounded-xl border border-dashed border-black/10 px-4 py-6 text-center"
        >
          <p class="text-sm text-black/55">还没有位置</p>
          <p class="mt-1 text-xs leading-relaxed text-black/40">
            先建一个顶级位置，例如「家」，再往下添加房间、柜子、层。
          </p>
          <button class="btn-primary mt-3" :disabled="busy" @click="openCreate('')">
            新增第一个位置
          </button>
        </div>
        <ul v-else class="mt-4 space-y-1">
          <li v-for="l in tree" :key="l.id">
            <button
              type="button"
              class="flex w-full items-center justify-between gap-2 rounded-lg py-2 pr-2 text-left text-sm transition"
              :class="
                selectedId === l.id ? 'bg-black/[0.06] font-medium' : 'hover:bg-black/[0.03]'
              "
              :style="{ paddingLeft: 8 + l.depth * 18 + 'px' }"
              @click="selectLocation(l.id)"
            >
              <span class="flex min-w-0 items-center gap-1.5">
                <span v-if="l.depth > 0" class="text-xs text-black/25">└</span>
                <span class="truncate">{{ l.name }}</span>
              </span>
              <span class="flex shrink-0 items-center gap-1.5 text-[11px] font-normal text-black/35">
                <span
                  v-if="l.location_code"
                  class="max-w-[7rem] truncate rounded bg-black/[0.04] px-1.5 py-0.5 font-mono"
                >
                  {{ l.location_code }}
                </span>
                <span v-if="l.stocktake_cycle_days" class="num">
                  盘点 {{ l.stocktake_cycle_days }} 天
                </span>
              </span>
            </button>
          </li>
        </ul>
      </section>

      <!-- 右侧：选中详情 / 新增编辑表单 -->
      <section class="card">
        <template v-if="formOpen">
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium">
              {{
                editingId !== null
                  ? '编辑位置'
                  : form.parent_id !== ''
                    ? '新增子位置'
                    : '新增位置'
              }}
            </h2>
            <button class="text-xs text-black/45 underline" :disabled="busy" @click="cancelForm">
              取消
            </button>
          </div>
          <div class="mt-4 space-y-3">
            <div>
              <label class="label" for="loc-name">名称</label>
              <input id="loc-name" v-model="form.name" class="input" placeholder="例如：客厅、衣柜" />
            </div>
            <div>
              <label class="label" for="loc-parent">上级位置</label>
              <select id="loc-parent" v-model="form.parent_id" class="input">
                <option value="">（顶级位置）</option>
                <option v-for="l in parentOptions" :key="l.id" :value="l.id">
                  {{ '　'.repeat(l.depth) }}{{ l.name }}
                </option>
              </select>
            </div>
            <div>
              <label class="label" for="loc-code">位置码（可选）</label>
              <input
                id="loc-code"
                v-model="form.location_code"
                class="input font-mono"
                placeholder="如 HOME-LIVING-01；留空表示未设置"
              />
              <p class="mt-1 text-[11px] text-black/40">
                非空时全局唯一，用于后续位置标签打印。
              </p>
            </div>
            <div>
              <label class="label" for="loc-cycle">独立盘点周期（天）</label>
              <input
                id="loc-cycle"
                v-model="form.stocktake_cycle_days"
                type="number"
                min="1"
                max="3650"
                step="1"
                class="input"
                placeholder="留空 = 跟随全局"
              />
              <p class="mt-1 text-[11px] text-black/40">
                填 1～3650 的整数；留空表示跟随全局，盘点功能启用后生效。
              </p>
            </div>
            <div>
              <label class="label" for="loc-note">备注（可选）</label>
              <textarea
                id="loc-note"
                v-model="form.note"
                rows="4"
                class="input resize-y"
                placeholder="例如：柜子在哪、里面主要放什么"
              ></textarea>
            </div>
          </div>
          <div class="mt-4 flex justify-end gap-2">
            <button class="btn-ghost" :disabled="busy" @click="cancelForm">取消</button>
            <button class="btn-primary" :disabled="busy || !form.name.trim()" @click="save">
              {{ busy ? '保存中…' : editingId !== null ? '保存修改' : '创建位置' }}
            </button>
          </div>
        </template>

        <template v-else-if="selected">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <h2 class="break-all text-base font-medium">{{ selected.name }}</h2>
              <p class="mt-1 break-all text-xs text-black/40">{{ pathOf(selected) }}</p>
            </div>
            <div class="flex shrink-0 items-center gap-1 text-xs">
              <button
                class="rounded-lg px-2 py-1 text-black/50 transition hover:bg-black/5 hover:text-ink"
                :disabled="busy"
                @click="openEdit(selected)"
              >
                编辑
              </button>
              <button
                class="rounded-lg px-2 py-1 text-rose-500 transition hover:bg-rose-50"
                :disabled="busy"
                @click="remove(selected)"
              >
                删除
              </button>
            </div>
          </div>

          <dl class="mt-5 space-y-3 text-sm">
            <div class="flex gap-3">
              <dt class="w-20 shrink-0 text-xs leading-5 text-black/45">位置码</dt>
              <dd class="min-w-0 break-all">
                <span
                  v-if="selected.location_code"
                  class="rounded bg-black/[0.04] px-1.5 py-0.5 font-mono text-xs"
                >
                  {{ selected.location_code }}
                </span>
                <span v-else class="text-black/35">未设置</span>
              </dd>
            </div>
            <div class="flex gap-3">
              <dt class="w-20 shrink-0 text-xs leading-5 text-black/45">盘点周期</dt>
              <dd>
                {{
                  selected.stocktake_cycle_days
                    ? `每 ${selected.stocktake_cycle_days} 天`
                    : '跟随全局（未单独设置）'
                }}
              </dd>
            </div>
            <div class="flex gap-3">
              <dt class="w-20 shrink-0 text-xs leading-5 text-black/45">备注</dt>
              <dd class="min-w-0 whitespace-pre-wrap break-words">
                {{ selected.note || '无备注' }}
              </dd>
            </div>
          </dl>

          <div class="mt-5 border-t border-black/5 pt-4">
            <button class="btn-ghost" :disabled="busy" @click="openCreate(selected.id)">
              添加子位置
            </button>
          </div>
        </template>

        <p v-else-if="loading" class="py-8 text-center text-sm text-black/40">加载中…</p>

        <div v-else class="py-8 text-center">
          <p class="text-sm text-black/50">从左侧选择一个位置查看详情，或新增顶级位置。</p>
        </div>
      </section>
    </div>
  </div>
</template>
