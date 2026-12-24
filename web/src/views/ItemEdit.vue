<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api } from '../api.js'

const route = useRoute()
const router = useRouter()

const rawId = computed(() => route.params.id)
const itemId = computed(() => (rawId.value === undefined ? null : Number(rawId.value)))
const isEdit = computed(() => rawId.value !== undefined)

const categories = ref([])
const locations = ref([])
const item = ref(null)
const photos = ref([])
const loading = ref(true)
const ready = ref(false)
const saving = ref(false)
const photoBusy = ref(false)
const uploadProgress = ref('')
const error = ref('')
const message = ref('')
const fileInput = ref(null)

const form = reactive({
  name: '',
  alias: '',
  name_source: 'manual',
  category_id: '',
  item_type: 'asset',
  status: 'in_use',
  brand: '',
  model: '',
  spec: '',
  barcode: '',
  barcode_type: '',
  purchase_date: '',
  purchase_price_yuan: '',
  source: 'manual',
  location_id: '',
  expected_period_days: '',
  start_use_date: '',
  expiry_tracking: false,
  expire_date: '',
  residual_ratio_percent: '',
})

const categoryById = computed(() => new Map(categories.value.map((c) => [c.id, c])))

function flattenTree(list) {
  const byParent = new Map()
  for (const c of list) {
    const key = c.parent_id ?? 0
    if (!byParent.has(key)) byParent.set(key, [])
    byParent.get(key).push(c)
  }
  const out = []
  const seen = new Set()
  const walk = (parentKey, depth) => {
    for (const c of byParent.get(parentKey) || []) {
      if (seen.has(c.id)) continue
      seen.add(c.id)
      out.push({ ...c, depth })
      walk(c.id, depth + 1)
    }
  }
  walk(0, 0)
  for (const c of list) {
    if (!seen.has(c.id)) {
      seen.add(c.id)
      out.push({ ...c, depth: 0 })
      walk(c.id, 1)
    }
  }
  return out
}

const categoryTree = computed(() => flattenTree(categories.value))
const locationTree = computed(() => flattenTree(locations.value))

const categoryResidualHint = computed(() => {
  const c = categoryById.value.get(Number(form.category_id))
  if (!c) return '留空表示不覆盖，按类目模板计算。'
  if (c.residual_ratio === null || c.residual_ratio === undefined) {
    return '留空继承：该类目未设 ρ，估值时回落通用 10%。'
  }
  return `留空继承类目 ρ=${formatPercent(c.residual_ratio)}%。`
})

const pageTitle = computed(() => (isEdit.value ? item.value?.name || '编辑物品' : '新建物品'))
const backTo = computed(() => (item.value?.is_draft ? '/items/drafts' : '/items/archive'))
const backLabel = computed(() => (item.value?.is_draft ? '← 返回草稿箱' : '← 返回物品档案'))

function formatPercent(ratio) {
  return String(Number((ratio * 100).toFixed(6)))
}

function resetForm() {
  Object.assign(form, {
    name: '',
    alias: '',
    name_source: 'manual',
    category_id: '',
    item_type: 'asset',
    status: 'in_use',
    brand: '',
    model: '',
    spec: '',
    barcode: '',
    barcode_type: '',
    purchase_date: '',
    purchase_price_yuan: '',
    source: 'manual',
    location_id: '',
    expected_period_days: '',
    start_use_date: '',
    expiry_tracking: false,
    expire_date: '',
    residual_ratio_percent: '',
  })
}

