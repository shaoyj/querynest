<template>
  <div class="tab-page structure-tab">
    <header class="page-head">
      <div class="head-row">
        <span class="page-title">
          <el-icon><Setting /></el-icon>
          <span class="mono">{{ tab.table }}</span>
        </span>
        <span v-if="structure" class="head-meta ellipsis">
          {{ structure.engine || '表' }}
          <template v-if="structure.collation"> · {{ structure.collation }}</template>
          <template v-if="structure.comment"> · {{ structure.comment }}</template>
        </span>
        <span class="spacer"></span>
        <template v-if="view !== 'data'">
          <button class="btn sm" :disabled="loading" title="刷新表结构" @click="load">
            <el-icon><Refresh /></el-icon>刷新
          </button>
          <template v-if="view !== 'ddl'">
            <button class="btn sm" :disabled="!isAdmin" :title="isAdmin ? '修改表备注' : '需要「管理」模式'" @click="editComment">
              <el-icon><ChatLineSquare /></el-icon>备注
            </button>
            <button class="btn sm" :disabled="!isAdmin" :title="isAdmin ? '重命名表' : '需要「管理」模式'" @click="renameTable">
              <el-icon><EditPen /></el-icon>重命名
            </button>
            <button class="btn sm danger" :disabled="!isAdmin" :title="isAdmin ? '删除表' : '需要「管理」模式'" @click="dropTable">
              <el-icon><Delete /></el-icon>删除表
            </button>
          </template>
        </template>
      </div>
      <nav class="view-tabs" role="tablist">
        <button class="view-tab" :class="{ active: view === 'fields' }" role="tab" @click="view = 'fields'">
          字段<span v-if="structure" class="count">{{ structure.columns.length }}</span>
        </button>
        <button class="view-tab" :class="{ active: view === 'indexes' }" role="tab" @click="view = 'indexes'">
          索引<span v-if="structure" class="count">{{ structure.indexes.length }}</span>
        </button>
        <button class="view-tab" :class="{ active: view === 'data' }" role="tab" @click="view = 'data'">数据</button>
        <button class="view-tab" :class="{ active: view === 'ddl' }" role="tab" @click="view = 'ddl'">建表 SQL</button>
      </nav>
    </header>

    <div v-if="view !== 'data' && !isAdmin && !error" class="banner accent inline-banner">
      <el-icon><Lock /></el-icon>
      <span>当前数据源为{{ store.modeLabel(mode) }}模式：仅可查看表结构，编辑字段 / 索引 / 备注需要「管理」模式（服务端同样会拒绝）。</span>
      <button class="link-btn" @click="switchToAdmin">切换到管理模式…</button>
    </div>
    <div v-if="view !== 'data' && error" class="banner danger inline-banner">
      <el-icon><CircleClose /></el-icon>
      <span class="err-text">{{ error }}</span>
      <button class="link-btn" @click="load">重试</button>
    </div>

    <div v-if="view !== 'data' && loading && !structure" class="loading-block"><span class="spinner"></span>加载表结构…</div>

    <template v-if="structure">
      <!-- 字段 -->
      <div v-if="view === 'fields'" class="pane-fill">
        <section class="block fill">
          <div class="block-head">
            <span class="block-title">字段 <span class="count">{{ structure.columns.length }}</span></span>
            <span class="spacer"></span>
            <button class="btn sm primary" :disabled="!isAdmin" :title="isAdmin ? '新增字段' : '需要「管理」模式'" @click="addField">
              <el-icon><Plus /></el-icon>新增字段
            </button>
          </div>
          <div class="tbl">
            <div class="tbl-head cols">
              <span class="c-idx">#</span>
              <span class="c-name">字段名</span>
              <span class="c-type">类型</span>
              <span class="c-null">允许 NULL</span>
              <span class="c-def">默认值</span>
              <span class="c-extra">自增</span>
              <span class="c-comment">备注</span>
              <span class="c-op">操作</span>
            </div>
            <div v-for="c in structure.columns" :key="c.name" class="tbl-row cols">
              <span class="c-idx">{{ c.position }}</span>
              <span class="c-name mono">
                <span class="ellipsis" :title="c.name">{{ c.name }}</span>
                <span v-if="structure.primaryKey.includes(c.name)" class="tag accent">主键</span>
                <span v-if="c.generated" class="tag">生成列</span>
              </span>
              <span class="c-type mono ellipsis" :title="c.type">{{ c.type }}</span>
              <span class="c-null">{{ c.nullable ? 'YES' : 'NO' }}</span>
              <span class="c-def mono ellipsis" :title="defaultText(c)">{{ defaultText(c) }}</span>
              <span class="c-extra">{{ c.autoIncrement ? '是' : '' }}</span>
              <span class="c-comment ellipsis" :title="c.comment">{{ c.comment }}</span>
              <span class="c-op">
                <button class="icon-btn sm" :disabled="!isAdmin" :title="isAdmin ? '编辑字段' : '需要「管理」模式'" @click="editField(c)">
                  <el-icon><Edit /></el-icon>
                </button>
                <button class="icon-btn sm" :disabled="!isAdmin" :title="isAdmin ? '删除字段' : '需要「管理」模式'" @click="dropField(c)">
                  <el-icon><Delete /></el-icon>
                </button>
              </span>
            </div>
          </div>
        </section>
      </div>

      <!-- 索引 -->
      <div v-else-if="view === 'indexes'" class="pane-fill">
        <section class="block fill">
          <div class="block-head">
            <span class="block-title">索引 <span class="count">{{ structure.indexes.length }}</span></span>
            <span class="spacer"></span>
            <button class="btn sm primary" :disabled="!isAdmin || !structure.columns.length" :title="isAdmin ? '新建索引' : '需要「管理」模式'" @click="indexDialog = true">
              <el-icon><Plus /></el-icon>新建索引
            </button>
          </div>
          <div class="tbl">
            <div class="tbl-head idx-cols">
              <span class="c-name">索引名</span>
              <span class="c-kind">类型</span>
              <span class="c-engine">存储</span>
              <span class="c-cols">索引列</span>
              <span class="c-op">操作</span>
            </div>
            <div v-for="ix in structure.indexes" :key="ix.name" class="tbl-row idx-cols">
              <span class="c-name mono ellipsis">
                {{ ix.name }}
                <span v-if="ix.name === 'PRIMARY'" class="tag accent">主键</span>
              </span>
              <span class="c-kind">{{ ix.name === 'PRIMARY' ? 'PRIMARY' : ix.unique ? '唯一' : '普通' }}</span>
              <span class="c-engine">{{ ix.type }}</span>
              <span class="c-cols mono ellipsis" :title="indexColsText(ix)">
                {{ indexColsText(ix) }}
              </span>
              <span class="c-op">
                <button class="icon-btn sm" :disabled="!isAdmin" :title="isAdmin ? '删除索引' : '需要「管理」模式'" @click="dropIndex(ix)">
                  <el-icon><Delete /></el-icon>
                </button>
              </span>
            </div>
            <div v-if="!structure.indexes.length" class="tbl-empty">该表没有定义索引</div>
          </div>
        </section>
      </div>

      <!-- 数据 -->
      <div v-else-if="view === 'data'" class="pane-data">
        <KeepAlive>
          <DataTab v-if="view === 'data'" :tab="tab" embedded />
        </KeepAlive>
      </div>

      <!-- 表信息 / 建表 SQL -->
      <div v-else-if="view === 'ddl'" class="pane-scroll">
        <div class="meta-grid">
          <div class="meta-item">
            <span class="meta-label">引擎</span>
            <span class="meta-value">{{ structure.engine || '—' }}</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">排序规则</span>
            <span class="meta-value mono">{{ structure.collation || '—' }}</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">主键</span>
            <span class="meta-value mono">{{ structure.primaryKey.join(', ') || '无' }}</span>
          </div>
          <div class="meta-item span2">
            <span class="meta-label">表备注</span>
            <span class="meta-value">{{ structure.comment || '（无）' }}</span>
            <button class="link-btn" :disabled="!isAdmin" :title="isAdmin ? '修改表备注' : '需要「管理」模式'" @click="editComment">编辑</button>
          </div>
        </div>
        <section class="block fill">
          <div class="block-head">
            <span class="block-title">建表 SQL</span>
            <span class="spacer"></span>
            <button class="btn sm" @click="copyDdl"><el-icon><DocumentCopy /></el-icon>复制</button>
          </div>
          <pre class="ddl-view"><code><span v-for="(t, i) in ddlTokens" :key="i" :class="t.cls">{{ t.text }}</span></code></pre>
        </section>
      </div>
    </template>

    <FieldDialog
      v-model="fieldDialog.visible"
      :editing="fieldDialog.editing"
      :original="fieldDialog.original"
      :existing-names="structure?.columns.map((c) => c.name) || []"
      :show-position="true"
      @submit="onFieldSubmit"
    />
    <IndexDialog
      v-model="indexDialog"
      :columns="structure?.columns || []"
      :existing-indexes="structure?.indexes.map((i) => i.name) || []"
      @submit="onIndexSubmit"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ChatLineSquare, CircleClose, Delete, DocumentCopy, Edit, EditPen, Lock, Plus, Refresh, Setting,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import DataTab from './DataTab.vue'
