<template>
  <div class="tab-page data-tab">
    <header class="page-head">
      <div v-if="!embedded" class="head-row">
        <span class="page-title">
          <el-icon><Grid /></el-icon>
          <span class="mono">{{ tab.table }}</span>
        </span>
        <span v-if="structure" class="head-meta ellipsis">
          {{ structure.columns.length }} 个字段
          <template v-if="structure.engine"> · {{ structure.engine }}</template>
          <template v-if="structure.comment"> · {{ structure.comment }}</template>
        </span>
        <span class="spacer"></span>
        <button class="btn sm" title="刷新数据与表结构" :disabled="loading" @click="reloadAll">
          <el-icon><Refresh /></el-icon>刷新
        </button>
        <button class="btn sm" title="查看表结构" @click="openStructure">
          <el-icon><Setting /></el-icon>结构
        </button>
      </div>
      <div class="tool-row">
        <div class="tool-group">
          <button class="btn sm primary" :disabled="!writable || !fields.length" title="新增记录" @click="openInsert">
            <el-icon><Plus /></el-icon>新增记录
          </button>
          <button class="btn sm" :disabled="!writable || !canCopy" title="复制选中的记录（排除自增主键）" @click="duplicateRow">
            <el-icon><CopyDocument /></el-icon>复制记录
          </button>
          <button
            class="btn sm danger"
            :disabled="!writable || !selected.length"
            title="删除选中的记录"
            @click="deleteSelected"
          >
            <el-icon><Delete /></el-icon>删除{{ selected.length ? ` (${selected.length})` : '' }}
          </button>
          <span class="tool-sep"></span>
          <button class="btn sm" :disabled="!activeCell" title="复制当前选中的单元格（Ctrl/⌘+C）" @click="copyActiveCell">
            <el-icon><DocumentCopy /></el-icon>复制单元格
          </button>
          <button class="btn sm" :disabled="!rowCount" title="双击行可查看/编辑记录" @click="openActiveRow">
            <el-icon><View /></el-icon>{{ writable ? '编辑记录' : '查看详情' }}
          </button>
        </div>
        <span class="spacer"></span>
        <div class="tool-group">
          <button v-if="embedded" class="btn sm" title="刷新数据" :disabled="loading" @click="reloadAll">
            <el-icon><Refresh /></el-icon>刷新
          </button>
          <div class="search-inline">
            <el-icon><Search /></el-icon>
            <input
              v-model="searchInput"
              placeholder="搜索字符字段…"
              spellcheck="false"
              @input="onSearchInput"
              @keyup.enter="applySearchNow"
            />
            <button v-if="searchInput" class="clear-btn" title="清除搜索" @click="clearSearch">×</button>
          </div>
          <button
            class="btn sm"
            :class="{ 'has-filter': filters.length || filterPanelOpen }"
            title="展开 / 收起筛选条件面板"
            @click="toggleFilterPanel"
          >
            <el-icon><Filter /></el-icon>筛选{{ filters.length ? ` (${filters.length})` : '' }}
          </button>
          <button class="btn sm" :disabled="!writable || importDialog.importing" title="从本地 CSV 文件导入数据到当前表（需要普通及以上模式）" @click="openImport">
            <el-icon><Upload /></el-icon>{{ importDialog.importing ? '导入中…' : '导入 CSV' }}
          </button>
          <button class="btn sm" :disabled="exporting || !fields.length" title="按当前筛选/排序导出全部匹配数据" @click="exportCsv">
            <el-icon><Download /></el-icon>{{ exporting ? '导出中…' : '导出 CSV' }}
          </button>
          <button class="btn sm" title="查看当前分页查询对应的 SQL" @click="showSqlPreview">
            <el-icon><Document /></el-icon>SQL
          </button>
        </div>
      </div>
      <div v-if="filterPanelOpen" class="filter-bar">
        <div v-if="!draftFilters.length" class="filter-empty">
          还没有筛选条件，<button class="link-btn" @click="addDraftFilter">添加条件</button>
        </div>
        <div v-for="(f, i) in draftFilters" :key="f.id" class="f-row" :class="{ off: !f.enabled }">
          <input v-model="f.enabled" type="checkbox" class="f-check" :title="f.enabled ? '停用该条件' : '启用该条件'" />
          <el-select v-model="f.column" size="small" filterable placeholder="字段" class="f-col" :disabled="!f.enabled">
            <el-option v-for="c in filterColumns" :key="c.name" :label="c.name" :value="c.name" />
          </el-select>
          <el-select v-model="f.op" size="small" class="f-op" :disabled="!f.enabled">
            <el-option v-for="o in OPS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
          <template v-if="f.op !== 'is null' && f.op !== 'is not null'">
            <el-input
              v-model="f.value"
              size="small"
              :placeholder="filterValuePlaceholder(f.op)"
              class="f-val"
              :disabled="!f.enabled"
              @keyup.enter="applyFilters"
            />
            <el-input
              v-if="f.op === 'between'"
              v-model="f.value2"
              size="small"
              placeholder="上限"
              class="f-val f-val2"
              :disabled="!f.enabled"
              @keyup.enter="applyFilters"
            />
          </template>
          <span class="spacer"></span>
          <button class="icon-btn sm" title="在下方新增条件" @click="insertDraftFilter(i + 1)">
            <el-icon><Plus /></el-icon>
          </button>
          <button class="icon-btn sm" title="删除该条件" @click="removeDraftFilter(i)">
            <el-icon><Minus /></el-icon>
          </button>
        </div>
        <div class="filter-where">
          <code class="where-preview" :class="{ empty: !wherePreview }">{{ wherePreview || '未设置筛选条件' }}</code>
          <span class="spacer"></span>
          <button v-if="draftFilters.length" class="link-btn" title="清空下方编辑中的条件" @click="clearDraftFilters">清空</button>
          <el-select v-model="draftLogic" size="small" class="f-logic" title="多个条件之间的组合方式">
            <el-option label="和（所有条件）" value="and" />
            <el-option label="或（任一条件）" value="or" />
          </el-select>
          <button class="btn sm primary" @click="applyFilters">应用筛选</button>
        </div>
        <div class="filter-hint">勾选控制条件是否生效；修改后点击「应用筛选」生效；IN 的值用逗号分隔，可用引号包裹含逗号的值。</div>
      </div>
      <div v-if="sort || (!filterPanelOpen && filters.length)" class="chips-row">
        <template v-if="!filterPanelOpen">
          <span v-for="(f, i) in filters" :key="i" class="chip">
            <span class="mono">{{ f.column }}</span>
            <span class="op">{{ opLabel(f.op) }}</span>
            <span v-if="f.op !== 'is null' && f.op !== 'is not null'" class="mono">{{ f.value }}{{ f.op === 'between' ? ' ~ ' + f.value2 : '' }}</span>
            <button title="移除该条件" @click="removeFilter(i)">×</button>
          </span>
        </template>
        <span v-if="sort" class="chip accent">
          排序 <span class="mono">{{ sort.column }} {{ sort.desc ? '↓' : '↑' }}</span>
          <button title="取消排序" @click="clearSort">×</button>
        </span>
        <button v-if="!filterPanelOpen" class="link-btn" @click="clearAllFilters">清空全部条件</button>
      </div>
    </header>

    <div v-if="structure && !structure.primaryKey.length && !error" class="banner warning inline-banner">
      <el-icon><Warning /></el-icon>
      <span>该表没有主键：修改与删除会按整行所有字段匹配，并在事务中校验仅影响 1 行；如存在完全重复的行请谨慎操作。</span>
    </div>
    <div v-if="!writable && !error" class="banner accent inline-banner">
      <el-icon><Lock /></el-icon>
      <span>当前数据源为只读模式：仅可浏览与导出数据，新增 / 修改 / 删除操作已禁用（服务端同样会拒绝）。</span>
      <button class="link-btn" @click="switchToAdmin">切换到管理模式…</button>
    </div>
    <div v-if="error" class="banner danger inline-banner">
      <el-icon><CircleClose /></el-icon>
      <span class="err-text">{{ error }}</span>
      <button class="link-btn" @click="reloadAll">重试</button>
    </div>

    <div class="grid-wrap">
      <DataGrid
        v-model:selected="selected"
        v-model:active-cell="activeCell"
        :columns="gridCols"
        :rows="rows"
        selectable
        sortable
        :index-offset="(page - 1) * pageSize"
        :sort-key="sort?.column || ''"
        :sort-desc="!!sort?.desc"
        resizable
        :storage-key="`querynest.gridcols.${tab.connId}:${tab.db}:${tab.table || ''}`"
        @header-click="onHeaderClick"
        @cell-dblclick="onCellDblclick"
        @copied="onCopied"
      >
        <template #empty>{{ loading ? '加载中…' : '没有符合条件的数据' }}</template>
      </DataGrid>
      <div v-if="loading" class="grid-mask"><span class="spinner"></span>加载中…</div>
    </div>

    <footer class="pager">
      <span class="pager-info">
        共 <b>{{ data?.total ?? 0 }}</b> 行
        <template v-if="data"> · 本页 {{ rows.length }} 行 · 查询耗时 {{ formatDuration(data.elapsedMs) }}</template>
      </span>
      <span class="spacer"></span>
      <span class="pager-ctrl">
        每页
        <el-select :model-value="pageSize" size="small" style="width: 78px" @change="onPageSizeChange">
          <el-option v-for="n in [50, 100, 200, 500]" :key="n" :label="String(n)" :value="n" />
        </el-select>
        <button class="icon-btn" title="上一页" :disabled="page <= 1 || loading" @click="goPage(page - 1)">
          <el-icon><ArrowLeft /></el-icon>
        </button>
        <span class="page-no">{{ page }} / {{ totalPages }}</span>
        <button class="icon-btn" title="下一页" :disabled="page >= totalPages || loading" @click="goPage(page + 1)">
          <el-icon><ArrowRight /></el-icon>
        </button>
        <span class="jump">
          跳至
          <input v-model="jumpInput" class="jump-input" inputmode="numeric" @keyup.enter="jumpTo" />
          页
        </span>
      </span>
    </footer>

    <RowDialog
      v-model="rowDialog.visible"
      :mode="rowDialog.mode"
      :conn-id="tab.connId"
      :db="tab.db"
      :table="tab.table || ''"
      :fields="fields"
      :row="rowDialog.row"
      :primary-key="structure?.primaryKey || []"
      @saved="onRowSaved"
    />

    <!-- 导入 CSV -->
    <el-dialog v-model="importDialog.visible" title="导入 CSV 数据" width="560px" append-to-body :close-on-click-modal="false">
      <div class="import-dialog">
        <div class="import-file">
          <input ref="importFileInput" type="file" accept=".csv,text/csv" class="import-file-input" @change="onImportFileChange" />
          <button class="btn sm" :disabled="importDialog.importing" @click="pickImportFile">
            <el-icon><FolderOpened /></el-icon>选择 CSV 文件
          </button>
          <span v-if="importDialog.fileName" class="import-file-name ellipsis" :title="importDialog.fileName">
            {{ importDialog.fileName }} · {{ formatBytes(importDialog.fileSize) }} · {{ importDialog.encoding }}
          </span>
          <span v-else class="import-hint">支持 UTF-8 与 GBK/GB18030 编码，最大 16MB</span>
        </div>
        <div class="import-opts">
          <label class="import-opt">
            <input v-model="importDialog.hasHeader" type="checkbox" />首行为表头（按列名匹配表字段）
          </label>
          <label class="import-opt">
            <input v-model="importDialog.emptyAsNull" type="checkbox" />空字段写入 NULL
          </label>
          <label class="import-opt">
            分隔符
            <select v-model="importDialog.delimiter" class="import-select">
              <option value=",">逗号 ,</option>
              <option value=";">分号 ;</option>
              <option :value="'\t'">制表符 Tab</option>
              <option value="|">竖线 |</option>
            </select>
          </label>
        </div>
        <div class="import-tip">
          导入到 <span class="mono">{{ db }}.{{ table }}</span>：单个事务批量写入，任一行失败整体回滚；表头按列名匹配字段，空字段与类型转换以表结构约束为准。
        </div>
      </div>
      <template #footer>
        <button class="btn" :disabled="importDialog.importing" @click="importDialog.visible = false">取消</button>
        <button class="btn primary" :disabled="!importDialog.csv || importDialog.importing" @click="submitImport">
          {{ importDialog.importing ? '导入中…' : '开始导入' }}
        </button>
      </template>
    </el-dialog>

    <el-dialog v-model="sqlDialog.visible" title="当前查询 SQL 预览" width="720px" append-to-body>
      <pre class="sql-preview"><code>{{ sqlDialog.text }}</code></pre>
      <div class="sql-note">说明：服务端实际执行使用参数化查询（值不会拼接进 SQL）；分页数据单次最多读取 500 行。</div>
      <template #footer>
        <button class="btn" @click="sqlDialog.visible = false">关闭</button>
        <button class="btn primary" @click="copySql"><el-icon><DocumentCopy /></el-icon>复制 SQL</button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
