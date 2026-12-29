/** 构建与运行环境类型声明：启用 Vite 客户端类型及 window.api 契约。 */
/// <reference types="vite/client" />

import type { AppApi } from '../shared/application-interface'

declare global {
  interface Window {
    api: AppApi
  }
}
