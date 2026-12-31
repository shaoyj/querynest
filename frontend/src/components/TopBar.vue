<template>
  <header class="topbar">
    <div class="brand" title="折叠/展开侧栏" @click="store.state.sidebarCollapsed = !store.state.sidebarCollapsed">
      <BrandLogo :size="26" class="brand-logo" />
      <span class="brand-name">QueryNest</span>
    </div>
    <div class="divider"></div>
    <div class="picker">
      <el-select
        :model-value="store.state.activeConnId"
        placeholder="选择数据源"
        size="small"
        style="width: 188px"
        filterable
        :disabled="!store.state.connections.length"
        @change="onConnChange"
      >
        <el-option v-for="c in store.state.connections" :key="c.id" :label="c.name" :value="c.id">
          <div class="opt-row">
            <span class="ellipsis">{{ c.name }}</span>
            <span class="opt-tags">
              <span class="tag" :class="store.engineOf(c) === 'redis' ? 'redis' : ''">{{ store.engineOf(c) === 'redis' ? 'Redis' : 'MySQL' }}</span>
              <span class="tag" :class="store.modeClass(c.accessMode)">{{ store.modeLabel(c.accessMode) }}</span>
            </span>
          </div>
        </el-option>
      </el-select>
      <span v-if="conn" class="tag" :class="store.engineOf(conn) === 'redis' ? 'redis' : ''" title="当前数据源类型">
        {{ store.engineOf(conn) === 'redis' ? 'Redis' : 'MySQL' }}
      </span>
      <span v-if="conn" class="tag" :class="store.modeClass(conn.accessMode)" :title="store.modeHint(conn.accessMode, store.engineOf(conn))">
        {{ store.modeLabel(conn.accessMode) }}
      </span>
      <button class="icon-btn" title="编辑当前数据源" :disabled="!conn" @click="store.openConnDialog(conn)">
        <el-icon><Edit /></el-icon>
      </button>
      <button class="icon-btn" title="新建数据源" @click="store.openConnDialog(null)">
        <el-icon><Plus /></el-icon>
      </button>
    </div>
    <div class="divider"></div>
    <div class="picker">
      <el-select
        :model-value="store.state.activeDb"
        :placeholder="isRedis ? '选择逻辑库' : '选择数据库'"
        size="small"
        :style="{ width: isRedis ? '138px' : '178px' }"
        filterable
        :disabled="!conn"
        @change="onDbChange"
      >
        <el-option
          v-for="d in store.state.databases"
          :key="d.name"
          :label="isRedis ? `db${d.name}` : d.name"
          :value="d.name"
        >
          <div class="opt-row">
            <span class="ellipsis">{{ isRedis ? `db${d.name}` : d.name }}</span>
            <span v-if="!isRedis" class="opt-meta">{{ d.charset }}</span>
          </div>
        </el-option>
      </el-select>
      <button class="icon-btn" title="刷新数据库与表结构" :disabled="!conn" @click="refreshAll">
        <el-icon><Refresh /></el-icon>
      </button>
    </div>
    <div class="conn-status" :title="statusTooltip" @click="doPing">
      <span class="dot" :class="statusClass"></span>
      <span class="status-text ellipsis">{{ statusText }}</span>
    </div>
    <div class="spacer"></div>
    <button class="btn primary sm" :disabled="!conn" @click="newTab">
      <el-icon><Key v-if="isRedis" /><EditPen v-else /></el-icon>{{ isRedis ? 'Redis 控制台' : '新建查询' }}
    </button>
    <button
      class="icon-btn"
      :title="store.state.theme === 'dark' ? '切换到浅色主题' : '切换到深色主题'"
      @click="store.toggleTheme()"
    >
      <el-icon><Sunny v-if="store.state.theme === 'dark'" /><Moon v-else /></el-icon>
    </button>
  </header>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Edit, Plus, Refresh, EditPen, Key, Sunny, Moon } from '@element-plus/icons-vue'
import * as store from '@/stores/app'
import BrandLogo from '@/components/BrandLogo.vue'

const conn = computed(() => store.activeConn.value)
const isRedis = computed(() => store.engineOf(conn.value) === 'redis')
const status = computed(() => store.activeStatus.value)

const statusClass = computed(() => {
  const s = status.value.state
  return s === 'ok' ? 'ok' : s === 'error' ? 'error' : s === 'loading' ? 'loading' : 'idle'
})
const statusText = computed(() => {
  const s = status.value
  if (!conn.value) return '未连接'
  if (s.state === 'loading') return '连接中…'
  if (s.state === 'ok') return s.version ? `已连接 · ${s.version}` : '已连接'
  if (s.state === 'error') return '连接失败'
  return '未检测'
})
const statusTooltip = computed(() => status.value.message || '点击检测连接状态')

async function onConnChange(id: string) {
  await store.selectConnection(id)
}

function onDbChange(db: string) {
  store.setActiveDb(db)
}

async function refreshAll() {
  const connId = store.state.activeConnId
  if (!connId) return
  await store.loadDatabases(connId)
  if (store.state.activeDb) await store.refreshObjects(store.state.activeDb, connId)
  if (store.state.dbError) ElMessage.error(store.state.dbError)
  else ElMessage.success('已刷新')
}

async function doPing() {
  if (!conn.value) return
  const res = await store.pingConnection(conn.value.id)
  if (res.ok) ElMessage.success(`${res.message}${res.version ? ' · ' + res.version : ''}`)
  else ElMessage.error(res.message)
}

function newTab() {
  if (!store.state.activeConnId) return
  if (isRedis.value) store.openRedisTab(store.state.activeConnId, store.state.activeDb)
  else store.openSqlTab(store.state.activeConnId, store.state.activeDb)
}
</script>

<style scoped>
.topbar {
  height: var(--topbar-h);
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px 0 12px;
  background: var(--panel);
  border-bottom: 1px solid var(--border);
  position: relative;
  z-index: 10;
}
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
  padding-right: 2px;
}
.brand-logo {
  filter: drop-shadow(0 1px 2px rgba(47, 111, 235, 0.35));
}
.brand-name {
  font-weight: 650;
  font-size: 14px;
  letter-spacing: 0.1px;
}
.divider {
  width: 1px;
  height: 22px;
  background: var(--border);
  flex: none;
}
.picker {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.opt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.opt-meta {
  color: var(--text-3);
  font-size: 11.5px;
}
.opt-tags {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
}
.conn-status {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: 4px;
  padding: 4px 8px;
  border-radius: 5px;
  cursor: pointer;
  min-width: 0;
  max-width: 230px;
  color: var(--text-2);
  font-size: 12px;
}
.conn-status:hover {
  background: var(--panel-3);
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
  background: var(--text-3);
}
.dot.ok {
  background: var(--success);
  box-shadow: 0 0 0 3px var(--success-soft);
}
.dot.error {
  background: var(--danger);
  box-shadow: 0 0 0 3px var(--danger-soft);
}
.dot.loading {
  background: var(--warning);
  animation: pulse 1s infinite ease-in-out;
}
@keyframes pulse {
  0%,
  100% {
    opacity: 0.45;
  }
  50% {
    opacity: 1;
  }
}
.status-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
