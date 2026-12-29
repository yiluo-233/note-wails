<script setup lang="ts">
/** 主页标题栏：显示标签页、新增/关闭入口与无边框窗口控制按钮。 */
import { onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Quit,
  WindowIsMaximised,
  WindowMinimise,
  WindowToggleMaximise
} from '../wailsjs/runtime/runtime'

defineProps<{ homeTabs: { id: number }[]; activeTabId: number }>()
const emit = defineEmits<{ select: [id: number]; close: [id: number]; add: [] }>()

const isMaximised = ref(false)

async function syncMaximised(): Promise<void> {
  try {
    isMaximised.value = await WindowIsMaximised()
  } catch {
    /* 忽略非桌面环境下的状态查询错误。 */
  }
}

async function toggleMaximise(): Promise<void> {
  WindowToggleMaximise()
  await syncMaximised()
}

onMounted(() => {
  void syncMaximised()
  window.addEventListener('resize', syncMaximised)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', syncMaximised)
})
</script>
<template>
  <div class="window-titlebar" @dblclick.self="toggleMaximise">
    <TransitionGroup
      name="home-tab"
      tag="div"
      class="home-tabs"
      role="tablist"
      aria-label="主页标签页"
    >
      <div
        v-for="(tab, index) in homeTabs"
        :key="tab.id"
        class="home-tab"
        :class="{ active: activeTabId === tab.id }"
      >
        <button
          :id="`home-tab-${tab.id}`"
          class="home-tab-select"
          role="tab"
          :aria-selected="activeTabId === tab.id"
          aria-controls="home-panel"
          @click="emit('select', tab.id)"
        >
          主页
        </button>
        <button
          v-if="index > 0"
          class="home-tab-close"
          aria-label="关闭主页标签页"
          title="关闭标签页 (Ctrl+W)"
          @click="emit('close', tab.id)"
        >
          ×
        </button>
      </div>
    </TransitionGroup>
    <button
      class="new-home-tab"
      aria-label="新建主页标签页"
      title="新建主页标签页"
      @click="emit('add')"
    >
      +
    </button>
    <div class="window-drag-spacer" @dblclick="toggleMaximise" />
    <div class="window-controls" aria-label="窗口控制">
      <button class="window-control" aria-label="最小化" title="最小化" @click="WindowMinimise">
        <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
          <path d="M1 5h8" stroke="currentColor" stroke-width="1.1" />
        </svg>
      </button>
      <button
        class="window-control"
        :aria-label="isMaximised ? '还原' : '最大化'"
        :title="isMaximised ? '还原' : '最大化'"
        @click="toggleMaximise"
      >
        <svg v-if="!isMaximised" width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
          <rect
            x="1.5"
            y="1.5"
            width="7"
            height="7"
            fill="none"
            stroke="currentColor"
            stroke-width="1.1"
          />
        </svg>
        <svg v-else width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
          <path
            d="M3 3V1.5h5.5V7H7M1.5 3H7v5.5H1.5Z"
            fill="none"
            stroke="currentColor"
            stroke-width="1.1"
          />
        </svg>
      </button>
      <button class="window-control close" aria-label="关闭" title="关闭" @click="Quit">
        <svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
          <path d="M1.5 1.5l7 7M8.5 1.5l-7 7" stroke="currentColor" stroke-width="1.1" />
        </svg>
      </button>
    </div>
  </div>
</template>
<style scoped>
.home-tabs {
  display: flex;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
  --wails-draggable: no-drag;
}
.home-tab {
  display: flex;
  flex: 0 0 auto;
  width: 180px;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  align-items: center;
  border-radius: 6px 6px 0 0;
  height: 30px;
  border: 1px solid transparent;
}
.home-tab-enter-active,
.home-tab-leave-active {
  transition:
    width 220ms ease,
    opacity 180ms ease,
    transform 220ms ease;
  pointer-events: none;
}
.home-tab-enter-from,
.home-tab-leave-to {
  width: 0;
  opacity: 0;
  transform: translateX(-8px);
  border-left-width: 0;
  border-right-width: 0;
}
.home-tab-close {
  flex-shrink: 0;
}
@media (prefers-reduced-motion: reduce) {
  .home-tab-enter-active,
  .home-tab-leave-active {
    transition: none;
  }
}
.home-tab.active {
  background: var(--bg);
  border-color: var(--border);
  border-bottom-color: var(--bg);
}
.home-tab-select {
  flex: 1;
  min-width: 0;
  text-align: left;
  padding: 3px 10px;
  font-size: 12px;
  background: transparent;
  border: 0;
}
.home-tab-close,
.new-home-tab {
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--text-2);
  --wails-draggable: no-drag;
}
.home-tab-close {
  width: 22px;
  height: 22px;
  margin-right: 5px;
  font-size: 18px;
}
.new-home-tab {
  width: 28px;
  height: 25px;
  flex-shrink: 0;
  margin: 0 4px;
  font-size: 18.4px;
  color: #aeb3bc;
}
.home-tab-close:hover,
.new-home-tab:hover {
  background: var(--border);
  color: var(--text);
}
.window-drag-spacer {
  flex: 1;
  height: 100%;
  min-width: 24px;
  --wails-draggable: drag;
}
.window-controls {
  display: flex;
  align-items: stretch;
  height: 100%;
  flex-shrink: 0;
  margin-top: -3px;
  --wails-draggable: no-drag;
}
.window-control {
  width: 46px;
  height: var(--titlebar-height);
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--text);
}
.window-control:hover {
  background: var(--border);
}
.window-control.close:hover {
  background: #e81123;
  color: #ffffff;
}
/* 将侧边栏分隔线延伸到标题栏，同时不拦截输入事件。 */
.window-titlebar::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: calc(var(--sidebar-width) - 1px);
  width: 1px;
  background: var(--border);
  pointer-events: none;
}
.window-titlebar {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: var(--titlebar-height);
  display: flex;
  align-items: center;
  padding: 3px 0 0 var(--sidebar-width);
  background: var(--chrome-bg);
  color: var(--text-2);
  font-size: 12px;
  --wails-draggable: drag;
  user-select: none;
  z-index: 20;
}
button:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
</style>
