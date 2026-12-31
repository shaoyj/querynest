<template>
  <div class="tabbar">
    <div ref="tabsEl" class="tabs" @wheel="onWheel">
      <div
        v-for="t in store.state.tabs"
        :key="t.key"
        class="tab"
        :class="{ active: t.key === store.state.activeTabKey }"
        :title="tabTitle(t)"
        @click="store.state.activeTabKey = t.key"
        @mousedown.middle.prevent="store.closeTab(t.key)"
      >
        <el-icon class="tab-icon"><component :is="iconFor(t.type)" /></el-icon>
        <span class="tab-name ellipsis">{{ t.title }}</span>
        <button class="tab-close" title="关闭标签页" @click.stop="store.closeTab(t.key)">
          <el-icon><Close /></el-icon>
        </button>
      </div>
    </div>
    <button class="icon-btn add-btn" :title="isRedis ? '新建 Redis 控制台' : '新建 SQL 查询'" :disabled="!store.state.activeConnId" @click="newTab">
      <el-icon><Plus /></el-icon>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Close, Plus, Document, Grid, Setting, Coin, Key, Monitor } from '@element-plus/icons-vue'
import * as store from '@/stores/app'
import type { Tab, TabType } from '@/types'

const tabsEl = ref<HTMLElement>()

function iconFor(type: TabType) {
  switch (type) {
    case 'sql':
      return Document
    case 'data':
      return Grid
    case 'structure':
      return Setting
    case 'dbinfo':
      return Coin
    case 'redis':
      return Monitor
    case 'rediskey':
      return Key
  }
}

function tabTitle(t: Tab): string {
  const c = store.state.connections.find((x) => x.id === t.connId)
  if (store.engineOf(c) === 'redis') {
    return [c?.name, `db${t.db}`, t.type === 'rediskey' ? t.table : ''].filter(Boolean).join(' / ') || t.title
  }
  return [c?.name, t.db, t.table].filter(Boolean).join(' / ') || t.title
}

function onWheel(e: WheelEvent) {
  if (!tabsEl.value || Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return
  tabsEl.value.scrollLeft += e.deltaY
}

const isRedis = computed(() => store.engineOf(store.activeConn.value) === 'redis')
function newTab() {
  if (!store.state.activeConnId) return
  if (isRedis.value) store.openRedisTab(store.state.activeConnId, store.state.activeDb)
  else store.openSqlTab(store.state.activeConnId, store.state.activeDb)
}
</script>

<style scoped>
.tabbar {
  height: var(--tabbar-h);
  flex: none;
  display: flex;
  align-items: stretch;
  background: var(--panel-2);
  border-bottom: 1px solid var(--border);
}
.tabs {
  flex: 1;
  display: flex;
  align-items: stretch;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}
.tabs::-webkit-scrollbar {
  display: none;
}
.tab {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 8px 0 11px;
  max-width: 210px;
  min-width: 96px;
  border-right: 1px solid var(--border);
  color: var(--text-2);
  cursor: pointer;
  font-size: 12.5px;
  position: relative;
  user-select: none;
  white-space: nowrap;
  flex: none;
}
.tab:hover {
  background: var(--panel-3);
  color: var(--text);
}
.tab.active {
  background: var(--panel);
  color: var(--text);
  font-weight: 550;
}
.tab.active::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: 0;
  height: 2px;
  background: var(--accent);
}
.tab-icon {
  font-size: 13px;
  flex: none;
  opacity: 0.8;
}
.tab.active .tab-icon {
  color: var(--accent);
  opacity: 1;
}
.tab-name {
  flex: 1;
  min-width: 0;
}
.tab-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
  padding: 0;
  flex: none;
  opacity: 0;
}
.tab:hover .tab-close,
.tab.active .tab-close {
  opacity: 1;
}
.tab-close:hover {
  background: var(--border);
  color: var(--text);
}
.tab-close .el-icon {
  font-size: 12px;
}
.add-btn {
  margin: auto 6px;
}
</style>