function fillForm(it) {
  Object.assign(form, {
    name: it.name || '',
    alias: it.alias || '',
    name_source: it.name_source || 'manual',
    category_id: it.category_id ?? '',
    item_type: it.item_type || 'asset',
    status: it.item_type === 'asset' ? it.status || 'in_use' : '',
    brand: it.brand || '',
    model: it.model || '',
    spec: it.spec || '',
    barcode: it.barcode || '',
    barcode_type: it.barcode_type || '',
    purchase_date: it.purchase_date || '',
    purchase_price_yuan:
      it.purchase_price_cents === null || it.purchase_price_cents === undefined
        ? ''
        : (it.purchase_price_cents / 100).toFixed(2),
    source: it.source || 'manual',
    location_id: it.location_id ?? '',
    expected_period_days: it.expected_period_days ?? '',
    start_use_date: it.start_use_date || '',
    expiry_tracking: !!it.expiry_tracking,
    expire_date: it.expire_date || '',
    residual_ratio_percent:
      it.residual_ratio_override === null || it.residual_ratio_override === undefined
        ? ''
        : formatPercent(it.residual_ratio_override),
  })
}

async function refreshItem() {
  if (!isEdit.value) return
  const detail = await api.getItem(itemId.value)
  item.value = detail
  photos.value = detail.photos || []
}