import {
  ArrowLeft, ArrowRight, CircleClose, CopyDocument, Delete, Document, DocumentCopy, Download,
  Filter, FolderOpened, Grid, Lock, Minus, Plus, Refresh, Search, Setting, Upload, View, Warning,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import DataGrid, { type GridColumn } from './DataGrid.vue'
import RowDialog from './RowDialog.vue'
import { cellText, copyText, downloadBlob, fieldSpecFromColumn, formatBytes, formatDuration, quoteIdent, rowToObject } from '@/utils/format'
import type { Filter as RowFilter, RowsResult, Sort, Tab, TableStructure, FieldSpec, CellValue } from '@/types'

const props = defineProps<{ tab: Tab; embedded?: boolean }>()
const connId = computed(() => props.tab.connId)
const db = computed(() => props.tab.db)
const table = computed(() => props.tab.table || '')
const revKey = computed(() => store.tableKey(connId.value, db.value, table.value))

const OPS = [
  { value: '=', label: '等于 =' },
  { value: '!=', label: '不等于 !=' },
  { value: '>', label: '大于 >' },
  { value: '>=', label: '大于等于 >=' },
  { value: '<', label: '小于 <' },
  { value: '<=', label: '小于等于 <=' },
  { value: 'like', label: '包含 LIKE' },
  { value: 'not like', label: '不包含 NOT LIKE' },
  { value: 'in', label: '在列表中 IN' },
  { value: 'not in', label: '不在列表中 NOT IN' },
  { value: 'between', label: '区间 BETWEEN' },
  { value: 'is null', label: '为 NULL' },
  { value: 'is not null', label: '不为 NULL' },
]
const opLabel = (v: string) => OPS.find((o) => o.value === v)?.label.split(' ').slice(1).join(' ') || v
type FilterLogic = 'and' | 'or'
interface DraftFilter extends RowFilter {
  id: number
  enabled: boolean
}
function filterValuePlaceholder(op: string): string {
  if (op === 'between') return '下限'
  if (op === 'in' || op === 'not in') return '值1, 值2'
  if (op === 'like' || op === 'not like') return '包含文本'
  return '值'
}
// filterCondSql 把单个筛选条件格式化为 SQL 片段（仅用于界面预览，实际查询全部参数化）。
function filterCondSql(f: RowFilter): string {
  const col = quoteIdent(f.column)
  if (f.op === 'is null' || f.op === 'is not null') return `${col} ${f.op.toUpperCase()}`
  if (f.op === 'in' || f.op === 'not in') {
    const vals = f.value.split(',').map((s) => `'${s.trim().replace(/'/g, "''")}'`).join(', ')
    return `${col} ${f.op.toUpperCase()} (${vals})`
  }
  if (f.op === 'between') return `${col} BETWEEN '${f.value}' AND '${f.value2 || ''}'`
  if (f.op === 'like' || f.op === 'not like') return `${col} ${f.op.toUpperCase()} '%${f.value}%'`
  return `${col} ${f.op} '${f.value.replace(/'/g, "''")}'`
}
function combineFilterSql(conds: string[], logic: FilterLogic): string {
  if (conds.length <= 1) return conds[0] || ''
  return logic === 'or' ? `(${conds.join(' OR ')})` : conds.join(' AND ')
}

const loading = ref(false)
const error = ref('')
const data = ref<RowsResult | null>(null)
const structure = ref<TableStructure | null>(null)
const fields = ref<FieldSpec[]>([])
const page = ref(1)
const pageSize = ref(100)
const searchInput = ref('')
const appliedSearch = ref('')
const filters = ref<RowFilter[]>([])
const filterLogic = ref<FilterLogic>('and')
const sort = ref<Sort | null>(null)
const selected = ref<number[]>([])
const activeCell = ref<{ r: number; c: number } | null>(null)
const exporting = ref(false)
const jumpInput = ref('')
const lastRev = ref(-1)
let reqSeq = 0
let searchTimer: number | undefined

const writable = computed(() => store.canWrite(connId.value))

const rows = computed<CellValue[][]>(() => data.value?.rows || [])
const rowCount = computed(() => rows.value.length)
const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total || 0) / pageSize.value)))
const gridCols = computed<GridColumn[]>(() => {
  const cols = data.value?.columns || []
  return cols.map((c, i) => {
    const t = c.type.toUpperCase()
    const numeric = /INT|DECIMAL|NUMERIC|FLOAT|DOUBLE|REAL|YEAR/.test(t)
    return { key: `${c.name}__${i}`, label: c.name, index: i, kind: numeric ? 'number' as const : 'string' as const }
  })
})
const filterColumns = computed(() => (structure.value?.columns || []).map((c) => ({ name: c.name, type: c.type })))
const canCopy = computed(() => selected.value.length > 0 || !!activeCell.value)

