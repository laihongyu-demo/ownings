import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './App.vue'
import './style.css'

import Overview from './views/Overview.vue'
import Transactions from './views/Transactions.vue'
import Import from './views/Import.vue'
import Stats from './views/Stats.vue'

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
  ],
})

createApp(App).use(router).mount('#app')