async function initialize() {
  loading.value = true
  ready.value = false
  error.value = ''
  message.value = ''
  uploadProgress.value = ''
  try {
    const [catRes, locRes] = await Promise.all([api.listItemCategories(), api.listLocations()])
    categories.value = catRes.categories || []
    locations.value = locRes.locations || []
    if (isEdit.value) {
      if (!Number.isSafeInteger(itemId.value) || itemId.value <= 0) {
        throw new Error('物品 ID 非法')
      }
      const detail = await api.getItem(itemId.value)
      item.value = detail
      photos.value = detail.photos || []
      fillForm(detail)
      if (route.query.created) {
        message.value = '已保存。上传至少一张照片后，物品会自动从草稿箱转正。'
      }
    } else {
      item.value = null
      photos.value = []
      resetForm()
    }
    ready.value = true
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

function applyCategoryDefaults() {
  const c = categoryById.value.get(Number(form.category_id))
  if (!c) return
  form.item_type = c.default_item_type === 'consumable' ? 'consumable' : 'asset'
  form.residual_ratio_percent = ''
  form.expire_date = ''
  if (form.item_type === 'asset') {
    form.status = 'in_use'
    form.expected_period_days = c.default_period_days ?? ''
    form.expiry_tracking = false
  } else {
    form.status = ''
    form.expected_period_days = ''
    form.start_use_date = ''
    form.expiry_tracking = !!c.default_expiry_tracking
  }
}

function onTypeChange() {
  if (form.item_type === 'asset') {
    form.status = form.status || 'in_use'
    form.expiry_tracking = false
    form.expire_date = ''
  } else {
    form.status = ''
    form.expected_period_days = ''
    form.start_use_date = ''
    form.residual_ratio_percent = ''
    if (form.expiry_tracking) form.expire_date = ''
  }
}

function onExpiryTrackingChange() {
  if (form.expiry_tracking) form.expire_date = ''
}

function parsePriceYuan(raw) {
  const s = String(raw ?? '').trim()
  if (s === '') return null
  if (!/^\d+(\.\d{1,2})?$/.test(s)) {
    throw new Error('购入价格应为非负金额，最多两位小数')
  }
  const [whole, frac = ''] = s.split('.')
  const cents = Number(whole) * 100 + Number((frac + '00').slice(0, 2))
  if (!Number.isSafeInteger(cents)) throw new Error('购入价格过大')
  return cents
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
  if (!name) throw new Error('物品名称不能为空')
  const categoryId = Number(form.category_id)
  if (!Number.isSafeInteger(categoryId) || categoryId <= 0) {
    throw new Error('请选择类目')
  }
  let locationId = null
  if (form.location_id !== '' && form.location_id !== null) {
    locationId = Number(form.location_id)
    if (!Number.isSafeInteger(locationId) || locationId <= 0) {
      throw new Error('位置选择无效')
    }
  }
  const itemType = form.item_type === 'consumable' ? 'consumable' : 'asset'
  const barcode = form.barcode.trim()
  return {
    name,
    alias: form.alias.trim(),
    name_source: form.name_source,
    category_id: categoryId,
    item_type: itemType,
    status: itemType === 'asset' ? form.status || 'in_use' : '',
    brand: form.brand.trim(),
    model: form.model.trim(),
    spec: form.spec.trim(),
    barcode,
    barcode_type: barcode ? form.barcode_type : '',
    purchase_date: form.purchase_date || '',
    purchase_price_cents: parsePriceYuan(form.purchase_price_yuan),
    source: form.source || 'manual',
    location_id: locationId,
    expected_period_days:
      itemType === 'asset' ? parseOptionalPositiveInt(form.expected_period_days, '预期周期') : null,
    start_use_date: itemType === 'asset' ? form.start_use_date || '' : '',
    expiry_tracking: itemType === 'consumable' ? !!form.expiry_tracking : false,
    expire_date:
      itemType === 'consumable' && !form.expiry_tracking ? form.expire_date || '' : '',
    residual_ratio_override:
      itemType === 'asset' ? parseRatioPercent(form.residual_ratio_percent) : null,
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  message.value = ''
  try {
    const payload = buildPayload()
    if (isEdit.value) {
      await api.updateItem(itemId.value, payload)
      await refreshItem()
      message.value = `已保存物品「${payload.name}」`
    } else {
      const created = await api.createItem(payload)
      await router.replace({ name: 'item-edit', params: { id: created.id }, query: { created: '1' } })
    }
  } catch (e) {
    error.value = e.message
  } finally {
    saving.value = false
  }
}

function triggerFilePicker() {
  if (photoBusy.value) return
  fileInput.value?.click()
}

async function onFilesSelected(event) {
  const files = Array.from(event.target.files || [])
  if (!files.length || !isEdit.value) return
  photoBusy.value = true
  error.value = ''
  message.value = ''
  const wasDraft = !!item.value?.is_draft
  let done = 0
  try {
    for (let i = 0; i < files.length; i++) {
      uploadProgress.value = `正在上传 ${i + 1}/${files.length}：${files[i].name}`
      await api.uploadItemPhoto(itemId.value, files[i])
      done++
    }
    message.value = wasDraft
      ? `已上传 ${done} 张照片；物品已转正并出现在物品档案中。`
      : `已上传 ${done} 张照片。`
  } catch (e) {
    error.value =
      done > 0
        ? `已成功上传 ${done} 张；下一张失败：${e.message}`
        : `上传失败：${e.message}`
  } finally {
    photoBusy.value = false
    uploadProgress.value = ''
    if (fileInput.value) fileInput.value.value = ''
  }
  if (done > 0) {
    try {
      await refreshItem()
    } catch (e) {
      error.value = e.message
    }
  }
}

async function setMain(photo) {
  if (photoBusy.value) return
  photoBusy.value = true
  error.value = ''
  message.value = ''
  try {
    await api.setMainItemPhoto(itemId.value, photo.id)
    await refreshItem()
    message.value = '已设为相册主图。'
  } catch (e) {
    error.value = e.message
  } finally {
    photoBusy.value = false
  }
}

async function removePhoto(photo) {
  if (photoBusy.value) return
  const isLast = photos.value.length === 1
  const question = isLast
    ? '删除最后一张照片？删除后物品会回到草稿箱。'
    : '删除这张照片？此操作不可恢复。'
  if (!window.confirm(question)) return
  photoBusy.value = true
  error.value = ''
  message.value = ''
  try {
    await api.deleteItemPhoto(itemId.value, photo.id)
    await refreshItem()
    message.value = isLast ? '已删除最后一张照片，物品回到草稿箱。' : '已删除照片。'
  } catch (e) {
    error.value = e.message
  } finally {
    photoBusy.value = false
  }
}

onMounted(initialize)
watch(
  () => route.params.id,
  (newId, oldId) => {
    if (newId !== oldId) initialize()
  },
)
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <RouterLink :to="backTo" class="text-xs text-black/45 underline">{{ backLabel }}</RouterLink>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <h2 class="break-all text-base font-medium">{{ pageTitle }}</h2>
          <span
            v-if="isEdit && item"
            class="rounded-md px-1.5 py-0.5 text-[11px]"
            :class="item.is_draft ? 'bg-amber-50 text-amber-700' : 'bg-emerald-50 text-emerald-700'"
          >
            {{ item.is_draft ? '草稿 · 尚无照片' : '正式档案' }}
          </span>
        </div>
        <p class="mt-1 text-xs leading-relaxed text-black/45">
          {{
            isEdit
              ? '修改档案字段后点「保存档案」；照片的增删与主图设置即时生效。'
              : '填写档案并保存；照片可在保存后上传，无照片时会先进入草稿箱。'
          }}
        </p>
      </div>
      <button
        v-if="ready"
        type="button"
        class="btn-primary shrink-0"
        :disabled="saving || photoBusy"
        @click="save"
      >
        {{ saving ? '保存中…' : '保存档案' }}
      </button>
    </div>

    <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">
      {{ error }}
    </p>
    <p v-if="message" role="status" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <p v-if="loading" class="card text-center text-sm text-black/40">加载中…</p>

    <template v-else-if="ready">
      <div
        v-if="!isEdit"
        class="rounded-xl bg-amber-50 px-4 py-3 text-xs leading-relaxed text-amber-800 ring-1 ring-amber-200"
      >
        照片是正式档案的必填项之一。可以现在保存并进入编辑页上传照片；没有照片时物品先进入草稿箱，上传第一张照片后自动转正。
      </div>

      <!-- 编辑已有物品：照片管理单独一块，草稿时放在最前方便补照 -->
      <section v-if="isEdit && item" class="card">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 class="text-sm font-medium">照片</h2>
            <p class="mt-1 text-xs leading-relaxed text-black/50">
              {{
                item.is_draft
                  ? '当前是草稿：上传至少一张照片后自动转正。'
                  : '点击缩略图可查看大图；主图会作为物品档案封面。'
              }}
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <input
              ref="fileInput"
              type="file"
              accept="image/*"
              multiple
              class="hidden"
              :disabled="photoBusy"
              @change="onFilesSelected"
            />
            <button
              type="button"
              class="btn-primary"
              :disabled="photoBusy || saving"
              @click="triggerFilePicker"
            >
              {{ photoBusy ? '处理中…' : '上传照片' }}
            </button>
          </div>
        </div>
        <p v-if="uploadProgress" class="mt-2 text-xs text-black/50">{{ uploadProgress }}</p>
        <p class="mt-1 text-[11px] leading-relaxed text-black/40">
          单张不超过 20MB，支持常见图片格式；上传后自动纠正方向、压缩并生成缩略图，不保留原图。
        </p>

        <div
          v-if="photos.length === 0"
          class="mt-4 rounded-xl border border-dashed border-black/10 px-4 py-6 text-center text-sm text-black/45"
        >
          还没有照片，上传第一张即可转正。
        </div>
        <ul v-else class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <li
            v-for="p in photos"
            :key="p.id"
            class="overflow-hidden rounded-xl bg-black/[0.03] ring-1 ring-black/5"
          >
            <a
              :href="p.file_url"
              target="_blank"
              rel="noopener"
              class="block aspect-square bg-black/5"
              title="查看大图"
            >
              <img :src="p.thumb_url" :alt="`${item.name} 的照片`" class="h-full w-full object-cover" />
            </a>
            <div class="flex items-center justify-between gap-1 px-2 py-1.5 text-[11px]">
              <span v-if="p.is_main" class="rounded bg-emerald-50 px-1.5 py-0.5 text-emerald-700">主图</span>
              <span v-else class="text-black/35">照片</span>
              <div class="flex items-center gap-1">
                <button
                  v-if="!p.is_main"
                  type="button"
                  class="rounded px-1.5 py-0.5 text-black/55 hover:bg-black/5"
                  :disabled="photoBusy"
                  @click="setMain(p)"
                >
                  设为主图
                </button>
                <button
                  type="button"
                  class="rounded px-1.5 py-0.5 text-rose-500 hover:bg-rose-50"
                  :disabled="photoBusy"
                  @click="removePhoto(p)"
                >
                  删除
                </button>
              </div>
            </div>
          </li>
        </ul>
      </section>

      <!-- 基本信息 -->
      <section class="card">
        <h2 class="text-sm font-medium">基本信息</h2>
        <div class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="item-name">名称 *</label>
            <input
              id="item-name"
              v-model="form.name"
              class="input"
              placeholder="商品实物标签或电商平台上的正式名称"
            />
          </div>
          <div>
            <label class="label" for="item-alias">别名 / 昵称</label>
            <input
              id="item-alias"
              v-model="form.alias"
              class="input"
              placeholder="俗称、系列名等，用于辅助识别（可选）"
            />
          </div>
          <div>
            <label class="label" for="item-source-name">名称来源</label>
            <select id="item-source-name" v-model="form.name_source" class="input">
              <option value="product_label">商品实物标签</option>
              <option value="platform">电商平台商品名</option>
              <option value="manual">手动录入</option>
              <option value="template">模板</option>
            </select>
            <p class="mt-1 text-[11px] text-black/40">
              主名称请以实物标签或平台商品名为准，昵称俗称请填别名。
            </p>
          </div>
          <div>
            <label class="label" for="item-category">类目 *</label>
            <select
              id="item-category"
              v-model="form.category_id"
              class="input"
              @change="applyCategoryDefaults"
            >
              <option value="">请选择类目…</option>
              <option v-for="c in categoryTree" :key="c.id" :value="c.id">
                {{ '　'.repeat(c.depth) }}{{ c.name }}
              </option>
            </select>
            <p class="mt-1 text-[11px] text-black/40">
              选择/切换类目会带出模板默认值，下面的类型、周期等都可逐项覆盖。
            </p>
          </div>
          <div>
            <label class="label" for="item-type">物品类型</label>
            <select id="item-type" v-model="form.item_type" class="input" @change="onTypeChange">
              <option value="asset">资产（长期使用、按时间折旧）</option>
              <option value="consumable">消耗品（按件消耗、计数管理）</option>
            </select>
          </div>
          <div v-if="form.item_type === 'asset'">
            <label class="label" for="item-status">资产状态</label>
            <select id="item-status" v-model="form.status" class="input">
              <option value="in_use">在用</option>
              <option value="idle">闲置</option>
              <option value="discarded">已丢弃</option>
              <option value="sold">已转卖</option>
            </select>
          </div>
          <p v-else class="self-end rounded-xl bg-black/[0.03] px-3 py-2 text-xs leading-relaxed text-black/45">
            消耗品状态不手工设置，后续由未开封 / 已开封库存计数自动派生。
          </p>
          <div class="sm:col-span-2">
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <label class="label" for="item-brand">品牌</label>
                <input id="item-brand" v-model="form.brand" class="input" placeholder="可选" />
              </div>
              <div>
                <label class="label" for="item-model">型号</label>
                <input id="item-model" v-model="form.model" class="input" placeholder="可选" />
              </div>
              <div>
                <label class="label" for="item-spec">规格</label>
                <input id="item-spec" v-model="form.spec" class="input" placeholder="容量、尺寸、含量等" />
              </div>
            </div>
          </div>
          <div>
            <label class="label" for="item-barcode">条码</label>
            <input
              id="item-barcode"
              v-model="form.barcode"
              class="input font-mono"
              placeholder="可空、可后补"
            />
          </div>
          <div>
            <label class="label" for="item-barcode-type">条码类型</label>
            <select id="item-barcode-type" v-model="form.barcode_type" class="input">
              <option value="">未设置</option>
              <option value="manufacturer">厂商码</option>
              <option value="internal">自有码</option>
            </select>
          </div>
        </div>
      </section>

      <!-- 购入与位置 -->
      <section class="card">
        <h2 class="text-sm font-medium">购入与位置</h2>
        <div class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <label class="label" for="item-purchase-date">购入日期</label>
            <input id="item-purchase-date" v-model="form.purchase_date" type="date" class="input" />
          </div>
          <div>
            <label class="label" for="item-purchase-price">购入价格（元）</label>
            <input
              id="item-purchase-price"
              v-model="form.purchase_price_yuan"
              type="number"
              min="0"
              step="0.01"
              class="input"
              placeholder="留空 = 未填"
            />
          </div>
          <div>
            <label class="label" for="item-location">存放位置</label>
            <select id="item-location" v-model="form.location_id" class="input">
              <option value="">未定位</option>
              <option v-for="l in locationTree" :key="l.id" :value="l.id">
                {{ '　'.repeat(l.depth) }}{{ l.name }}
              </option>
            </select>
          </div>
        </div>
      </section>

      <!-- 周期与效期 -->
      <section class="card">
        <h2 class="text-sm font-medium">周期与效期</h2>
        <div v-if="form.item_type === 'asset'" class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="item-period">预期使用周期（天）</label>
            <input
              id="item-period"
              v-model="form.expected_period_days"
              type="number"
              min="1"
              step="1"
              class="input"
              placeholder="留空 = 未设置"
            />
          </div>
          <div>
            <label class="label" for="item-start-use">启用日期</label>
            <input id="item-start-use" v-model="form.start_use_date" type="date" class="input" />
          </div>
          <div class="sm:col-span-2">
            <label class="label" for="item-residual">残值比例覆盖 ρ（%）</label>
            <input
              id="item-residual"
              v-model="form.residual_ratio_percent"
              type="number"
              min="0"
              max="100"
              step="any"
              class="input sm:max-w-xs"
              placeholder="留空 = 继承类目"
            />
            <p class="mt-1 text-[11px] text-black/40">
              {{ categoryResidualHint }} 填 0 表示该物品按归零折旧覆盖，留空与 0 不同。
            </p>
          </div>
        </div>

        <div v-else class="mt-4 space-y-3">
          <label class="flex items-start gap-2 text-sm">
            <input
              v-model="form.expiry_tracking"
              type="checkbox"
              class="mt-1"
              @change="onExpiryTrackingChange"
            />
            <span>
              <span class="font-medium">开启效期跟踪</span>
              <span class="block text-xs text-black/45">
                开启后按批次管理效期（批次功能在后续任务包交付）；关闭时整个档案使用一个到期日。
              </span>
            </span>
          </label>
          <div v-if="!form.expiry_tracking" class="sm:max-w-xs">
            <label class="label" for="item-expire-date">到期日</label>
            <input id="item-expire-date" v-model="form.expire_date" type="date" class="input" />
            <p class="mt-1 text-[11px] text-black/40">仅对关闭效期跟踪的消耗品使用；可留空。</p>
          </div>
          <p
            v-else
            class="rounded-xl bg-black/[0.03] px-3 py-2 text-xs leading-relaxed text-black/45"
          >
            开启效期跟踪的消耗品按批次记录效期，物品上不填写单一到期日。
          </p>
        </div>
      </section>

      <div class="flex flex-wrap items-center justify-end gap-2">
        <RouterLink :to="backTo" class="btn-ghost">返回</RouterLink>
        <button
          type="button"
          class="btn-primary"
          :disabled="saving || photoBusy"
          @click="save"
        >
          {{ saving ? '保存中…' : isEdit ? '保存修改' : '保存并进入编辑页' }}
        </button>
      </div>
    </template>
  </div>
</template>
