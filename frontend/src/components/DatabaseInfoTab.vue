<template>
  <div class="tab-page info-tab">
    <header class="page-head">
      <div class="head-row">
        <span class="page-title"><el-icon><Coin /></el-icon><span class="mono">{{ tab.db }}</span><span class="tag">数据库信息</span></span>
        <span class="spacer"></span>
        <button class="btn sm" :disabled="loading" @click="load"><el-icon><Refresh /></el-icon>刷新</button>
        <button class="btn sm" @click="openSql"><el-icon><EditPen /></el-icon>SQL 工作台</button>
        <template v-if="isAdmin">
          <button class="btn sm" @click="store.openTableDialog(tab.db)"><el-icon><Plus /></el-icon>新建表</button>
          <button class="btn sm danger" @click="dropDb"><el-icon><Delete /></el-icon>删除数据库</button>
        </template>
      </div>
    </header>

    <div v-if="!isAdmin" class="banner accent inline-banner">
      <el-icon><Lock /></el-icon>
      <span>当前数据源为{{ store.modeLabel(mode) }}模式：仅可查看数据库信息，创建 / 删除数据表与数据库需要「管理」模式。</span>
    </div>
    <div v-if="error" class="banner danger inline-banner">
      <el-icon><CircleClose /></el-icon><span class="err-text">{{ error }}</span>
      <button class="link-btn" @click="load">重试</button>
    </div>

    <div class="scroll-body">
      <div v-if="loading && !info" class="loading-block"><span class="spinner"></span>加载数据库信息…</div>
      <template v-if="info">
        <div class="cards">
          <div class="stat-card">
            <div class="stat-label">数据库名</div>
            <div class="stat-value mono">{{ info.name }}</div>
          </div>
          <div class="stat-card">
            <div class="stat-label">字符集</div>
            <div class="stat-value mono">{{ info.charset }}</div>
          </div>
          <div class="stat-card">
            <div class="stat-label">排序规则</div>
            <div class="stat-value mono">{{ info.collation }}</div>
          </div>
          <div class="stat-card">
            <div class="stat-label">数据表 / 视图</div>
            <div class="stat-value">
              <template v-if="tableStats">{{ tableStats.tables }} 张表 · {{ tableStats.views }} 个视图</template>
              <template v-else>—</template>
            </div>
          </div>
        </div>

        <section class="block">
          <div class="block-head">
            <span class="block-title">建库 SQL</span>
            <span class="spacer"></span>
            <button class="btn sm" @click="copyDdl"><el-icon><DocumentCopy /></el-icon>复制</button>
          </div>
          <pre class="ddl-view"><code>{{ ddl }}</code></pre>
        </section>

        <section class="block" v-if="tables.length">
          <div class="block-head">
            <span class="block-title">表与视图 <span class="count">{{ tables.length }}</span></span>
            <span class="spacer"></span>
            <button class="btn sm" @click="refreshTables"><el-icon><Refresh /></el-icon>刷新列表</button>
          </div>
          <div class="tbl">
            <div class="tbl-head">
              <span class="c-name">名称</span>
              <span class="c-kind">类型</span>
              <span class="c-engine">引擎</span>
              <span class="c-rows">行数（估算）</span>
              <span class="c-size">数据大小</span>
              <span class="c-comment">备注</span>
            </div>
            <div v-for="t in tables" :key="t.name" class="tbl-row" @click="openTable(t.name)">
              <span class="c-name mono">
                <el-icon class="t-icon"><View v-if="t.type === 'VIEW'" /><Grid v-else /></el-icon>
                <span class="ellipsis">{{ t.name }}</span>
              </span>
              <span class="c-kind">{{ t.type === 'VIEW' ? '视图' : '数据表' }}</span>
              <span class="c-engine">{{ t.engine || '—' }}</span>
              <span class="c-rows">{{ t.type === 'VIEW' ? '—' : t.rows }}</span>
              <span class="c-size">{{ t.type === 'VIEW' ? '—' : formatBytes(t.dataSize + t.indexSize) }}</span>
              <span class="c-comment ellipsis" :title="t.comment">{{ t.comment }}</span>
            </div>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { CircleClose, Coin, Delete, DocumentCopy, EditPen, Grid, Lock, Plus, Refresh, View } from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import { copyText, formatBytes } from '@/utils/format'
import type { Database, Table, Tab } from '@/types'

const props = defineProps<{ tab: Tab }>()
const connId = computed(() => props.tab.connId)
const db = computed(() => props.tab.db)
const mode = computed(() => store.connMode(connId.value))
const isAdmin = computed(() => mode.value === 'admin')

const info = ref<Database | null>(null)
const ddl = ref('')
const tables = ref<Table[]>([])
const loading = ref(false)
const error = ref('')

