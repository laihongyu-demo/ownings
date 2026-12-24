import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './App.vue'
import './style.css'

import Overview from './views/Overview.vue'
import Transactions from './views/Transactions.vue'
import Import from './views/Import.vue'
import Stats from './views/Stats.vue'
import Categories from './views/Categories.vue'
import ItemLayout from './views/ItemLayout.vue'
import ItemCategories from './views/ItemCategories.vue'
import ItemLocations from './views/ItemLocations.vue'
import ItemArchive from './views/ItemArchive.vue'
import ItemDrafts from './views/ItemDrafts.vue'
import ItemEdit from './views/ItemEdit.vue'
import Settings from './views/Settings.vue'
import Trash from './views/Trash.vue'
import Pair from './views/Pair.vue'
import Mobile from './views/Mobile.vue'

// 用 hash 路由而不是 history 模式：
// 单二进制内置静态资源时，hash 路由不需要服务端做 SPA fallback，
// 少一处能在部署时出错的地方（需求 C3：应用无状态）。
const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/overview' },
    { path: '/overview', name: 'overview', component: Overview, meta: { title: '总览' } },
    { path: '/transactions', name: 'transactions', component: Transactions, meta: { title: '流水' } },
    { path: '/import', name: 'import', component: Import, meta: { title: '导入' } },
    { path: '/stats', name: 'stats', component: Stats, meta: { title: '统计' } },
    { path: '/categories', name: 'categories', component: Categories, meta: { title: '分类' } },
    {
      path: '/items',
      component: ItemLayout,
      children: [
        { path: '', redirect: '/items/archive' },
        { path: 'archive', name: 'item-archive', component: ItemArchive, meta: { title: '物品 · 档案' } },
        { path: 'drafts', name: 'item-drafts', component: ItemDrafts, meta: { title: '物品 · 草稿箱' } },
        { path: 'new', name: 'item-new', component: ItemEdit, meta: { title: '物品 · 新建' } },
        { path: ':id/edit', name: 'item-edit', component: ItemEdit, meta: { title: '物品 · 编辑' } },
        { path: 'categories', name: 'item-categories', component: ItemCategories, meta: { title: '物品 · 类目模板' } },
        { path: 'locations', name: 'item-locations', component: ItemLocations, meta: { title: '物品 · 位置管理' } },
      ],
    },
    { path: '/trash', name: 'trash', component: Trash, meta: { title: '回收站' } },
    { path: '/settings', name: 'settings', component: Settings, meta: { title: '设置' } },
    // 扫码进来直接到配对页；#/pair?code=xxx
    { path: '/pair', name: 'pair', component: Pair, meta: { title: '配对' } },
    // 移动端只读看板（需求 6.1 移动端 /m）
    { path: '/m', name: 'mobile', component: Mobile, meta: { title: '移动看板' } },
  ],
})

createApp(App).use(router).mount('#app')
