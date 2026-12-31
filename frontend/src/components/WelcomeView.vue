<template>
  <div class="welcome">
    <div class="hero">
      <BrandLogo :size="52" class="logo-big" />
      <div>
        <h1>QueryNest</h1>
        <p>轻量级本地数据库管理工具 · MySQL / MariaDB · Redis</p>
      </div>
    </div>

    <div class="actions">
      <button class="action-card primary" :disabled="!conn" @click="newTab">
        <el-icon><Key v-if="isRedis" /><EditPen v-else /></el-icon>
        <div class="ac-main">
          <div class="ac-title">{{ isRedis ? '打开 Redis 控制台' : '新建 SQL 查询' }}</div>
          <div class="ac-desc">
            {{ isRedis ? 'REPL 风格命令台，结果按类型结构化展示，支持快捷命令与历史' : '在 SQL 工作台编写与执行 SQL，支持常用语句模板、格式化、历史与收藏' }}
          </div>
        </div>
      </button>
      <button class="action-card" @click="store.openConnDialog(null)">
        <el-icon><Connection /></el-icon>
        <div class="ac-main">
          <div class="ac-title">新建数据源</div>
          <div class="ac-desc">添加 MySQL / MariaDB 或 Redis 连接，支持只读、普通、管理三种权限模式</div>
        </div>
      </button>
      <button v-if="conn && !isRedis" class="action-card" :disabled="!store.state.activeDb" @click="openInfo">
        <el-icon><Coin /></el-icon>
        <div class="ac-main">
          <div class="ac-title">当前数据库信息</div>
          <div class="ac-desc">{{ store.state.activeDb ? `查看 ${store.state.activeDb} 的字符集、排序规则与建库 SQL` : '先在顶部选择一个数据库' }}</div>
        </div>
      </button>
    </div>

    <div v-if="conn && !isRedis && store.state.databases.length" class="recent">
      <div class="recent-title">快速打开当前数据库的表</div>
      <div class="recent-list">
        <button v-for="t in quickTables" :key="t.name" class="table-chip" @click="openTable(t.name)">
          <el-icon><View v-if="t.type === 'VIEW'" /><Grid v-else /></el-icon>
          <span class="ellipsis">{{ t.name }}</span>
        </button>
        <span v-if="!quickTables.length" class="dim">当前数据库没有表，或尚未展开加载</span>
      </div>
    </div>

    <div class="tips">
      <template v-if="isRedis">
        <div class="tip"><kbd>Enter</kbd> 执行命令</div>
        <div class="tip"><kbd>↑ / ↓</kbd> 浏览命令历史</div>
        <div class="tip">左侧「键空间」可按模式浏览键，点击键进入分类型查看与编辑</div>
      </template>
      <template v-else>
        <div class="tip"><kbd>Ctrl/⌘ + Enter</kbd> 执行 SQL</div>
        <div class="tip"><kbd>Ctrl/⌘ + Shift + Enter</kbd> 执行选中 SQL</div>
        <div class="tip"><kbd>Ctrl/⌘ + C</kbd> 复制选中的单元格</div>
      </template>
      <div class="tip">所有数据库密码仅保存在本机（{{ keyring ? '系统凭据库' : '本地加密文件' }}），不会返回前端或写入日志</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { EditPen, Connection, Coin, Grid, Key, View } from '@element-plus/icons-vue'
import * as store from '@/stores/app'
import BrandLogo from '@/components/BrandLogo.vue'
import { api } from '@/api'

const conn = computed(() => store.activeConn.value)
const isRedis = computed(() => store.engineOf(conn.value) === 'redis')
const keyring = ref(false)
api.meta().then((m) => (keyring.value = m.keyring)).catch(() => undefined)

const quickTables = computed(() => {
  const list = store.state.objects[store.objKey(store.state.activeConnId, store.state.activeDb)] || []
  return list.slice(0, 14)
})

function newTab() {
  if (!store.state.activeConnId) return
  if (isRedis.value) store.openRedisTab(store.state.activeConnId, store.state.activeDb)
  else store.openSqlTab(store.state.activeConnId, store.state.activeDb)
}
function openInfo() {
  store.openDatabaseTab(store.state.activeConnId, store.state.activeDb)
}
function openTable(name: string) {
  store.openDataTab(store.state.activeConnId, store.state.activeDb, name)
}
</script>

<style scoped>
.welcome {
  height: 100%;
  overflow: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 56px 24px 32px;
  gap: 28px;
  background: var(--panel);
}
.hero {
  display: flex;
  align-items: center;
  gap: 16px;
}
.logo-big {
  filter: drop-shadow(0 6px 14px rgba(47, 111, 235, 0.32));
}
.hero h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.3px;
}
.hero p {
  margin: 2px 0 0;
  color: var(--text-2);
  font-size: 13px;
}
.actions {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 250px));
  gap: 12px;
  width: 100%;
  max-width: 800px;
}
.action-card {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px;
  text-align: left;
  background: var(--panel-2);
  border: 1px solid var(--border);
  border-radius: 10px;
  cursor: pointer;
  color: var(--text);
  transition: border-color 0.12s, box-shadow 0.12s, transform 0.12s;
}
.action-card:hover:not(:disabled) {
  border-color: var(--accent-border);
  box-shadow: var(--shadow-md);
  transform: translateY(-1px);
}
.action-card:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.action-card > .el-icon {
  font-size: 20px;
  color: var(--accent);
  margin-top: 2px;
  flex: none;
}
.action-card.primary {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}
.ac-title {
  font-weight: 600;
  font-size: 13.5px;
}
.ac-desc {
  margin-top: 3px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-2);
}
.recent {
  width: 100%;
  max-width: 800px;
}
.recent-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-2);
  margin-bottom: 8px;
}
.recent-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  font-size: 12.5px;
}
.table-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  max-width: 190px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
  color: var(--text);
  cursor: pointer;
  font-size: 12.5px;
}
.table-chip:hover {
  border-color: var(--accent-border);
  color: var(--accent);
  background: var(--accent-soft);
}
.table-chip .el-icon {
  font-size: 13px;
  color: var(--text-3);
  flex: none;
}
.tips {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 10px 20px;
  max-width: 800px;
  color: var(--text-3);
  font-size: 12px;
}
.tip {
  display: flex;
  align-items: center;
  gap: 6px;
}
kbd {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--panel-3);
  border: 1px solid var(--border);
  color: var(--text-2);
}
</style>