const tableStats = computed(() => {
  if (!tables.value.length) return null
  const views = tables.value.filter((t) => t.type === 'VIEW').length
  return { tables: tables.value.length - views, views }
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api.databaseInfo(connId.value, db.value)
    info.value = res.info
    ddl.value = res.ddl
    const obj = await api.listObjects(connId.value, db.value)
    tables.value = obj.tables
    store.state.objects[store.objKey(connId.value, db.value)] = obj.tables
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

async function refreshTables() {
  try {
    await store.refreshObjects(db.value, connId.value)
    tables.value = store.state.objects[store.objKey(connId.value, db.value)] || []
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function openTable(name: string) {
  store.openDataTab(connId.value, db.value, name)
}
function openSql() {
  store.openSqlTab(connId.value, db.value, `-- ${db.value}\nSHOW TABLES;`)
}
async function copyDdl() {
  if (await copyText(ddl.value)) ElMessage.success('建库 SQL 已复制')
}

async function dropDb() {
  try {
    const { value } = await ElMessageBox.prompt(
      `此操作将永久删除数据库 "${db.value}" 及其中的所有表，无法恢复。请输入数据库名以确认：`,
      '删除数据库',
      {
        confirmButtonText: '永久删除',
        cancelButtonText: '取消',
        type: 'warning',
        inputPlaceholder: db.value,
        inputValidator: (v: string) => (v === db.value ? true : '数据库名不一致'),
      },
    )
    if (value !== db.value) return
    await api.dropDatabase(connId.value, db.value)
    store.closeTabsForDb(connId.value, db.value)
    delete store.state.objects[store.objKey(connId.value, db.value)]
    if (store.state.activeDb === db.value) store.state.activeDb = ''
    await store.loadDatabases(connId.value)
    ElMessage.success(`数据库 ${db.value} 已删除`)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

onMounted(load)
</script>

<style scoped>
.tab-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--panel);
}
.page-head {
  flex: none;
  padding: 8px 10px 8px 12px;
  border-bottom: 1px solid var(--border);
}
.head-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.page-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 650;
  font-size: 13.5px;
}
.page-title .el-icon {
  color: var(--accent);
  font-size: 15px;
}
.inline-banner {
  flex: none;
  margin: 8px 10px 0;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
  min-width: 0;
}
.link-btn {
  border: none;
  background: transparent;
  color: var(--accent);
  cursor: pointer;
  font-size: 11.5px;
}
.scroll-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.loading-block {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 40px;
  color: var(--text-2);
}
.spinner {
  width: 14px;
  height: 14px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 10px;
}
.stat-card {
  padding: 12px 14px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
}
.stat-label {
  font-size: 11.5px;
  color: var(--text-3);
  margin-bottom: 4px;
}
.stat-value {
  font-size: 14px;
  font-weight: 600;
  word-break: break-all;
}
.block {
  border: 1px solid var(--border);
  border-radius: 8px;
  overflow: hidden;
}
.block-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 8px 7px 12px;
  background: var(--panel-2);
  border-bottom: 1px solid var(--border);
}
.block-title {
  font-size: 12.5px;
  font-weight: 650;
}
.count {
  font-size: 11px;
  font-weight: 500;
  color: var(--text-3);
  background: var(--panel-3);
  border-radius: 8px;
  padding: 0 6px;
  line-height: 16px;
  margin-left: 4px;
}
.ddl-view {
  margin: 0;
  padding: 12px 14px;
  max-height: 320px;
  overflow: auto;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
}
.tbl {
  overflow-x: auto;
  font-size: 12.5px;
}
.tbl-head,
.tbl-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  min-height: 32px;
  border-bottom: 1px solid var(--border);
}
.tbl-head {
  min-height: 28px;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 600;
}
.tbl-row {
  cursor: pointer;
}
.tbl-row:hover {
  background: var(--panel-2);
}
.tbl-row:last-child {
  border-bottom: none;
}
.c-name {
  flex: 1.4;
  min-width: 140px;
  display: flex;
  align-items: center;
  gap: 5px;
  overflow: hidden;
}
.t-icon {
  color: var(--text-3);
  flex: none;
}
.c-kind {
  width: 64px;
  flex: none;
  color: var(--text-2);
}
.c-engine {
  width: 72px;
  flex: none;
  color: var(--text-3);
}
.c-rows {
  width: 90px;
  flex: none;
  color: var(--text-2);
  font-variant-numeric: tabular-nums;
}
.c-size {
  width: 90px;
  flex: none;
  color: var(--text-2);
}
.c-comment {
  flex: 1;
  min-width: 0;
  color: var(--text-3);
}
</style>