import FieldDialog from './FieldDialog.vue'
import IndexDialog from './IndexDialog.vue'
import { copyText } from '@/utils/format'
import { tokenizeSql } from '@/utils/quickSql'
import type { AlterOp, Column, ColumnDef, Index, IndexDef, Tab, TableStructure } from '@/types'

const props = defineProps<{ tab: Tab }>()
const connId = computed(() => props.tab.connId)
const db = computed(() => props.tab.db)
const table = computed(() => props.tab.table || '')
const mode = computed(() => store.connMode(connId.value))
const isAdmin = computed(() => mode.value === 'admin')

type View = 'fields' | 'indexes' | 'data' | 'ddl'
const view = ref<View>('fields')

const structure = ref<TableStructure | null>(null)
const loading = ref(false)
const error = ref('')
const ddlTokens = computed(() => tokenizeSql(structure.value?.ddl || ''))

const fieldDialog = reactive({ visible: false, editing: false, original: null as Column | null })
const indexDialog = ref(false)

function defaultText(c: Column): string {
  if (c.default === null) return c.nullable ? 'NULL' : '—'
  if (c.default === '') return "''"
  return c.default
}

function indexColsText(ix: Index): string {
  return ix.columns.map((c) => c.name + (c.length ? `(${c.length})` : '') + (c.desc ? ' DESC' : '')).join(', ')
}

