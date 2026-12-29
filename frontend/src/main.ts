/** 界面入口：初始化 Wails 后端桥接后挂载 Vue 应用。 */
import './assets/main.css'

import { createApp } from 'vue'
import { initAppApi } from './api'

async function bootstrap(): Promise<void> {
  await initAppApi()
  const { default: App } = await import('./App.vue')
  createApp(App).mount('#app')
}

void bootstrap()