const rowDialog = reactive({ visible: false, mode: 'view' as 'insert' | 'edit' | 'view', row: null as Record<string, unknown> | null })
const sqlDialog = reactive({ visible: false, text: '' })
const filterPanelOpen = ref(false)
const draftFilters = ref<DraftFilter[]>([])
const draftLogic = ref<FilterLogic>('and')
let draftSeq = 0

// draftComplete 判断草稿条件是否填写完整（不完整的行不计入 WHERE 预览，应用时另行提示）。
function draftComplete(f: DraftFilter): boolean {
  if (!f.enabled || !f.column.trim()) return false
  if (f.op === 'is null' || f.op === 'is not null') return true
  if (!f.value.trim()) return false
  return f.op !== 'between' || !!(f.value2 || '').trim()
}
const wherePreview = computed(() => {
  const conds = draftFilters.value.filter(draftComplete).map(filterCondSql)
  return conds.length ? `WHERE ${combineFilterSql(conds, draftLogic.value)}` : ''
})

function newDraft(): DraftFilter {
  return { id: ++draftSeq, enabled: true, column: filterColumns.value[0]?.name || '', op: '=', value: '', value2: '' }
}
function toggleFilterPanel() {
  if (filterPanelOpen.value) {
    filterPanelOpen.value = false
    return
  }
  // 打开面板时以已生效条件为草稿；未应用的修改在收起时丢弃
  draftFilters.value = filters.value.length
    ? filters.value.map((f) => ({ id: ++draftSeq, enabled: true, column: f.column, op: f.op, value: f.value, value2: f.value2 || '' }))
    : [newDraft()]
  draftLogic.value = filterLogic.value
  filterPanelOpen.value = true
}
function addDraftFilter() {
  draftFilters.value.push(newDraft())
}
function insertDraftFilter(i: number) {
  draftFilters.value.splice(i, 0, newDraft())
}
function removeDraftFilter(i: number) {
  draftFilters.value.splice(i, 1)
}
function clearDraftFilters() {
  draftFilters.value = []
}
function applyFilters() {
  const cleaned: RowFilter[] = []
  for (const f of draftFilters.value) {
    if (!f.enabled || !f.column) continue
    const noVal = f.op === 'is null' || f.op === 'is not null'
    if (!noVal && !f.value.trim() && f.op !== 'between') {
      ElMessage.warning(`请填写字段 ${f.column} 的筛选值`)
      return
    }
    if (f.op === 'between' && (!f.value.trim() || !(f.value2 || '').trim())) {
      ElMessage.warning(`请填写字段 ${f.column} 的区间上下限`)
      return
    }
    cleaned.push({ column: f.column, op: f.op, value: f.value, value2: f.op === 'between' ? f.value2 || '' : '' })
  }
  filters.value = cleaned
  filterLogic.value = draftLogic.value
  reload(1)
}
function removeFilter(i: number) {
  filters.value.splice(i, 1)
  reload(1)
}
function clearAllFilters() {
  filters.value = []
  filterLogic.value = 'and'
  draftFilters.value = []
  draftLogic.value = 'and'
  sort.value = null
  searchInput.value = ''
  appliedSearch.value = ''
  reload(1)
}