function switchToAdmin() {
  const conn = store.state.connections.find((c) => c.id === connId.value)
  if (conn) store.openConnDialog(conn)
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    structure.value = await api.structure(connId.value, db.value, table.value)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

async function runAlter(title: string, ops: AlterOp[], successMsg: string, confirmText = '执行') {
  try {
    const preview = await api.alterTable(connId.value, db.value, table.value, ops, true)
    store.openDdlPreview(title, preview.sql, async () => {
      await api.alterTable(connId.value, db.value, table.value, ops, false)
      const renamed = ops.find((o) => o.action === 'rename_table')
      if (renamed && renamed.newName) {
        applyRename(renamed.newName)
      } else {
        store.touchTable(connId.value, db.value, table.value)
      }
      await store.refreshObjects(db.value, connId.value)
      await load()
      ElMessage.success(successMsg)
    }, confirmText)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function applyRename(newName: string) {
  const old = table.value
  const t = store.state.tabs.find((x) => x.key === props.tab.key)
  if (t) {
    t.table = newName
    t.title = newName
  }
  // 旧表名的数据标签失效，关闭它们（不影响当前结构标签）
  store.state.tabs = store.state.tabs.filter((x) => !(x.type === 'data' && x.connId === connId.value && x.db === db.value && x.table === old))
  if (!store.state.tabs.some((x) => x.key === store.state.activeTabKey)) {
    store.state.activeTabKey = store.state.tabs.length ? store.state.tabs[store.state.tabs.length - 1].key : ''
  }
  // props.tab 是响应式对象引用，table 为 computed 会自动更新
}

function addField() {
  fieldDialog.editing = false
  fieldDialog.original = null
  fieldDialog.visible = true
}

function editField(c: Column) {
  fieldDialog.editing = true
  fieldDialog.original = c
  fieldDialog.visible = true
}

function onFieldSubmit(def: ColumnDef, originalName?: string) {
  if (fieldDialog.editing && originalName) {
    runAlter(`修改字段 · ${originalName}`, [{ action: 'modify_column', originalName, column: def }], `字段 ${def.name} 已更新`)
  } else {
    runAlter(`新增字段 · ${def.name}`, [{ action: 'add_column', column: def }], `字段 ${def.name} 已添加`)
  }
}

function dropField(c: Column) {
  ElMessageBox.confirm(
    `确定删除字段 "${c.name}"（${c.type}）吗？该字段内的所有数据将被永久删除，无法恢复。`,
    '删除字段',
    { confirmButtonText: '删除字段', cancelButtonText: '取消', type: 'warning' },
  )
    .then(() => runAlter(`删除字段 · ${c.name}`, [{ action: 'drop_column', name: c.name }], `字段 ${c.name} 已删除`, '删除字段'))
    .catch(() => undefined)
}

function onIndexSubmit(def: IndexDef) {
  const title = def.primary ? '添加主键' : `创建索引 · ${def.name}`
  runAlter(title, [{ action: 'add_index', index: def }], def.primary ? '主键已设置' : `索引 ${def.name} 已创建`)
}

function dropIndex(ix: Index) {
  const isPk = ix.name === 'PRIMARY'
  ElMessageBox.confirm(
    isPk
      ? '确定删除主键吗？没有主键后，数据表格的修改与删除将按整行字段匹配。'
      : `确定删除索引 "${ix.name}"（${indexColsText(ix)}）吗？`,
    isPk ? '删除主键' : '删除索引',
    { confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning' },
  )
    .then(() => runAlter(isPk ? '删除主键' : `删除索引 · ${ix.name}`, [{ action: 'drop_index', name: ix.name }], isPk ? '主键已删除' : `索引 ${ix.name} 已删除`, '删除'))
    .catch(() => undefined)
}

async function renameTable() {
  try {
    const { value } = await ElMessageBox.prompt(`将表 "${table.value}" 重命名为：`, '重命名表', {
      confirmButtonText: '重命名',
      cancelButtonText: '取消',
      inputValue: table.value,
      inputValidator: (v: string) => {
        const s = (v || '').trim()
        if (!s) return '表名不能为空'
        if (s === table.value) return '新表名与原表名相同'
        if (/[./\\]/.test(s) || s.length > 64) return '表名格式无效'
        return true
      },
    })
    const name = value.trim()
    await runAlter(`重命名表 · ${table.value} → ${name}`, [{ action: 'rename_table', newName: name }], `表已重命名为 ${name}`)
  } catch {
    /* 取消 */
  }
}

async function editComment() {
  try {
    const { value } = await ElMessageBox.prompt('输入新的表备注：', '修改表备注', {
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValue: structure.value?.comment || '',
    })
    await runAlter('修改表备注', [{ action: 'comment', comment: value || '' }], '表备注已更新')
  } catch {
    /* 取消 */
  }
}

async function dropTable() {
  try {
    const { value } = await ElMessageBox.prompt(
      `此操作将永久删除表 "${db.value}.${table.value}" 及其全部数据，无法恢复。请输入表名以确认：`,
      '删除数据表',
      {
        confirmButtonText: '永久删除',
        cancelButtonText: '取消',
        type: 'warning',
        inputPlaceholder: table.value,
        inputValidator: (v: string) => (v === table.value ? true : '表名不一致'),
      },
    )
    if (value !== table.value) return
    await api.dropTable(connId.value, db.value, table.value)
    store.closeTabsForTable(connId.value, db.value, table.value)
    await store.refreshObjects(db.value, connId.value)
    store.touchTable(connId.value, db.value, table.value)
    ElMessage.success(`数据表 ${table.value} 已删除`)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function copyDdl() {
  if (!structure.value) return
  if (await copyText(structure.value.ddl)) ElMessage.success('建表 SQL 已复制')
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
  display: flex;
  flex-direction: column;
  padding: 8px 10px 0 12px;
  border-bottom: 1px solid var(--border);
}
.head-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding-bottom: 6px;
}
.page-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 650;
  font-size: 13.5px;
  flex: none;
}
.page-title .el-icon {
  color: var(--accent);
  font-size: 15px;
}
.head-meta {
  font-size: 12px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.view-tabs {
  display: flex;
  align-items: flex-end;
  gap: 2px;
}
.view-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  border: none;
  background: transparent;
  color: var(--text-2);
  font-size: 12.5px;
  padding: 6px 10px 7px;
  border-bottom: 2px solid transparent;
  margin-bottom: -1px;
  cursor: pointer;
  white-space: nowrap;
}
.view-tab:hover {
  color: var(--text);
  background: var(--panel-2);
}
.view-tab.active {
  color: var(--accent);
  border-bottom-color: var(--accent);
  font-weight: 650;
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
  padding: 0;
  white-space: nowrap;
}
.link-btn:disabled {
  color: var(--text-3);
  cursor: not-allowed;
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
.pane-fill,
.pane-data {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 12px;
}
.pane-data {
  padding: 0;
}
.pane-data > :deep(*) {
  flex: 1;
  min-height: 0;
}
.pane-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.block {
  border: 1px solid var(--border);
  border-radius: 8px;
  overflow: hidden;
  background: var(--panel);
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.block.fill {
  flex: 1;
}
.block-head {
  flex: none;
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
.tbl {
  flex: 1;
  min-height: 0;
  overflow: auto;
  font-size: 12.5px;
}
.tbl-head,
.tbl-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px 0 12px;
  min-height: 34px;
  border-bottom: 1px solid var(--border);
}
.tbl-head {
  min-height: 30px;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 600;
  background: var(--panel);
  position: sticky;
  top: 0;
  z-index: 1;
}
.tbl-row:last-child {
  border-bottom: none;
}
.tbl-row:hover {
  background: var(--panel-2);
}
.tbl-empty {
  padding: 14px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}
.c-idx {
  width: 28px;
  flex: none;
  color: var(--text-3);
  text-align: right;
  font-variant-numeric: tabular-nums;
}
.c-name {
  flex: 1.3;
  min-width: 120px;
  display: flex;
  align-items: center;
  gap: 5px;
  overflow: hidden;
}
.c-type {
  flex: 1.1;
  min-width: 0;
  color: var(--text-2);
}
.c-null {
  width: 62px;
  flex: none;
  color: var(--text-2);
}
.c-def {
  flex: 1;
  min-width: 0;
  color: var(--text-2);
}
.c-extra {
  width: 42px;
  flex: none;
  color: var(--text-2);
}
.c-comment {
  flex: 1.1;
  min-width: 0;
  color: var(--text-3);
}
.c-op {
  width: 56px;
  flex: none;
  display: flex;
  justify-content: flex-end;
  gap: 2px;
}
.c-kind {
  width: 70px;
  flex: none;
  color: var(--text-2);
}
.c-engine {
  width: 64px;
  flex: none;
  color: var(--text-3);
}
.c-cols {
  flex: 1;
  min-width: 0;
  color: var(--text-2);
}
.icon-btn.sm {
  width: 22px;
  height: 22px;
}
.icon-btn.sm .el-icon {
  font-size: 13px;
}
.meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 1px;
  background: var(--border);
  border: 1px solid var(--border);
  border-radius: 8px;
  overflow: hidden;
}
.meta-item {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 9px 12px;
  background: var(--panel);
  min-width: 0;
}
.meta-item.span2 {
  grid-column: span 2;
}
.meta-label {
  flex: none;
  color: var(--text-3);
  font-size: 11.5px;
  width: 56px;
}
.meta-value {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  color: var(--text);
  word-break: break-word;
}
.ddl-view {
  --sq-k: #2f6feb;
  --sq-i: #0e8a6a;
  --sq-s: #b45309;
  --sq-n: #7c3aed;
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 12px 14px;
  overflow: auto;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.65;
  background: var(--panel-2);
  color: var(--text);
  white-space: pre;
  tab-size: 2;
}
.ddl-view .sq-k {
  color: var(--sq-k);
  font-weight: 600;
}
.ddl-view .sq-i {
  color: var(--sq-i);
}
.ddl-view .sq-s {
  color: var(--sq-s);
}
.ddl-view .sq-n {
  color: var(--sq-n);
}
.ddl-view .sq-c {
  color: var(--text-3);
  font-style: italic;
}
html.dark .ddl-view {
  --sq-k: #7aa7ff;
  --sq-i: #4cc9a0;
  --sq-s: #f0a63a;
  --sq-n: #b794ff;
}
@media (max-width: 720px) {
  .meta-item.span2 {
    grid-column: auto;
  }
}
</style>
