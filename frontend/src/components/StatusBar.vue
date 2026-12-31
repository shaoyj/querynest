<template>
  <footer class="statusbar">
    <span class="dot" :class="statusClass"></span>
    <span class="item">{{ connLabel }}</span>
    <span v-if="conn && store.state.activeDb" class="item sep">{{ isRedis ? `db${store.state.activeDb}` : store.state.activeDb }}</span>
    <span v-if="conn" class="tag" :class="store.engineOf(conn) === 'redis' ? 'redis' : ''">{{ isRedis ? 'Redis' : 'MySQL' }}</span>
    <span v-if="conn" class="tag" :class="store.modeClass(conn.accessMode)" :title="store.modeHint(conn.accessMode, store.engineOf(conn))">
      {{ store.modeLabel(conn.accessMode) }}模式
    </span>
    <span v-if="!isRedis && store.state.activeConnId && store.state.objectsError[objKey(store.state.activeConnId, store.state.activeDb)]" class="item err">
      刷新表失败：{{ store.state.objectsError[objKey(store.state.activeConnId, store.state.activeDb)] }}
    </span>
    <span class="spacer"></span>
    <span v-if="store.state.tabs.length" class="item">{{ store.state.tabs.length }} 个标签页</span>
    <span class="item">本地服务 127.0.0.1</span>
    <span class="item">v{{ store.state.version || '0.1.0' }}</span>
  </footer>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import * as store from '@/stores/app'

const conn = computed(() => store.activeConn.value)
const isRedis = computed(() => store.engineOf(conn.value) === 'redis')
const connLabel = computed(() => {
  const c = conn.value
  if (!c) return '未选择数据源'
  return `${c.user || (isRedis.value ? 'default' : '')}@${c.host}:${c.port}`
})
const statusClass = computed(() => {
  const s = store.activeStatus.value.state
  return s === 'ok' ? 'ok' : s === 'error' ? 'error' : s === 'loading' ? 'loading' : 'idle'
})
const objKey = store.objKey
</script>

<style scoped>
.statusbar {
  height: var(--statusbar-h);
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px;
  background: var(--panel-2);
  border-top: 1px solid var(--border);
  color: var(--text-3);
  font-size: 11.5px;
  white-space: nowrap;
  overflow: hidden;
}
.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--text-3);
  flex: none;
}
.dot.ok {
  background: var(--success);
}
.dot.error {
  background: var(--danger);
}
.dot.loading {
  background: var(--warning);
}
.item {
  overflow: hidden;
  text-overflow: ellipsis;
}
.item.sep::before {
  content: '·';
  margin-right: 8px;
  color: var(--text-3);
}
.item.err {
  color: var(--danger);
}
.statusbar .tag {
  height: 16px;
  line-height: 16px;
  font-size: 10.5px;
  padding: 0 5px;
}
</style>