async function loadStructure() {
  try {
    const st = await api.structure(connId.value, db.value, table.value)
    structure.value = st
    fields.value = st.columns.map(fieldSpecFromColumn)
  } catch (e) {
    error.value = errorMessage(e)
  }
}

async function loadRows() {
  const seq = ++reqSeq
  loading.value = true
  error.value = ''
  try {
    const res = await api.queryRows(connId.value, db.value, table.value, {
      filters: filters.value,
      filterLogic: filterLogic.value,
      search: appliedSearch.value,
      sort: sort.value ? [sort.value] : [],
      page: page.value,
      pageSize: pageSize.value,
    })
    if (seq !== reqSeq) return
    data.value = res
    selected.value = []
    activeCell.value = null
    if (page.value > 1 && res.rows.length === 0 && res.total > 0) {
      page.value = Math.max(1, Math.ceil(res.total / pageSize.value))
      await loadRows()
      return
    }
  } catch (e) {
    if (seq === reqSeq) error.value = errorMessage(e)
  } finally {
    if (seq === reqSeq) {
      loading.value = false
      lastRev.value = store.state.tableRev[revKey.value] || 0
    }
  }
}

async function reload(p = page.value) {
  page.value = p
  await loadRows()
}

async function reloadAll() {
  await Promise.all([loadStructure(), loadRows()])
}

