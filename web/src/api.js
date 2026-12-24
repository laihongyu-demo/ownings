// 极简 API 客户端。
//
// 约定：后端所有金额字段以 _cents 结尾、单位是「分」；
// 本文件统一在展示层转成元，避免每个组件各写一遍除法。
// 后端错误统一返回 { error: "..." }，这里抛出带该文案的 Error。

const BASE = ''

// 401 的处理由上层注册（见 auth.js），避免这里反向 import 造成循环依赖。
let unauthorizedHandler = null
export function setUnauthorizedHandler(fn) {
  unauthorizedHandler = fn
}

async function request(path, options = {}) {
  const res = await fetch(BASE + path, {
    headers: { 'Content-Type': 'application/json; charset=utf-8', ...(options.headers || {}) },
    ...options,
  })

  if (res.status === 204) return null

  const text = await res.text()
  let body = null
  if (text) {
    try {
      body = JSON.parse(text)
    } catch {
      body = { error: text }
    }
  }

  if (!res.ok) {
    // 令牌被吊销或过期时，任何一次请求都应立刻让界面回到「未配对」状态
    if (res.status === 401 && unauthorizedHandler) unauthorizedHandler()
    const msg = (body && body.error) || `请求失败（HTTP ${res.status}）`
    throw new Error(msg)
  }
  return body
}

