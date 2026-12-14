<script setup>
import { onMounted, ref, computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, yuan, fmtDate, fmtDateTime } from '../api.js'

const accounts = ref([])
const groups = ref([])
const files = ref([])
const fileInput = ref(null)
const chosen = ref(null)
const preview = ref(null)
// 目标是账户组（group:<id>，按规则分流到子账户）或单个账户（account:<id>）
const target = ref('')
const rules = ref([])
const newRule = ref({ keyword: '', target_account_id: '', priority: 10 })
const busy = ref(false)
// initialLoading 区分「首次加载中」与「确实没有账户」：
// accounts 初始是空数组，若直接用它判断空状态，首帧会闪一下「还没有账户」。
const initialLoading = ref(true)
const error = ref('')
const message = ref('')

function reset() {
  chosen.value = null
  preview.value = null
  if (fileInput.value) fileInput.value.value = ''
}

const selectedGroupId = computed(() =>
  target.value.startsWith('group:') ? Number(target.value.slice('group:'.length)) : 0,
)
const selectedGroup = computed(() => groups.value.find((g) => g.id === selectedGroupId.value))
const groupAccounts = computed(() =>
  accounts.value.filter((a) => a.group_id === selectedGroupId.value),
)

async function load() {
  try {
    const [accRes, groupRes, fileRes] = await Promise.all([
      api.listAccounts(),
      api.listAccountGroups(),
      api.listImportFiles(),
    ])
    accounts.value = accRes.accounts || []
    groups.value = groupRes.groups || []
    files.value = fileRes.files || []
    if (!target.value) {
      const first = accounts.value.find((a) => a.is_active)
      target.value = first ? `account:${first.id}` : ''
    }
  } catch (e) {
    error.value = e.message
  } finally {
    initialLoading.value = false
  }
}

// 切换到账户组时加载分流规则
watch(selectedGroupId, async (gid) => {
  rules.value = []
  if (!gid) return
  try {
    rules.value = (await api.listAccountMapRules(gid)).rules || []
  } catch (e) {
    error.value = e.message
  }
})

async function addRule() {
  if (!selectedGroupId.value || !newRule.value.keyword.trim() || !newRule.value.target_account_id) return
  try {
    await api.createAccountMapRule(selectedGroupId.value, {
      keyword: newRule.value.keyword.trim(),
      target_account_id: Number(newRule.value.target_account_id),
      priority: Number(newRule.value.priority) || 0,
    })
    newRule.value.keyword = ''
    rules.value = (await api.listAccountMapRules(selectedGroupId.value)).rules || []
  } catch (e) {
    error.value = e.message
  }
}

async function removeRule(rule) {
  try {
    await api.deleteAccountMapRule(rule.id)
    rules.value = (await api.listAccountMapRules(selectedGroupId.value)).rules || []
  } catch (e) {
    error.value = e.message
  }
}