function goPage(p: number) {
  if (p < 1 || p > totalPages.value) return
  reload(p)
}
function jumpTo() {
  const n = Number(jumpInput.value)
  if (Number.isInteger(n) && n >= 1) goPage(Math.min(n, totalPages.value))
  jumpInput.value = ''
}
function onPageSizeChange(n: number) {
  pageSize.value = n
  reload(1)
}

function onSearchInput() {
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    appliedSearch.value = searchInput.value.trim()
    reload(1)
  }, 380)
}
function applySearchNow() {
  window.clearTimeout(searchTimer)
  appliedSearch.value = searchInput.value.trim()
  reload(1)
}
function clearSearch() {
  searchInput.value = ''
  appliedSearch.value = ''
  window.clearTimeout(searchTimer)
  reload(1)
}

function onHeaderClick(ci: number) {
  const col = data.value?.columns?.[ci]
  if (!col) return
  if (!sort.value || sort.value.column !== col.name) sort.value = { column: col.name, desc: false }
  else if (!sort.value.desc) sort.value = { column: col.name, desc: true }
  else sort.value = null
  reload(1)
}
function clearSort() {
  sort.value = null
  reload(1)
}

function onCopied() {
  ElMessage.success('已复制单元格内容')
}

async function copyActiveCell() {
  const act = activeCell.value
  const row = act ? rows.value[act.r] : null
  if (!act || !row) return
  const ok = await copyText(cellText(row[act.c] as never))
  if (ok) ElMessage.success('已复制单元格内容')
  else ElMessage.error('复制失败，请检查剪贴板权限')
}