export const api = {
  // 账户
  listAccounts: () => request('/api/accounts'),
  createAccount: (payload) => request('/api/accounts', { method: 'POST', body: JSON.stringify(payload) }),
  updateAccount: (id, payload) =>
    request(`/api/accounts/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),

  // 账户分组
  listAccountGroups: () => request('/api/account-groups'),
  createAccountGroup: (payload) =>
    request('/api/account-groups', { method: 'POST', body: JSON.stringify(payload) }),
  updateAccountGroup: (id, payload) =>
    request(`/api/account-groups/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteAccountGroup: (id) => request(`/api/account-groups/${id}`, { method: 'DELETE' }),
  listAccountMapRules: (groupId) => request(`/api/account-groups/${groupId}/rules`),
  createAccountMapRule: (groupId, payload) =>
    request(`/api/account-groups/${groupId}/rules`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteAccountMapRule: (id) => request(`/api/account-map-rules/${id}`, { method: 'DELETE' }),

  balanceAsOf: (id, asOf) =>
    request(`/api/accounts/${id}/balance${asOf ? `?asOf=${encodeURIComponent(asOf)}` : ''}`),
  listSnapshots: (id) => request(`/api/accounts/${id}/snapshots`),
  addSnapshot: (id, payload) =>
    request(`/api/accounts/${id}/snapshots`, { method: 'POST', body: JSON.stringify(payload) }),
  deactivate: (id) => request(`/api/accounts/${id}/deactivate`, { method: 'POST' }),
  activate: (id) => request(`/api/accounts/${id}/activate`, { method: 'POST' }),
  reconcile: (id, payload) =>
    request(`/api/accounts/${id}/reconcile`, { method: 'POST', body: JSON.stringify(payload) }),

  // 流水
  listTransactions: (params = {}) => {
    const q = new URLSearchParams()
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') q.set(k, v)
    })
    const qs = q.toString()
    return request(`/api/transactions${qs ? `?${qs}` : ''}`)
  },
  createTransaction: (payload) =>
    request('/api/transactions', { method: 'POST', body: JSON.stringify(payload) }),
  updateTransaction: (id, payload) =>
    request(`/api/transactions/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  setTransactionCategory: (id, payload) =>
    request(`/api/transactions/${id}/category`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteTransaction: (id) => request(`/api/transactions/${id}`, { method: 'DELETE' }),
  refundTransaction: (id, payload) =>
    request(`/api/transactions/${id}/refund`, { method: 'POST', body: JSON.stringify(payload) }),
  batchDeleteTransactions: (ids) =>
    request('/api/transactions/batch/delete', { method: 'POST', body: JSON.stringify({ ids }) }),
  batchSetCategory: (ids, payload) =>
    request('/api/transactions/batch/category', {
      method: 'POST',
      body: JSON.stringify({ ids, ...payload }),
    }),
  batchSetTags: (ids, payload) =>
    request('/api/transactions/batch/tags', {
      method: 'POST',
      body: JSON.stringify({ ids, ...payload }),
    }),
  batchRestoreTrash: (ids) =>
    request('/api/trash/batch/restore', { method: 'POST', body: JSON.stringify({ ids }) }),

  // 统计
  stats: (params = {}) => {
    const q = new URLSearchParams()
    Object.entries(params).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') q.set(k, v)
    })
    const qs = q.toString()
    return request(`/api/stats${qs ? `?${qs}` : ''}`)
  },

  // 分类
  listCategories: () => request('/api/categories'),
  createCategory: (payload) =>
    request('/api/categories', { method: 'POST', body: JSON.stringify(payload) }),
  deleteCategory: (id) => request(`/api/categories/${id}`, { method: 'DELETE' }),
  listRules: () => request('/api/rules'),
  createRule: (payload) => request('/api/rules', { method: 'POST', body: JSON.stringify(payload) }),
  deleteRule: (id) => request(`/api/rules/${id}`, { method: 'DELETE' }),
  applyRules: () => request('/api/classify/apply', { method: 'POST' }),

  // 物品类目与模板（M2-01，需求 7.5.1）
  listItemCategories: () => request('/api/item-categories'),
  createItemCategory: (payload) =>
    request('/api/item-categories', { method: 'POST', body: JSON.stringify(payload) }),
  updateItemCategory: (id, payload) =>
    request(`/api/item-categories/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteItemCategory: (id) => request(`/api/item-categories/${id}`, { method: 'DELETE' }),

  // 位置管理（M2-03，需求 7.5.5）
  listLocations: () => request('/api/locations'),
  createLocation: (payload) =>
    request('/api/locations', { method: 'POST', body: JSON.stringify(payload) }),
  updateLocation: (id, payload) =>
    request(`/api/locations/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteLocation: (id) => request(`/api/locations/${id}`, { method: 'DELETE' }),

  // 物品档案与照片（M2-02，需求 7.5.2 / 7.5.3）
  listItems: (draft) =>
    request(`/api/items${draft === undefined || draft === null ? '' : `?draft=${draft}`}`),
  getItem: (id) => request(`/api/items/${id}`),
  createItem: (payload) =>
    request('/api/items', { method: 'POST', body: JSON.stringify(payload) }),
  updateItem: (id, payload) =>
    request(`/api/items/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  uploadItemPhoto: (itemId, file) => {
    const fd = new FormData()
    fd.append('file', file, file.name)
    // 不指定 Content-Type，让浏览器自动带上 multipart boundary。
    return request(`/api/items/${itemId}/photos`, { method: 'POST', body: fd, headers: {} })
  },
  setMainItemPhoto: (itemId, photoId) =>
    request(`/api/items/${itemId}/photos/${photoId}/main`, { method: 'PUT' }),
  deleteItemPhoto: (itemId, photoId) =>
    request(`/api/items/${itemId}/photos/${photoId}`, { method: 'DELETE' }),

  // 标签
  listTags: () => request('/api/tags'),
  createTag: (name) =>
    request('/api/tags', { method: 'POST', body: JSON.stringify({ name }) }),
  deleteTag: (id) => request(`/api/tags/${id}`, { method: 'DELETE' }),
  setTransactionTags: (id, tagIds) =>
    request(`/api/transactions/${id}/tags`, {
      method: 'PUT',
      body: JSON.stringify({ tag_ids: tagIds }),
    }),

  // 提醒与还款提醒配置
  listReminders: (status = 'pending') => request(`/api/reminders?status=${status}`),
  setReminderStatus: (id, status) =>
    request(`/api/reminders/${id}/status`, {
      method: 'POST',
      body: JSON.stringify({ status }),
    }),
  getRepaymentConfig: () => request('/api/config/repayment-remind-days'),
  setRepaymentConfig: (days) =>
    request('/api/config/repayment-remind-days', {
      method: 'PUT',
      body: JSON.stringify({ days }),
    }),

  // 导入
  listImportFiles: () => request('/api/import/files'),
  undoImport: (id) => request(`/api/import/files/${id}/revoke`, { method: 'POST' }),

  // 回收站
  listTrash: () => request('/api/trash'),
  restoreTransaction: (id) => request(`/api/trash/${id}/restore`, { method: 'POST' }),
  purgeTransaction: (id) => request(`/api/trash/${id}`, { method: 'DELETE' }),

  // 配对与设备
  authState: () => request('/api/auth/state'),
  createPairing: () => request('/api/pairing/session', { method: 'POST' }),
  claimPairing: (payload) =>
    request('/api/pairing/claim', { method: 'POST', body: JSON.stringify(payload) }),
  listDevices: () => request('/api/devices'),
  revokeDevice: (id) => request(`/api/devices/${id}`, { method: 'DELETE' }),
  revokeAllDevices: () => request('/api/devices', { method: 'DELETE' }),
}

// 分 → 元，两位小数
export function yuan(cents) {
  if (cents === null || cents === undefined) return '—'
  const sign = cents < 0 ? '-' : ''
  const v = Math.abs(cents)
  return `${sign}${(v / 100).toFixed(2)}`
}

export const ACCOUNT_TYPES = [
  { value: 'cash', label: '现金' },
  { value: 'debit', label: '储蓄卡' },
  { value: 'credit_card', label: '信用卡' },
  { value: 'platform', label: '平台账户' },
  { value: 'investment', label: '投资' },
]

export function accountTypeLabel(v) {
  // 兼容旧数据/旧缓存：合并前支付宝、微信是独立类型（ADR-0011）
  if (v === 'alipay' || v === 'wechat') return '平台账户'
  return ACCOUNT_TYPES.find((t) => t.value === v)?.label ?? v
}

// ---------- 时间处理 ----------
//
// 后端所有时间都是 RFC3339 的 UTC 字符串（带 Z）。界面必须转成本地时区显示，
// 直接对字符串 slice 会显示 UTC，东八区就差 8 小时。
//
// 另一个坑：`new Date(...).toISOString().slice(0,10)` 会把本地日期转成 UTC 再截取，
// 本地 12-01 00:00 会变成 11-30T16:00Z —— 得到的日期比实际早一天。
// 所以「今天」「本月」这类本地日期一律用 toLocalDate 计算，不经过 toISOString。

const pad = (n) => String(n).padStart(2, '0')

// toLocalDate 把 Date 格式成本地时区的 YYYY-MM-DD。
export function toLocalDate(d = new Date()) {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

// fmtDate 把后端的时间字符串格式成本地日期。
export function fmtDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso).slice(0, 10)
  return toLocalDate(d)
}

// fmtDateTime 把后端的时间字符串格式成本地「YYYY-MM-DD HH:mm」。
export function fmtDateTime(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso).slice(0, 16).replace('T', ' ')
  return `${toLocalDate(d)} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