async function doPreview(ev) {
  const file = ev.target.files?.[0]
  if (!file) return
  chosen.value = file
  error.value = ''
  message.value = ''
  busy.value = true
  try {
    const fd = new FormData()
    fd.append('file', file)
    const qs = selectedGroupId.value ? `?group_id=${selectedGroupId.value}` : ''
    const res = await fetch(`/api/import/preview${qs}`, { method: 'POST', body: fd })
    const body = await res.json()
    if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`)
    preview.value = body
  } catch (e) {
    error.value = e.message
    preview.value = null
  } finally {
    busy.value = false
  }
}

async function doCommit() {
  if (!chosen.value || !target.value) return
  busy.value = true
  error.value = ''
  try {
    const fd = new FormData()
    fd.append('file', chosen.value)
    const qs = selectedGroupId.value
      ? `group_id=${selectedGroupId.value}`
      : `account_id=${target.value.slice('account:'.length)}`
    const res = await fetch(`/api/import/commit?${qs}`, {
      method: 'POST',
      body: fd,
    })
    const body = await res.json()
    if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`)
    message.value = `导入完成：新增 ${body.inserted} 笔，跳过重复 ${body.duplicated} 笔，未入库 ${body.skipped} 行`
    reset()
    await load()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function undo(batch) {
  if (!confirm(`撤销批次 #${batch.id}（${batch.row_count} 笔）？`)) return
  try {
    const res = await api.undoImport(batch.id)
    message.value = `已撤销 ${res.revoked} 笔`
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
    <p v-if="message" class="rounded-xl bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {{ message }}
    </p>

    <!-- 没有账户时，导入是走不下去的：必须明确指路，而不是让下拉框空着 -->
    <p
      v-if="!initialLoading && accounts.length === 0"
      class="rounded-xl bg-amber-50 px-4 py-3 text-sm text-amber-800"
    >
      还没有账户。账单必须归到某个账户下，先去创建一个：
      <RouterLink to="/overview" class="font-medium underline">去总览创建账户 →</RouterLink>
    </p>

    <section class="card">
      <h2 class="text-sm font-medium">导入账单</h2>
      <p class="mt-1 text-xs text-black/40">
        支持支付宝 CSV、微信支付 XLSX。识别按内容判断，改文件名不影响。
      </p>

      <div class="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label class="label">账单文件</label>
          <input
            ref="fileInput"
            type="file"
            accept=".csv,.xlsx"
            class="input file:mr-3 file:rounded-lg file:border-0 file:bg-black/5 file:px-3 file:py-1 file:text-xs"
            @change="doPreview"
          />
        </div>
        <div>
          <label class="label">导入到</label>
          <select v-model="target" class="input">
            <optgroup v-if="groups.length" label="按账户组导入（按规则分流到子账户）">
              <option v-for="g in groups" :key="'g' + g.id" :value="'group:' + g.id">
                {{ g.name }}
              </option>
            </optgroup>
            <optgroup label="按单个账户导入">
              <option
                v-for="a in accounts.filter((x) => x.is_active)"
                :key="'a' + a.id"
                :value="'account:' + a.id"
              >
                {{ a.name }}
              </option>
            </optgroup>
          </select>
        </div>
      </div>

      <!-- 账户组分流：默认账户与规则 -->
      <div v-if="selectedGroup" class="mt-3 rounded-xl bg-black/[0.03] p-3 text-xs">
        <p class="text-black/60">
          <span class="font-medium">{{ selectedGroup.name }}</span>
          · 未命中规则的记录落到默认账户
          <span v-if="selectedGroup.default_account_id" class="text-black/80">
            「{{ accounts.find((a) => a.id === selectedGroup.default_account_id)?.name || '#' + selectedGroup.default_account_id }}」
          </span>
          <span v-else class="text-rose-600">（尚未设置，无法导入）</span>
        </p>
        <p class="mt-1 text-black/40">默认账户在「总览 → 管理分组 → 编辑分组」里设置。</p>

        <ul v-if="rules.length" class="mt-2 space-y-1">
          <li v-for="rule in rules" :key="rule.id" class="flex items-center justify-between">
            <span>
              含「<span class="font-medium">{{ rule.keyword }}</span>」→
              {{ accounts.find((a) => a.id === rule.target_account_id)?.name || '#' + rule.target_account_id }}
              <span class="text-black/30">（优先级 {{ rule.priority }}）</span>
            </span>
            <button class="text-black/30 hover:text-rose-600" @click="removeRule(rule)">删除</button>
          </li>
        </ul>
        <div class="mt-2 flex flex-wrap items-end gap-2">
          <div class="flex-1">
            <label class="label">关键词（商品名或商户包含）</label>
            <input v-model="newRule.keyword" class="input !py-1 text-xs" placeholder="如：余额宝 / 花呗" @keyup.enter="addRule" />
          </div>
          <div>
            <label class="label">落到账户</label>
            <select v-model="newRule.target_account_id" class="input !py-1 text-xs" style="width: 9rem">
              <option value="">选择…</option>
              <option v-for="a in groupAccounts" :key="a.id" :value="a.id">{{ a.name }}</option>
            </select>
          </div>
          <button class="btn-primary !px-3 !py-1" @click="addRule">添加规则</button>
        </div>
      </div>

      <p v-if="busy" class="mt-3 text-xs text-black/40">处理中…</p>

      <!-- 预览 -->
      <div v-if="preview" class="mt-5 rounded-xl bg-black/[0.03] p-4">
        <div class="flex flex-wrap items-center gap-x-6 gap-y-1 text-xs text-black/60">
          <span class="font-medium text-ink">{{ preview.platform }}</span>
          <span>数据行 {{ preview.stats.total_rows }}</span>
          <span>可入库 {{ preview.stats.parsed }}</span>
          <span v-if="preview.stats.skipped">跳过 {{ preview.stats.skipped }}</span>
          <span v-if="preview.stats.date_from">{{ preview.stats.date_from }} ~ {{ preview.stats.date_to }}</span>
        </div>

        <p v-if="preview.already_imported" class="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-700">
          {{ preview.already_imported }}
        </p>

        <p v-if="preview.stats.closed || preview.stats.unknown_status" class="mt-2 text-xs text-black/50">
          未入库：交易关闭 {{ preview.stats.closed }} 笔、状态未知 {{ preview.stats.unknown_status }} 笔
          —— 这些行没有实质支出，不计入账目。
        </p>

        <div v-if="preview.routing?.length" class="mt-2 rounded-lg bg-white/70 px-3 py-2 text-xs">
          <span class="text-black/50">分流预览：</span>
          <span v-for="r in preview.routing" :key="r.account_id" class="mr-3">
            {{ r.account_name }} {{ r.count }} 笔
          </span>
        </div>

        <details v-if="preview.skipped_rows?.length" class="mt-2 text-xs">
          <summary class="cursor-pointer text-black/40">查看被跳过的行</summary>
          <ul class="mt-1 space-y-1 text-black/50">
            <li v-for="(s, i) in preview.skipped_rows.slice(0, 10)" :key="i">
              第 {{ s.line }} 行 · {{ s.reason }} · {{ s.preview }}
            </li>
          </ul>
        </details>

        <div class="mt-3 max-h-48 overflow-auto">
          <table class="w-full text-xs">
            <thead class="text-left text-black/40">
              <tr>
                <th class="py-1 font-normal">日期</th>
                <th class="py-1 font-normal">方向</th>
                <th class="py-1 text-right font-normal">金额</th>
                <th class="py-1 pl-3 font-normal">商户</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in preview.sample" :key="i" class="border-t border-black/5">
                <td class="py-1">{{ fmtDate(r.occur_date) }}</td>
                <td class="py-1">{{ { income: '收入', expense: '支出', neutral: '中性' }[r.direction] }}</td>
                <td class="num py-1 text-right">{{ yuan(r.amount_cents) }}</td>
                <td class="truncate py-1 pl-3">{{ r.merchant }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="mt-4 flex justify-end gap-2">
          <button class="btn-ghost" @click="reset">取消</button>
          <button class="btn-primary" :disabled="busy || preview.already_imported" @click="doCommit">
            确认导入 {{ preview.stats.parsed }} 笔
          </button>
        </div>
      </div>
    </section>

    <!-- 导入历史 -->
    <section class="card">
      <h2 class="mb-3 text-sm font-medium">导入历史</h2>
      <p v-if="files.length === 0" class="py-4 text-center text-sm text-black/40">还没有导入记录</p>
      <ul v-else class="divide-y divide-black/5">
        <li v-for="f in files" :key="f.id" class="flex items-center justify-between py-3 text-sm">
          <div>
            <p :class="f.revoked_at ? 'text-black/30 line-through' : ''">
              #{{ f.id }} · {{ f.adapter_id }} · {{ f.row_count }} 笔
            </p>
            <p class="text-xs text-black/40">
              {{ fmtDateTime(f.imported_at) }}
              <span v-if="f.date_from"> · {{ f.date_from }} ~ {{ f.date_to }}</span>
              <span v-if="f.revoked_at"> · 已撤销</span>
            </p>
          </div>
          <button
            v-if="!f.revoked_at"
            class="text-xs text-black/40 hover:text-rose-600"
            @click="undo(f)"
          >
            撤销
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