function rowObjectAt(r: number): Record<string, unknown> | null {
  const cols = data.value?.columns
  const row = rows.value[r]
  if (!cols || !row) return null
  return rowToObject(cols, row)
}

function openInsert() {
  rowDialog.mode = 'insert'
  rowDialog.row = null
  rowDialog.visible = true
}
function openRowAt(r: number) {
  const obj = rowObjectAt(r)
  if (!obj) return
  rowDialog.mode = writable.value ? 'edit' : 'view'
  rowDialog.row = obj
  rowDialog.visible = true
}
function openActiveRow() {
  const r = activeCell.value?.r ?? selected.value[0]
  if (r === undefined) {
    ElMessage.info('请先点击一行或勾选记录')
    return
  }
  openRowAt(r)
}
function onCellDblclick(r: number) {
  openRowAt(r)
}
function onRowSaved() {
  reload()
}

async function duplicateRow() {
  const r = selected.value.length ? selected.value[0] : activeCell.value?.r
  if (r === undefined) return
  const obj = rowObjectAt(r)
  if (!obj) return
  try {
    const res = await api.duplicateRow(connId.value, db.value, table.value, obj)
    ElMessage.success(`已复制记录${res.lastInsertId ? `（新主键 ${res.lastInsertId}）` : ''}，新记录位于表中对应位置`)
    reload()
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

async function deleteSelected() {
  if (!selected.value.length) return
  const objs = selected.value.map((r) => rowObjectAt(r)).filter(Boolean) as Record<string, unknown>[]
  if (!objs.length) return
  try {
    await ElMessageBox.confirm(
      `确定删除选中的 ${objs.length} 条记录吗？此操作不可撤销。` +
        (structure.value?.primaryKey.length ? '' : '（无主键表将按整行字段匹配，且每条必须恰好匹配 1 行）'),
      '删除记录',
      { confirmButtonText: `删除 ${objs.length} 条`, cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  try {
    const res = await api.deleteRows(connId.value, db.value, table.value, objs)
    ElMessage.success(`已删除 ${res.deleted} 条记录`)
    reload()
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

// ---------- 导入 CSV ----------
const MAX_IMPORT_BYTES = 16 * 1024 * 1024
const importFileInput = ref<HTMLInputElement | null>(null)
const importDialog = reactive({
  visible: false,
  fileName: '',
  fileSize: 0,
  encoding: '',
  csv: '',
  hasHeader: true,
  emptyAsNull: true,
  delimiter: ',',
  importing: false,
})

function openImport() {
  if (!writable.value) return
  importDialog.fileName = ''
  importDialog.fileSize = 0
  importDialog.encoding = ''
  importDialog.csv = ''
  importDialog.hasHeader = true
  importDialog.emptyAsNull = true
  importDialog.delimiter = ','
  importDialog.importing = false
  importDialog.visible = true
}

function pickImportFile() {
  importFileInput.value?.click()
}

async function onImportFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = '' // 允许重复选择同一文件
  if (!file) return
  if (file.size > MAX_IMPORT_BYTES) {
    ElMessage.warning('CSV 文件不能超过 16MB')
    return
  }
  try {
    const buf = await file.arrayBuffer()
    let encoding = 'UTF-8'
    let text: string
    try {
      text = new TextDecoder('utf-8', { fatal: true }).decode(buf)
    } catch {
      // 非合法 UTF-8 时按 GB18030 解码（兼容常见 Excel 导出的 GBK CSV）
      text = new TextDecoder('gb18030').decode(buf)
      encoding = 'GB18030'
    }
    importDialog.fileName = file.name
    importDialog.fileSize = file.size
    importDialog.encoding = encoding
    importDialog.csv = text.replace(/^\uFEFF/, '')
  } catch (err) {
    ElMessage.error('读取文件失败：' + errorMessage(err))
  }
}

async function submitImport() {
  if (!importDialog.csv.trim()) {
    ElMessage.warning('请先选择 CSV 文件')
    return
  }
  if (importDialog.importing) return
  importDialog.importing = true
  try {
    const res = await api.importCsv(connId.value, db.value, table.value, {
      csv: importDialog.csv,
      hasHeader: importDialog.hasHeader,
      emptyAsNull: importDialog.emptyAsNull,
      delimiter: importDialog.delimiter,
    })
    ElMessage.success(`已导入 ${res.inserted} 行到 ${table.value}（列：${res.columns.join('、')}）`)
    importDialog.visible = false
    await reloadAll()
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    importDialog.importing = false
  }
}

async function exportCsv() {
  exporting.value = true
  try {
    const { blob, filename } = await api.exportRows(connId.value, db.value, table.value, {
      filters: filters.value,
      filterLogic: filterLogic.value,
      search: appliedSearch.value,
      sort: sort.value ? [sort.value] : [],
    })
    downloadBlob(filename, blob)
    ElMessage.success('CSV 已开始下载（单次最多导出 50 万行）')
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    exporting.value = false
  }
}

function showSqlPreview() {
  const lines: string[] = []
  lines.push('SELECT *')
  lines.push(`FROM ${quoteIdent(db.value)}.${quoteIdent(table.value)}`)
  const conds: string[] = []
  const filterSql = combineFilterSql(filters.value.map(filterCondSql), filterLogic.value)
  if (filterSql) conds.push(filterSql)
  if (appliedSearch.value) {
    const charCols = (structure.value?.columns || []).filter((c) =>
      ['char', 'varchar', 'text', 'tinytext', 'mediumtext', 'longtext', 'enum', 'set', 'json', 'date', 'datetime', 'timestamp', 'time', 'year'].includes(c.dataType.toLowerCase()),
    )
    if (charCols.length) conds.push('(' + charCols.map((c) => `${quoteIdent(c.name)} LIKE '%${appliedSearch.value}%'`).join(' OR ') + ')')
  }
  if (conds.length) lines.push('WHERE ' + conds.join('\n  AND '))
  if (sort.value) lines.push(`ORDER BY ${quoteIdent(sort.value.column)} ${sort.value.desc ? 'DESC' : 'ASC'}`)
  else if (structure.value?.primaryKey.length) lines.push('ORDER BY ' + structure.value.primaryKey.map((c) => `${quoteIdent(c)} ASC`).join(', '))
  lines.push(`LIMIT ${pageSize.value} OFFSET ${(page.value - 1) * pageSize.value}`)
  sqlDialog.text = lines.join('\n') + ';'
  sqlDialog.visible = true
}

async function copySql() {
  if (await copyText(sqlDialog.text)) ElMessage.success('SQL 已复制')
}

function openStructure() {
  store.openStructureTab(connId.value, db.value, table.value)
}

function switchToAdmin() {
  const c = store.state.connections.find((x) => x.id === connId.value)
  if (c) store.openConnDialog(c)
}

onMounted(async () => {
  await loadStructure()
  await loadRows()
})

onActivated(async () => {
  const cur = store.state.tableRev[revKey.value] || 0
  if (cur !== lastRev.value) {
    await reloadAll()
  }
})

watch(
  () => [props.tab.connId, props.tab.db, props.tab.table],
  () => reloadAll(),
)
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
  gap: 6px;
  padding: 8px 10px 8px 12px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}
.head-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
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
.tool-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.tool-group {
  display: flex;
  align-items: center;
  gap: 5px;
}
.tool-sep {
  width: 1px;
  height: 18px;
  background: var(--border);
  margin: 0 3px;
}
.search-inline {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  width: 210px;
}
.search-inline:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.search-inline .el-icon {
  font-size: 13px;
  color: var(--text-3);
  flex: none;
}
.search-inline input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 12.5px;
}
.clear-btn {
  border: none;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
  font-size: 15px;
  line-height: 1;
  padding: 0 2px;
}
.btn.has-filter {
  border-color: var(--accent-border);
  color: var(--accent);
  background: var(--accent-soft);
}
.chips-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 4px 0 8px;
  border-radius: 5px;
  background: var(--panel-3);
  border: 1px solid var(--border);
  font-size: 11.5px;
  color: var(--text-2);
  max-width: 100%;
}
.chip .op {
  color: var(--text-3);
}
.chip.accent {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent);
}
.chip button {
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
  font-size: 14px;
  line-height: 1;
  padding: 0 3px;
  opacity: 0.7;
}
.chip button:hover {
  opacity: 1;
}
.link-btn {
  border: none;
  background: transparent;
  color: var(--accent);
  cursor: pointer;
  font-size: 11.5px;
  padding: 0 2px;
}
.link-btn:hover {
  text-decoration: underline;
}
.inline-banner {
  flex: none;
  margin: 6px 10px 0;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
  min-width: 0;
}
.grid-wrap {
  flex: 1;
  min-height: 0;
  position: relative;
  margin-top: 6px;
  border-top: 1px solid var(--border);
}
.grid-mask {
  position: absolute;
  top: 34px;
  left: 0;
  right: 0;
  bottom: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  background: color-mix(in srgb, var(--panel) 72%, transparent);
  color: var(--text-2);
  font-size: 12.5px;
  pointer-events: none;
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
.pager {
  flex: none;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 12px;
  border-top: 1px solid var(--border);
  background: var(--panel-2);
  font-size: 12px;
  color: var(--text-2);
}
.pager-info b {
  color: var(--text);
  font-weight: 600;
}
.pager-ctrl {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.page-no {
  padding: 0 6px;
  font-variant-numeric: tabular-nums;
  min-width: 54px;
  text-align: center;
}
.jump {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: 6px;
  color: var(--text-3);
}
.jump-input {
  width: 42px;
  height: 24px;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--panel);
  color: var(--text);
  text-align: center;
  outline: none;
  font-size: 12px;
}
.jump-input:focus {
  border-color: var(--accent);
}
.filter-bar {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
}
.filter-empty {
  font-size: 12px;
  color: var(--text-3);
  padding: 2px;
}
.f-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.f-row.off .f-col,
.f-row.off .f-op,
.f-row.off .f-val {
  opacity: 0.55;
}
.f-check {
  flex: none;
  width: 14px;
  height: 14px;
  margin: 0 2px;
  accent-color: var(--accent);
  cursor: pointer;
}
.f-col {
  width: 156px;
  flex: none;
}
.f-op {
  width: 138px;
  flex: none;
}
.f-val {
  flex: 1 1 160px;
  min-width: 120px;
  max-width: 420px;
}
.f-val2 {
  flex: 0 1 120px;
  min-width: 90px;
}
.filter-bar .icon-btn {
  width: 24px;
  height: 24px;
}
.filter-bar .icon-btn .el-icon {
  font-size: 13px;
}
.filter-where {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  padding-top: 6px;
  border-top: 1px dashed var(--border);
}
.where-preview {
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text);
}
.where-preview.empty {
  font-family: inherit;
  color: var(--text-3);
}
.f-logic {
  width: 136px;
  flex: none;
}
.filter-hint {
  font-size: 11.5px;
  color: var(--text-3);
  line-height: 1.5;
}
.sql-preview {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--panel-3);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 46vh;
  overflow: auto;
}
.sql-note {
  margin-top: 8px;
  font-size: 11.5px;
  color: var(--text-3);
}
.import-dialog {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.import-file {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.import-file-input {
  display: none;
}
.import-file-name {
  font-size: 12.5px;
  color: var(--text-2);
  min-width: 0;
}
.import-hint {
  font-size: 12px;
  color: var(--text-3);
}
.import-opts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 18px;
  font-size: 12.5px;
  color: var(--text-2);
}
.import-opt {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
}
.import-select {
  height: 26px;
  padding: 0 6px;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--panel);
  color: var(--text);
  font-size: 12.5px;
  outline: none;
}
.import-tip {
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
  padding: 8px 10px;
  border-radius: var(--radius);
  background: var(--panel-3);
  border: 1px solid var(--border);
}
</style>
