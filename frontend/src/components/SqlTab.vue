<template>
  <div class="tab-page sql-tab">
    <div class="sql-toolbar">
      <button class="btn primary sm" :disabled="!canRun || executing" title="执行全部 SQL（Ctrl/⌘ + Enter）" @click="run(false)">
        <el-icon><CaretRight /></el-icon>执行
      </button>
      <button class="btn sm" :disabled="!canRun || executing" title="仅执行选中的 SQL（Ctrl/⌘ + Shift + Enter）" @click="run(true)">
        <el-icon><VideoPlay /></el-icon>执行选中
      </button>
      <button v-if="executing" class="btn sm danger" title="取消正在执行的查询" @click="cancel">
        <el-icon><CircleClose /></el-icon>停止
      </button>
      <span class="tool-sep"></span>
      <button class="btn sm" :disabled="!sql.trim()" title="格式化 SQL" @click="formatSql">
        <el-icon><MagicStick /></el-icon>格式化
      </button>
      <button
        class="btn sm"
        :disabled="!sql.trim() || fileDialog.saving"
        :title="tab.fileId ? '保存当前查询到 SQL 文件库（Ctrl/⌘ + S）' : '按当前标签名保存到 SQL 文件库（Ctrl/⌘ + S）'"
        @click="saveSqlFile"
      >
        <el-icon><DocumentChecked /></el-icon>{{ fileDialog.saving ? '保存中…' : '保存' }}
      </button>
      <button class="btn sm" title="SQL 文件库：打开、执行或重命名已保存的查询" @click="openFileDialog">
        <el-icon><FolderOpened /></el-icon>文件库
      </button>
      <button class="btn sm" :disabled="!sql.trim()" title="收藏当前 SQL" @click="openFavDialog()">
        <el-icon><Star /></el-icon>收藏
      </button>
      <button class="btn sm" title="执行历史" @click="openHistory">
        <el-icon><Clock /></el-icon>历史
      </button>
      <button class="btn sm" title="收藏夹" @click="openFavorites">
        <el-icon><CollectionTag /></el-icon>收藏夹
      </button>
      <button class="btn sm quick-entry" title="内置常用语句：选择模板、填好参数即可直接执行" @click="openQuick('')">
        <el-icon><Notebook /></el-icon>常用语句
      </button>
      <span class="spacer"></span>
      <span class="ctx-label">数据库</span>
      <el-select v-model="dbSel" size="small" style="width: 132px" filterable placeholder="选择数据库" :disabled="executing">
        <el-option v-for="d in dbOptions" :key="d" :label="d" :value="d" />
      </el-select>
      <span class="ctx-label">超时</span>
      <el-select v-model="timeoutSec" size="small" style="width: 82px" :disabled="executing">
        <el-option v-for="n in TIMEOUTS" :key="n" :label="`${n} 秒`" :value="n" />
      </el-select>
      <span class="ctx-label">最多</span>
      <el-select v-model="maxRows" size="small" style="width: 84px" :disabled="executing">
        <el-option v-for="n in MAXROWS" :key="n" :label="`${n} 行`" :value="n" />
      </el-select>
    </div>

    <div class="editor-wrap" :style="{ height: editorHeight + 'px' }">
      <MonacoEditor ref="editorRef" v-model="sql" :theme="store.state.theme" :tables="completionTables" @run="run(false)" @run-selection="run(true)" @smart-run="runSmart" @save="saveSqlFile" />
    </div>
    <div class="splitter" title="拖动调整编辑区高度" @mousedown.prevent="startResize"></div>

    <div class="result-area">
      <div class="result-tabs">
        <div
          v-for="(r, i) in results"
          :key="i"
          class="rtab"
          :class="{ active: !showMessages && activeIdx === i }"
          @click="selectResult(i)"
        >
          <el-icon><Grid v-if="r.kind === 'rows'" /><CircleCheck v-else /></el-icon>
          {{ resultTabLabel(r, i) }}
        </div>
        <div class="rtab" :class="{ active: showMessages }" @click="showMessages = true">
          <el-icon><ChatLineSquare /></el-icon>消息
        </div>
        <span class="spacer"></span>
        <span class="run-meta">
          <template v-if="executing"><span class="spinner sm"></span>执行中…</template>
          <template v-else-if="lastRun">
            <span :class="{ 'meta-err': !!lastRun.error }">{{ lastRun.error ? statusLabel(lastRun.error.code) : '执行完成' }}</span>
            · 耗时 {{ formatDuration(lastRun.elapsedMs) }} · {{ lastRun.at }}
          </template>
        </span>
      </div>

      <div class="result-body">
        <div v-if="lastRun?.error && !showMessages && results.length" class="banner danger res-banner">
          <el-icon><CircleClose /></el-icon>
          <span class="err-text">{{ lastRun.error.message }}</span>
        </div>
        <div v-for="(w, i) in lastRun?.warnings || []" :key="i" class="banner warning res-banner">
          <el-icon><Warning /></el-icon>
          <span>{{ w }}（执行前已由你确认）</span>
        </div>

        <!-- 结果视图 -->
        <template v-if="!showMessages && activeResult">
          <template v-if="activeResult.kind === 'rows'">
            <div class="result-toolbar">
              <span class="rmeta">
                返回 <b>{{ activeResult.rowCount }}</b> 行 · 耗时 {{ formatDuration(activeResult.elapsedMs) }}
                <span v-if="activeResult.truncated" class="tag warning">结果已截断（上限 {{ maxRows }} 行）</span>
              </span>
              <span class="spacer"></span>
              <button class="btn sm" title="按页面显示内容复制（制表符分隔，可直接粘贴到文本/表格）" @click="copyResult"><el-icon><DocumentCopy /></el-icon>复制结果</button>
              <button class="btn sm" :disabled="!!exportingFormat" @click="exportResult('csv')">
                <el-icon><Download /></el-icon>{{ exportingFormat === 'csv' ? '导出中…' : '导出 CSV' }}
              </button>
              <button class="btn sm" :disabled="!!exportingFormat" @click="exportResult('xlsx')">
                <el-icon><Download /></el-icon>{{ exportingFormat === 'xlsx' ? '导出中…' : '导出 Excel' }}
              </button>
            </div>
            <div class="result-grid">
              <DataGrid :columns="resultCols" :rows="activeResult.rows || []" />
            </div>
          </template>
          <template v-else>
            <div class="exec-result">
              <el-icon class="ok-icon"><CircleCheck /></el-icon>
              <div class="exec-main">
                <div class="exec-title">{{ activeResult.message || '执行成功' }}</div>
                <div class="exec-sub">影响行数：<b>{{ activeResult.affected }}</b><template v-if="activeResult.lastInsertId"> · 最后插入 ID：<b>{{ activeResult.lastInsertId }}</b></template> · 耗时 {{ formatDuration(activeResult.elapsedMs) }}</div>
                <pre class="exec-sql"><code>{{ activeResult.statement }}</code></pre>
              </div>
            </div>
          </template>
        </template>

        <!-- 消息视图 / 空状态 -->
        <template v-else>
          <div v-if="!lastRun && !executing" class="empty-state">
            <el-icon class="big-ic"><EditPen /></el-icon>
            <div class="title">编写 SQL 并执行</div>
            <div class="desc">
              使用 Ctrl/⌘ + Enter 执行全部语句，Ctrl/⌘ + Shift + Enter 仅执行选中的 SQL。<br />
              查询结果、影响行数、执行耗时与错误信息都会显示在这里。
            </div>
            <div class="empty-quick">
              <button class="quick-chip" @click="openQuick('account-grant')"><el-icon><Key /></el-icon>新建账号并授权</button>
              <button class="quick-chip" @click="openQuick('db-create')"><el-icon><FolderAdd /></el-icon>新建数据库</button>
              <button class="quick-chip" @click="openQuick('table-create')"><el-icon><Grid /></el-icon>新建表</button>
              <button class="quick-chip more" @click="openQuick('')"><el-icon><Notebook /></el-icon>全部常用语句</button>
            </div>
          </div>
          <div v-else-if="executing && !results.length" class="empty-state">
            <span class="spinner"></span>
            <div class="desc">正在执行 SQL…</div>
          </div>
          <div v-else class="messages">
            <div v-if="lastRun?.error" class="banner danger res-banner">
              <el-icon><CircleClose /></el-icon>
              <span class="err-text">{{ lastRun.error.message }}</span>
            </div>
            <div v-if="!(lastRun?.results || []).length && !lastRun?.error" class="dim">本次执行没有返回结果。</div>
            <div v-for="(r, i) in lastRun?.results || []" :key="i" class="msg-item" :class="{ clickable: r.kind === 'rows' }" @click="r.kind === 'rows' && selectResult(i)">
              <div class="msg-head">
                <span class="tag" :class="r.kind === 'rows' ? 'accent' : 'success'">{{ r.type || (r.kind === 'rows' ? 'SELECT' : 'EXEC') }}</span>
                <span class="msg-text">{{ r.message }} · {{ formatDuration(r.elapsedMs) }}</span>
                <span v-if="r.kind === 'rows'" class="msg-link">查看结果 →</span>
              </div>
              <pre class="msg-sql"><code>{{ truncate(r.statement, 400) }}</code></pre>
            </div>
            <div v-if="lastRun && lastRun.elapsedMs !== undefined" class="msg-total">
              本次共执行 {{ (lastRun.results || []).length }} 条语句，总耗时 {{ formatDuration(lastRun.elapsedMs) }}（{{ lastRun.at }}）
            </div>
          </div>
        </template>
      </div>
    </div>

    <!-- 历史抽屉 -->
    <el-drawer v-model="historyOpen" title="SQL 执行历史" :size="460" append-to-body>
      <div class="drawer-body">
        <div class="drawer-tools">
          <span class="dim">最近 {{ history.length }} 条（最多保留 200 条）</span>
          <span class="spacer"></span>
          <button class="btn sm" :disabled="!history.length" @click="clearHistory"><el-icon><Delete /></el-icon>清空历史</button>
        </div>
        <div v-if="!history.length" class="drawer-empty">还没有执行记录</div>
        <div v-for="h in history" :key="h.id" class="hist-item" @click="loadSql(h.sql)">
          <div class="hist-head">
            <span class="tag" :class="h.success ? 'success' : 'danger'">{{ h.success ? '成功' : '失败' }}</span>
            <span class="dim">{{ formatTime(h.executedAt) }}</span>
            <span class="dim">· {{ formatDuration(h.elapsedMs) }}</span>
            <span class="spacer"></span>
            <span v-if="h.database" class="tag">{{ h.database }}</span>
          </div>
          <pre class="hist-sql"><code>{{ truncate(h.sql, 280) }}</code></pre>
        </div>
      </div>
    </el-drawer>

    <!-- 收藏抽屉 -->
    <el-drawer v-model="favoritesOpen" title="SQL 收藏夹" :size="500" append-to-body>
      <div class="drawer-body">
        <div class="drawer-tools">
          <span class="dim">共 {{ favorites.length }} 条收藏</span>
          <span class="spacer"></span>
          <button class="btn sm" title="新建收藏分组" @click="createFavGroup"><el-icon><FolderAdd /></el-icon>新建分组</button>
          <button class="btn sm" :disabled="!sql.trim()" @click="openFavDialog()"><el-icon><Plus /></el-icon>收藏当前 SQL</button>
        </div>
        <div class="fav-groups">
          <button class="fav-chip" :class="{ active: favGroupFilter === '__all__' }" @click="favGroupFilter = '__all__'">
            全部 <span class="cnt">{{ favorites.length }}</span>
          </button>
          <button class="fav-chip" :class="{ active: favGroupFilter === '__none__' }" @click="favGroupFilter = '__none__'">
            未分组 <span class="cnt">{{ ungroupedFavCount }}</span>
          </button>
          <span v-for="g in favGroups" :key="g.id" class="fav-chip-wrap">
            <button class="fav-chip" :class="{ active: favGroupFilter === g.id }" @click="favGroupFilter = g.id">
              {{ g.name }} <span class="cnt">{{ favCountOf(g.id) }}</span>
            </button>
            <button class="icon-btn sm" title="重命名分组" @click="renameFavGroup(g)"><el-icon><Edit /></el-icon></button>
            <button class="icon-btn sm" title="删除分组" @click="removeFavGroup(g)"><el-icon><Delete /></el-icon></button>
          </span>
        </div>
        <div v-if="!filteredFavorites.length" class="drawer-empty">
          {{ favorites.length ? '该分组下还没有收藏的 SQL' : '还没有收藏，点击工具栏「收藏」保存常用 SQL' }}
        </div>
        <div v-for="f in filteredFavorites" :key="f.id" class="hist-item" @click="loadSql(f.sql)">
          <div class="hist-head">
            <span class="fav-title ellipsis">{{ f.title || truncate(f.sql, 40) }}</span>
            <span class="spacer"></span>
            <span class="tag accent">{{ favGroupName(f.groupId) }}</span>
            <span v-if="f.database" class="tag">{{ f.database }}</span>
            <el-dropdown trigger="click" @command="(cmd: string) => onFavCmd(cmd, f)">
              <button class="icon-btn sm" title="收藏操作" @click.stop><el-icon><MoreFilled /></el-icon></button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="rename">重命名</el-dropdown-item>
                  <el-dropdown-item command="ungroup" :disabled="!f.groupId">移动到未分组</el-dropdown-item>
                  <el-dropdown-item
                    v-for="g in favGroups.filter((x) => x.id !== f.groupId)"
                    :key="g.id"
                    :command="'move:' + g.id"
                  >移动到「{{ g.name }}」</el-dropdown-item>
                  <el-dropdown-item command="delete" divided>删除收藏</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
          <pre class="hist-sql"><code>{{ truncate(f.sql, 240) }}</code></pre>
        </div>
      </div>
    </el-drawer>

    <!-- 收藏弹窗 -->
    <el-dialog v-model="favDialog.visible" title="收藏 SQL" width="480px" append-to-body :close-on-click-modal="false">
      <el-form label-width="72px" @submit.prevent>
        <el-form-item label="标题">
          <el-input v-model="favDialog.title" placeholder="留空则自动使用 SQL 首行" maxlength="80" />
        </el-form-item>
        <el-form-item label="分组">
          <el-select v-model="favDialog.groupChoice" filterable allow-create default-first-option clearable placeholder="不分组（可直接输入新分组名）" style="width: 100%">
            <el-option v-for="g in favGroups" :key="g.id" :label="g.name" :value="g.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="SQL 预览">
          <pre class="fav-preview"><code>{{ truncate(sql.trim(), 500) }}</code></pre>
        </el-form-item>
      </el-form>
      <template #footer>
        <button class="btn" @click="favDialog.visible = false">取消</button>
        <button class="btn primary" :disabled="favDialog.saving" @click="submitFavorite">{{ favDialog.saving ? '保存中…' : '保存收藏' }}</button>
      </template>
    </el-dialog>

    <!-- SQL 文件库（保存在本地 SQLite，支持文件夹分组） -->
    <el-dialog v-model="fileDialog.visible" title="SQL 文件库" width="840px" append-to-body :close-on-click-modal="false">
      <div class="file-dialog">
        <div class="file-list">
          <div v-if="fileDialog.loading" class="file-hint">正在读取 SQL 文件库…</div>
          <div v-else-if="fileDialog.error" class="file-hint err">
            <el-icon><Warning /></el-icon>
            <span>{{ fileDialog.error }}</span>
          </div>
          <template v-else>
            <div v-for="g in sqlFileGroups" :key="g.key" class="folder-group">
              <div class="folder-head" @click="toggleFolder(g.key)">
                <el-icon class="folder-caret" :class="{ open: !collapsedFolders[g.key] }"><CaretRight /></el-icon>
                <el-icon class="folder-ic"><FolderOpened v-if="!collapsedFolders[g.key]" /><Folder v-else /></el-icon>
                <span class="folder-name ellipsis" :title="g.name || '未分组'">{{ g.name || '未分组' }}</span>
                <span class="folder-count">{{ g.files.length }}</span>
                <span class="spacer"></span>
                <template v-if="g.name">
                  <button class="icon-btn sm" title="重命名文件夹" @click.stop="renameFolder(g.name)">
                    <el-icon><Edit /></el-icon>
                  </button>
                  <button class="icon-btn sm" title="删除文件夹（其中的查询移回未分组）" @click.stop="removeFolder(g.name)">
                    <el-icon><Delete /></el-icon>
                  </button>
                </template>
              </div>
              <template v-if="!collapsedFolders[g.key]">
                <div
                  v-for="f in g.files"
                  :key="f.id"
                  class="file-row"
                  :class="{ current: tab.fileId === f.id, 'in-folder': !!g.name }"
                >
                  <el-icon class="file-ic"><Document /></el-icon>
                  <span class="file-name ellipsis" :title="f.name">{{ f.name }}</span>
                  <el-select
                    :model-value="f.folder"
                    class="file-folder-select"
                    size="small"
                    filterable
                    allow-create
                    default-first-option
                    placeholder="未分组"
                    :disabled="fileDialog.busy"
                    title="移动到文件夹（可直接输入新文件夹名）"
                    @change="(v: string) => moveFileToFolder(f, v)"
                  >
                    <el-option label="未分组" value="" />
                    <el-option v-for="name in folderNames" :key="name" :label="name" :value="name" />
                  </el-select>
                  <span class="file-meta">{{ formatTime(f.updatedAt) }}</span>
                  <span class="file-meta size">{{ formatBytes(f.size) }}</span>
                  <div class="file-ops">
                    <button class="btn sm" :disabled="fileDialog.busy" title="加载到当前查询，不执行" @click="openSavedFile(f, false)">打开</button>
                    <button class="btn sm" :disabled="fileDialog.busy || executing" title="加载到当前查询并立即执行" @click="openSavedFile(f, true)">执行</button>
                    <button class="icon-btn sm" :disabled="fileDialog.busy" title="重命名" @click="renameSavedFile(f)">
                      <el-icon><Edit /></el-icon>
                    </button>
                  </div>
                </div>
              </template>
            </div>
            <div v-if="!fileDialog.files.length" class="file-hint">
              还没有保存的 SQL 文件，在查询页点击「保存」或按 Ctrl/⌘ + S 即可存入文件库
            </div>
          </template>
        </div>
        <div class="file-tip">
          SQL 文件保存在本机 SQLite 数据库（querynest.db）中，无需选择文件夹；点击「保存」直接写入当前绑定的文件，双击标签名或文件行右侧按钮可重命名；文件行中的下拉可将查询放入文件夹（直接输入新名称即可新建文件夹），删除文件夹只会把其中的查询移回「未分组」。
        </div>
      </div>
      <template #footer>
        <button class="btn" @click="fileDialog.visible = false">关闭</button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  CaretRight, ChatLineSquare, CircleCheck, CircleClose, Clock, CollectionTag, Delete, Document,
  DocumentChecked, DocumentCopy, Download, Edit, EditPen, Folder, FolderAdd, FolderOpened, Grid, Key, MagicStick,
  MoreFilled, Notebook, Plus, Star, VideoPlay, Warning,
} from '@element-plus/icons-vue'
import { format } from 'sql-formatter'
import { api } from '@/api'
import { ApiError, errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import MonacoEditor from './MonacoEditor.vue'
import DataGrid, { type GridColumn } from './DataGrid.vue'
import { copyText, downloadBlob, formatBytes, formatDuration, formatTime, toDisplayTSV, truncate } from '@/utils/format'
import type { ExecResult, Favorite, HistoryItem, SqlFileMeta, Tab } from '@/types'

const props = defineProps<{ tab: Tab }>()
const connId = computed(() => props.tab.connId)

const TIMEOUTS = [10, 30, 60, 120, 300]
const MAXROWS = [200, 500, 1000, 5000, 10000]

const sql = ref('')
// 最近一次从文件加载或保存到文件时的内容，用于打开其他文件前提示未保存修改
const savedSql = ref('')
const executing = ref(false)
const queryId = ref('')
const results = ref<ExecResult[]>([])
const activeIdx = ref(0)
const showMessages = ref(false)
const lastRun = ref<{
  results: ExecResult[]
  error?: { code: string; message: string }
  warnings: string[]
  elapsedMs: number
  at: string
} | null>(null)
const timeoutSec = ref(30)
const maxRows = ref(1000)
const editorHeight = ref(230)

const editorRef = ref<InstanceType<typeof MonacoEditor> | null>(null)

const connMode = computed(() => store.connMode(connId.value))
const canRun = computed(() => !!store.state.connections.find((c) => c.id === connId.value))

const dbOptions = computed(() => {
  if (store.state.activeConnId === connId.value) return store.state.databases.map((d) => d.name)
  return props.tab.db ? [props.tab.db] : []
})
const dbSel = computed({
  get: () => {
    if (store.state.activeConnId === connId.value && store.state.activeDb) return store.state.activeDb
    return props.tab.db
  },
  set: (v: string) => {
    props.tab.db = v
    if (store.state.activeConnId === connId.value) store.setActiveDb(v)
  },
})

// 当前选中库下的表：按库缓存；未加载完时复用侧栏已拉取的对象列表，避免补全短暂空白
const completionTables = computed(() => {
  const db = dbSel.value
  if (!db) return []
  const key = store.objKey(connId.value, db)
  const loaded = store.state.sqlTables[key]
  const loading = !!store.state.sqlTablesLoading[key]
  if (loaded && (!loading || loaded.length)) return loaded
  return store.state.objects[key] || []
})

watch(
  [connId, dbSel],
  ([cid, db]) => {
    if (!cid || !db || store.connEngine(cid) === 'redis') return
    // 当前库已有缓存时直接复用（如再开一个查询标签），未缓存时再拉取
    if (store.state.sqlTables[store.objKey(cid, db)]?.length) return
    void store.loadSqlTables(cid, db)
  },
  { immediate: true },
)

const activeResult = computed<ExecResult | null>(() => {
  if (!results.value.length) return null
  return results.value[Math.min(activeIdx.value, results.value.length - 1)] || null
})

const resultCols = computed<GridColumn[]>(() => {
  const cols = activeResult.value?.columns || []
  return cols.map((c, i) => ({ key: `${c.name}__${i}`, label: c.name, index: i }))
})

function statusLabel(code: string): string {
  if (code === 'QUERY_TIMEOUT') return '执行超时'
  if (code === 'QUERY_CANCELED') return '已取消'
  if (code === 'QUERY_BUSY') return '并发已满'
  if (code === 'DB_ERROR') return '执行失败'
  if (code === 'PERMISSION_DENIED') return '权限受限'
  return '执行失败'
}

function resultTabLabel(r: ExecResult, i: number): string {
  if (r.kind === 'rows') return `结果 ${i + 1}（${r.rowCount} 行）`
  return `语句 ${i + 1}`
}

function selectResult(i: number) {
  activeIdx.value = i
  showMessages.value = false
}

async function run(selectionOnly: boolean) {
  if (executing.value) return
  const text = selectionOnly ? editorRef.value?.getSelection() || '' : sql.value
  if (!text.trim()) {
    ElMessage.info(selectionOnly ? '请先在编辑器中选中要执行的 SQL' : '请输入 SQL')
    return
  }
  await executeText(text)
}

// 智能执行由 Monaco 定位并高亮选中的完整 SQL 后传入，直接执行该段文本
function runSmart(text: string) {
  void executeText(text)
}

async function executeText(text: string) {
  if (executing.value) return
  const trimmed = text.trim()
  if (!trimmed) return
  const qid = `q_${Date.now()}_${Math.random().toString(36).slice(2, 9)}`
  executing.value = true
  queryId.value = qid
  showMessages.value = false
  const started = Date.now()
  try {
    const res = await api.query({
      queryId: qid,
      connectionId: connId.value,
      database: dbSel.value || '',
      sql: trimmed,
      maxRows: maxRows.value,
      timeoutMs: timeoutSec.value * 1000,
    })
    results.value = res.results || []
    activeIdx.value = 0
    lastRun.value = {
      results: res.results || [],
      error: res.error,
      warnings: res.warnings || [],
      elapsedMs: res.elapsedMs,
      at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
    }
    if (res.error && !(res.results || []).length) showMessages.value = true
    if (res.error && res.error.code === 'QUERY_CANCELED') ElMessage.info('查询已取消')
  } catch (e) {
    results.value = []
    lastRun.value = {
      results: [],
      error: { code: 'REQUEST_ERROR', message: errorMessage(e) },
      warnings: [],
      elapsedMs: Date.now() - started,
      at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
    }
    showMessages.value = true
  } finally {
    executing.value = false
    queryId.value = ''
  }
}

watch(
  () => store.state.smartRun.seq,
  () => {
    if (store.state.activeTabKey !== props.tab.key) return
    editorRef.value?.smartExecute()
  },
)

async function cancel() {
  if (!queryId.value) return
  try {
    await api.cancelQuery(queryId.value)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function formatSql() {
  try {
    const out = format(sql.value, { language: 'mysql', keywordCase: 'upper', tabWidth: 2, linesBetweenQueries: 1 })
    sql.value = out
    ElMessage.success('已格式化 SQL')
  } catch (e) {
    ElMessage.warning('SQL 无法解析，未格式化：' + errorMessage(e))
  }
}

async function openQuick(templateId: string) {
  store.openQuickSql(templateId, dbSel.value || store.state.activeDb || '')
}

// 常用语句面板「插入编辑器」写入的 SQL 通过 store.sqlInject 送达当前标签页。
watch(
  () => store.state.sqlInject.seq,
  () => {
    const inj = store.state.sqlInject
    if (inj.tabKey !== props.tab.key) return
    sql.value = inj.sql
    showMessages.value = false
  },
)
if (store.state.sqlInject.tabKey === props.tab.key) {
  sql.value = store.state.sqlInject.sql
}

// 所见即所得复制：使用与表格渲染相同的 cellDisplay 文本，粘贴到纯文本后与页面显示一致
async function copyResult() {
  const r = activeResult.value
  if (!r || r.kind !== 'rows' || !r.columns) return
  const text = toDisplayTSV(r.columns.map((c) => c.name), r.rows || [])
  if (await copyText(text)) ElMessage.success(`已复制 ${r.rows?.length || 0} 行结果（制表符分隔，与页面显示一致）`)
  else ElMessage.error('复制失败，请检查浏览器剪贴板权限')
}

const exportingFormat = ref<'' | 'csv' | 'xlsx'>('')

async function exportResult(format: 'csv' | 'xlsx') {
  const r = activeResult.value
  if (!r || r.kind !== 'rows' || !r.columns || exportingFormat.value) return
  exportingFormat.value = format
  try {
    const { blob, filename } = await api.exportResult({
      format,
      columns: r.columns.map((c) => c.name),
      rows: (r.rows || []) as unknown[][],
    })
    downloadBlob(filename, blob)
    ElMessage.success(`${format === 'xlsx' ? 'Excel' : 'CSV'} 已导出（${r.rows?.length || 0} 行）`)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    exportingFormat.value = ''
  }
}

// ---------- SQL 文件库（本地 SQLite）：保存 / 打开 / 执行 / 重命名 ----------
const fileDialog = ref({
  visible: false,
  loading: false,
  saving: false,
  busy: false,
  error: '',
  files: [] as SqlFileMeta[],
})
let fileSeq = 0
const collapsedFolders = ref<Record<string, boolean>>({})

type SqlFileGroup = { key: string; name: string; files: SqlFileMeta[] }

// 按文件夹分组：文件夹按名称排序在前，「未分组」（folder=''）排最后，组内保持后端返回的更新时间倒序
const sqlFileGroups = computed<SqlFileGroup[]>(() => {
  const map = new Map<string, SqlFileMeta[]>()
  for (const f of fileDialog.value.files) {
    const list = map.get(f.folder) || []
    list.push(f)
    map.set(f.folder, list)
  }
  const named = [...map.keys()]
    .filter((name) => name)
    .sort((a, b) => a.localeCompare(b, 'zh-CN'))
    .map((name) => ({ key: name, name, files: map.get(name) || [] }))
  const root = map.get('')
  if (root?.length) named.push({ key: '__root__', name: '', files: root })
  return named
})

const folderNames = computed(() =>
  [...new Set(fileDialog.value.files.map((f) => f.folder).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')),
)

function toggleFolder(key: string) {
  collapsedFolders.value[key] = !collapsedFolders.value[key]
}

// 默认保存名取当前标签标题（重命名标签即可改变保存名），去掉文件名非法字符
function defaultSqlFileName(): string {
  const title = (props.tab.title || '').trim().replace(/[\\/:*?"<>|]/g, '_')
  return title || '查询'
}

function bindSqlFile(meta: SqlFileMeta) {
  props.tab.fileId = meta.id
  props.tab.title = meta.name
}

async function loadSqlFiles(showLoading = true) {
  const seq = ++fileSeq
  if (showLoading) fileDialog.value.loading = true
  fileDialog.value.error = ''
  try {
    const res = await api.listSqlFiles()
    if (seq !== fileSeq) return
    fileDialog.value.files = res.files
  } catch (e) {
    if (seq !== fileSeq) return
    fileDialog.value.files = []
    fileDialog.value.error = errorMessage(e)
  } finally {
    if (seq === fileSeq) fileDialog.value.loading = false
  }
}

async function openFileDialog() {
  fileDialog.value.error = ''
  fileDialog.value.visible = true
  await loadSqlFiles()
}

async function confirmReplaceEditor(): Promise<boolean> {
  if (!sql.value.trim() || sql.value === savedSql.value) return true
  try {
    await ElMessageBox.confirm('当前编辑区内容与上次打开或保存的文件不一致，继续将替换编辑区内容，是否继续？', '替换编辑区内容', {
      confirmButtonText: '继续',
      cancelButtonText: '取消',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}

// 文件名不能含路径分隔符与控制字符，最长 120 字符（与后端校验一致）
function sqlNameProblem(raw: string, label: string): string {
  const name = raw.trim()
  if (!name) return `请输入${label}`
  if (/[\\/]/.test(name)) return `${label}不能包含路径分隔符`
  if (/[\u0000-\u001f\u007f]/.test(name)) return `${label}不能包含控制字符`
  if (name.length > 120) return `${label}过长（最多 120 个字符）`
  return ''
}

async function moveFileToFolder(f: SqlFileMeta, raw: string) {
  const folder = (raw || '').trim()
  if (folder === f.folder) return
  if (folder) {
    const problem = sqlNameProblem(folder, '文件夹名')
    if (problem) {
      ElMessage.warning(problem)
      await loadSqlFiles(false)
      return
    }
  }
  fileDialog.value.busy = true
  try {
    await api.updateSqlFile(f.id, { folder })
    await loadSqlFiles(false)
    ElMessage.success(folder ? `已移动到文件夹：${folder}` : '已移回未分组')
  } catch (e) {
    ElMessage.error(errorMessage(e))
    await loadSqlFiles(false)
  } finally {
    fileDialog.value.busy = false
  }
}

async function renameFolder(folder: string) {
  let next: string
  try {
    const res = await ElMessageBox.prompt('输入新的文件夹名称（其中的查询会一起移动）', '重命名文件夹', {
      inputValue: folder,
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValidator: (v: string) => sqlNameProblem(v || '', '文件夹名') || true,
    })
    next = res.value.trim()
  } catch {
    return
  }
  if (next === folder) return
  fileDialog.value.busy = true
  try {
    const res = await api.renameSqlFolder(folder, next)
    await loadSqlFiles(false)
    ElMessage.success(`已重命名文件夹：${res.folder}（${res.files} 个查询）`)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    fileDialog.value.busy = false
  }
}

async function removeFolder(folder: string) {
  try {
    await ElMessageBox.confirm(`删除文件夹「${folder}」？其中的查询会移回「未分组」，不会被删除。`, '删除文件夹', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch {
    return
  }
  fileDialog.value.busy = true
  try {
    const res = await api.deleteSqlFolder(folder)
    await loadSqlFiles(false)
    ElMessage.success(`已删除文件夹，${res.moved} 个查询移回未分组`)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    fileDialog.value.busy = false
  }
}

// 保存到 SQL 文件库：已绑定文件直接覆盖内容，未绑定按当前标签名新建；全程不弹目录选择
async function saveSqlFile() {
  const content = sql.value
  if (!content.trim()) {
    ElMessage.info('当前没有可保存的 SQL')
    return
  }
  if (fileDialog.value.saving) return
  fileDialog.value.saving = true
  try {
    if (props.tab.fileId) {
      const meta = await api.updateSqlFile(props.tab.fileId, { content })
      savedSql.value = content
      props.tab.title = meta.name
      ElMessage.success(`已保存：${meta.name}`)
      return
    }
    const name = defaultSqlFileName()
    try {
      const meta = await api.createSqlFile({ name, content })
      bindSqlFile(meta)
      savedSql.value = content
      ElMessage.success(`已保存到 SQL 文件库：${meta.name}`)
    } catch (e) {
      if (e instanceof ApiError && e.code === 'SQL_FILE_EXISTS') {
        ElMessage.warning(`已存在同名 SQL 文件「${name}」，请双击标签名重命名后再保存`)
        return
      }
      throw e
    }
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    fileDialog.value.saving = false
  }
}

async function openSavedFile(f: SqlFileMeta, execute: boolean) {
  if (fileDialog.value.busy || (execute && executing.value)) return
  if (!(await confirmReplaceEditor())) return
  fileDialog.value.busy = true
  try {
    const res = await api.readSqlFile(f.id)
    sql.value = res.content
    savedSql.value = res.content
    props.tab.fileId = res.id
    props.tab.title = res.name
    showMessages.value = false
    fileDialog.value.visible = false
    if (execute) {
      await run(false)
    } else {
      ElMessage.success(`已打开 ${res.name}`)
    }
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    fileDialog.value.busy = false
  }
}

// 文件库里重命名：同步库中文件名，并更新已绑定该文件的查询标签标题
async function renameSavedFile(f: SqlFileMeta) {
  let next: string
  try {
    const res = await ElMessageBox.prompt('输入新的文件名称', '重命名 SQL 文件', {
      inputValue: f.name,
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValidator: (v: string) => {
        const name = (v || '').trim()
        if (!name) return '请输入文件名'
        if (name.length > 120) return '文件名过长（最多 120 个字符）'
        if (/[\\/]/.test(name)) return '文件名不能包含路径分隔符'
        return true
      },
    })
    next = res.value.trim()
  } catch {
    return
  }
  if (next === f.name) return
  fileDialog.value.busy = true
  try {
    const meta = await api.updateSqlFile(f.id, { name: next })
    f.name = meta.name
    f.updatedAt = meta.updatedAt
    store.applySqlFileRename(meta.id, meta.name)
    ElMessage.success(`已重命名为：${meta.name}`)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    fileDialog.value.busy = false
  }
}

// ---------- 历史 / 收藏 ----------
const historyOpen = ref(false)
const favoritesOpen = ref(false)
const history = ref<HistoryItem[]>([])
const favorites = ref<Favorite[]>([])
const favDialog = ref({ visible: false, title: '', groupChoice: '', saving: false })
const favGroupFilter = ref('__all__')
const favGroups = computed(() => store.groupsOf('query'))
const ungroupedFavCount = computed(
  () => favorites.value.filter((f) => !f.groupId || !favGroups.value.some((g) => g.id === f.groupId)).length,
)
const favCountOf = (id: string) => favorites.value.filter((f) => f.groupId === id).length
const filteredFavorites = computed(() => {
  const flt = favGroupFilter.value
  if (flt === '__all__') return favorites.value
  if (flt === '__none__') return favorites.value.filter((f) => !f.groupId || !favGroups.value.some((g) => g.id === f.groupId))
  return favorites.value.filter((f) => f.groupId === flt)
})
function favGroupName(id?: string): string {
  if (!id) return '未分组'
  return favGroups.value.find((g) => g.id === id)?.name || '未分组'
}

async function reloadFavorites() {
  const res = await api.favorites()
  favorites.value = res.favorites || []
}

function openFavDialog() {
  favDialog.value.title = ''
  favDialog.value.groupChoice = ''
  favDialog.value.visible = true
}

async function createFavGroup() {
  try {
    const { value } = await ElMessageBox.prompt('请输入收藏分组名称', '新建收藏分组', {
      confirmButtonText: '创建',
      cancelButtonText: '取消',
      inputPlaceholder: '例如：报表查询',
      inputValidator: (v: string) => (v && v.trim() ? (v.trim().length > 40 ? '名称不能超过 40 个字符' : true) : '请输入分组名称'),
    })
    const g = await store.createGroup('query', value)
    ElMessage.success(`分组「${g.name}」已创建`)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function renameFavGroup(g: { id: string; name: string }) {
  try {
    const { value } = await ElMessageBox.prompt('请输入新的分组名称', '重命名分组', {
      confirmButtonText: '保存',
      cancelButtonText: '取消',
      inputValue: g.name,
      inputValidator: (v: string) => (v && v.trim() ? (v.trim().length > 40 ? '名称不能超过 40 个字符' : true) : '请输入分组名称'),
    })
    await store.renameGroup(g.id, value)
    ElMessage.success('分组已重命名')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function removeFavGroup(g: { id: string; name: string }) {
  try {
    await ElMessageBox.confirm(
      `删除分组「${g.name}」后，组内收藏将变为未分组（收藏不会被删除），是否继续？`,
      '删除分组',
      { confirmButtonText: '删除分组', cancelButtonText: '取消', type: 'warning' },
    )
    await store.deleteGroup(g.id)
    if (favGroupFilter.value === g.id) favGroupFilter.value = '__all__'
    await reloadFavorites()
    ElMessage.success('分组已删除')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function onFavCmd(cmd: string, f: Favorite) {
  try {
    if (cmd === 'delete') {
      await removeFavorite(f.id)
      return
    }
    if (cmd === 'rename') {
      const { value } = await ElMessageBox.prompt('请输入新的收藏标题', '重命名收藏', {
        confirmButtonText: '保存',
        cancelButtonText: '取消',
        inputValue: f.title || '',
        inputValidator: (v: string) => (v && v.trim() ? true : '标题不能为空'),
      })
      const res = await api.updateFavorite(f.id, { title: value.trim(), groupId: f.groupId || '' })
      replaceFavorite(res.favorite)
      return
    }
    if (cmd === 'ungroup') {
      const res = await api.updateFavorite(f.id, { title: f.title || '', groupId: '' })
      replaceFavorite(res.favorite)
      return
    }
    if (cmd.startsWith('move:')) {
      const gid = cmd.slice(5)
      const res = await api.updateFavorite(f.id, { title: f.title || '', groupId: gid })
      replaceFavorite(res.favorite)
      ElMessage.success(`已移动到「${favGroupName(gid)}」`)
    }
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

function replaceFavorite(nf: Favorite) {
  const idx = favorites.value.findIndex((x) => x.id === nf.id)
  if (idx >= 0) favorites.value[idx] = nf
}

async function openHistory() {
  historyOpen.value = true
  try {
    const res = await api.history()
    history.value = res.history || []
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

async function clearHistory() {
  try {
    await ElMessageBox.confirm('确定清空全部 SQL 执行历史吗？', '清空历史', { confirmButtonText: '清空', cancelButtonText: '取消', type: 'warning' })
    await api.clearHistory()
    history.value = []
    ElMessage.success('历史已清空')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function openFavorites() {
  favoritesOpen.value = true
  favGroupFilter.value = '__all__'
  try {
    await store.loadGroups()
    await reloadFavorites()
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

// resolveFavGroup 把选择/输入的分组解析为分组 ID；输入了不存在的名称时自动创建分组。
async function resolveFavGroup(): Promise<string> {
  const v = (favDialog.value.groupChoice || '').trim()
  if (!v) return ''
  const byId = favGroups.value.find((g) => g.id === v)
  if (byId) return byId.id
  const byName = favGroups.value.find((g) => g.name === v)
  if (byName) return byName.id
  const created = await store.createGroup('query', v)
  return created.id
}

async function submitFavorite() {
  if (!sql.value.trim()) return
  favDialog.value.saving = true
  try {
    const groupId = await resolveFavGroup()
    await api.addFavorite({ connectionId: connId.value, database: dbSel.value || '', groupId, title: favDialog.value.title.trim(), sql: sql.value.trim() })
    favDialog.value.visible = false
    favDialog.value.title = ''
    favDialog.value.groupChoice = ''
    favGroupFilter.value = '__all__'
    await reloadFavorites()
    ElMessage.success('已收藏')
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    favDialog.value.saving = false
  }
}

async function removeFavorite(id: string) {
  try {
    await api.deleteFavorite(id)
    favorites.value = favorites.value.filter((f) => f.id !== id)
    ElMessage.success('收藏已删除')
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function loadSql(text: string) {
  sql.value = text
  historyOpen.value = false
  favoritesOpen.value = false
  ElMessage.success('已载入编辑器')
}

// ---------- 编辑区高度拖动 ----------
let resizing = false
let startY = 0
let startH = 0
function onMove(e: MouseEvent) {
  if (!resizing) return
  const delta = e.clientY - startY
  editorHeight.value = Math.max(90, Math.min(Math.max(200, window.innerHeight - 300), startH + delta))
}
function stopResize() {
  resizing = false
  window.removeEventListener('mousemove', onMove)
  window.removeEventListener('mouseup', stopResize)
}
function startResize(e: MouseEvent) {
  resizing = true
  startY = e.clientY
  startH = editorHeight.value
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', stopResize)
}
onBeforeUnmount(stopResize)
</script>

<style scoped>
.tab-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--panel);
}
.sql-toolbar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
  flex-wrap: wrap;
}
.tool-sep {
  width: 1px;
  height: 18px;
  background: var(--border);
  margin: 0 3px;
}
.ctx-label {
  font-size: 11.5px;
  color: var(--text-3);
  margin-left: 6px;
  white-space: nowrap;
}
.editor-wrap {
  flex: none;
  min-height: 90px;
  overflow: hidden;
  background: var(--panel);
}
.splitter {
  flex: none;
  height: 5px;
  cursor: row-resize;
  background: var(--panel-2);
  border-top: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
  position: relative;
}
.splitter:hover,
.splitter:active {
  background: var(--accent-soft);
}
.result-area {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--panel);
}
.result-tabs {
  flex: none;
  display: flex;
  align-items: center;
  gap: 2px;
  height: 34px;
  padding: 0 8px;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
  overflow-x: auto;
}
.rtab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 10px;
  border-radius: 5px;
  font-size: 12px;
  color: var(--text-2);
  cursor: pointer;
  white-space: nowrap;
  flex: none;
}
.rtab:hover {
  background: var(--panel-3);
  color: var(--text);
}
.rtab.active {
  background: var(--panel);
  color: var(--text);
  font-weight: 600;
  box-shadow: var(--shadow-sm);
}
.rtab .el-icon {
  font-size: 13px;
}
.run-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  color: var(--text-3);
  white-space: nowrap;
  padding-left: 10px;
}
.meta-err {
  color: var(--danger);
  font-weight: 600;
}
.result-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.res-banner {
  flex: none;
  margin: 8px 10px 0;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
  min-width: 0;
}
.result-toolbar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
}
.rmeta {
  font-size: 12px;
  color: var(--text-2);
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.rmeta b {
  color: var(--text);
}
.result-grid {
  flex: 1;
  min-height: 0;
  border-top: 1px solid var(--border);
}
.exec-result {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 20px 18px;
}
.ok-icon {
  font-size: 26px;
  color: var(--success);
  flex: none;
}
.exec-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.exec-title {
  font-size: 14px;
  font-weight: 600;
}
.exec-sub {
  font-size: 12.5px;
  color: var(--text-2);
}
.exec-sql {
  margin: 4px 0 0;
  padding: 9px 11px;
  border-radius: var(--radius);
  background: var(--panel-3);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 150px;
  overflow: auto;
  color: var(--text-2);
}
.messages {
  flex: 1;
  overflow: auto;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.msg-item {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 8px 10px;
  background: var(--panel-2);
}
.msg-item.clickable {
  cursor: pointer;
}
.msg-item.clickable:hover {
  border-color: var(--accent-border);
}
.msg-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}
.msg-text {
  color: var(--text-2);
}
.msg-link {
  margin-left: auto;
  color: var(--accent);
  font-size: 12px;
}
.msg-sql {
  margin: 6px 0 0;
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-2);
  white-space: pre-wrap;
  word-break: break-word;
}
.msg-total {
  font-size: 11.5px;
  color: var(--text-3);
  padding: 2px 2px 6px;
}
.quick-entry {
  color: var(--accent);
  border-color: var(--accent-border);
  background: var(--accent-soft);
}
.quick-entry:hover:not(:disabled) {
  background: var(--accent-soft);
  border-color: var(--accent);
}
.empty-quick {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 6px;
  max-width: 560px;
}
.quick-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 12px;
  border-radius: 15px;
  border: 1px solid var(--border);
  background: var(--panel);
  color: var(--text-2);
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 0.14s, color 0.14s, background 0.14s, transform 0.14s;
}
.quick-chip:hover {
  color: var(--accent);
  border-color: var(--accent-border);
  background: var(--accent-soft);
  transform: translateY(-1px);
}
.quick-chip .el-icon {
  font-size: 14px;
}
.quick-chip.more {
  border-style: dashed;
  color: var(--text-3);
}
.big-ic {
  font-size: 34px;
  color: var(--text-3);
  opacity: 0.7;
}
.spinner {
  width: 13px;
  height: 13px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  display: inline-block;
}
.spinner.sm {
  width: 11px;
  height: 11px;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
/* 抽屉 */
.drawer-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.drawer-tools {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-bottom: 4px;
}
.fav-groups {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 2px 0 4px;
}
.fav-chip-wrap {
  display: inline-flex;
  align-items: center;
  gap: 1px;
}
.fav-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 9px;
  height: 24px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: var(--panel);
  color: var(--text-2);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.fav-chip:hover {
  border-color: var(--border-strong);
  color: var(--text);
}
.fav-chip.active {
  border-color: var(--accent-border);
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}
.fav-chip .cnt {
  font-size: 11px;
  color: var(--text-3);
  font-weight: 400;
}
.fav-chip.active .cnt {
  color: var(--accent);
}
.fav-chip-wrap .icon-btn {
  opacity: 0.55;
}
.fav-chip-wrap:hover .icon-btn {
  opacity: 1;
}
.drawer-empty {
  padding: 30px 10px;
  text-align: center;
  color: var(--text-3);
  font-size: 12.5px;
}
.hist-item {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 8px 10px;
  cursor: pointer;
  background: var(--panel-2);
}
.hist-item:hover {
  border-color: var(--accent-border);
  background: var(--accent-soft);
}
.hist-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
}
.fav-title {
  font-weight: 600;
  font-size: 12.5px;
  color: var(--text);
  min-width: 0;
}
.hist-sql {
  margin: 6px 0 0;
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-2);
  white-space: pre-wrap;
  word-break: break-word;
}
.fav-preview {
  margin: 0;
  width: 100%;
  padding: 8px 10px;
  border-radius: var(--radius);
  background: var(--panel-3);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 180px;
  overflow: auto;
}
/* SQL 文件库对话框 */
.file-dialog {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.file-list {
  height: 264px;
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
}
.folder-group {
  border-bottom: 1px solid var(--border);
}
.folder-group:last-child {
  border-bottom: none;
}
.folder-head {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  background: var(--panel-3);
  font-size: 12px;
  cursor: pointer;
  user-select: none;
}
.folder-head:hover .folder-name {
  color: var(--accent);
}
.folder-caret {
  flex: none;
  font-size: 11px;
  color: var(--text-3);
  transition: transform 0.12s;
}
.folder-caret.open {
  transform: rotate(90deg);
}
.folder-ic {
  flex: none;
  font-size: 13px;
  color: var(--accent);
}
.folder-name {
  min-width: 0;
  font-weight: 550;
  color: var(--text);
}
.folder-count {
  flex: none;
  padding: 0 6px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
  color: var(--text-3);
  font-size: 10.5px;
  line-height: 16px;
}
.folder-head .icon-btn {
  width: 24px;
  height: 24px;
}
.file-row {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 10px;
  border-bottom: 1px solid var(--border);
  font-size: 12.5px;
}
.file-row.in-folder {
  padding-left: 26px;
}
.file-row:last-child {
  border-bottom: none;
}
.file-row:hover {
  background: var(--panel-3);
}
.file-row.current {
  background: var(--accent-soft);
}
.file-folder-select {
  flex: none;
  width: 108px;
}
.file-folder-select :deep(.el-select__wrapper) {
  min-height: 24px;
  padding: 0 6px;
  font-size: 12px;
}
.file-ic {
  flex: none;
  font-size: 14px;
  color: var(--text-3);
}
.file-name {
  flex: 1;
  min-width: 0;
  color: var(--text);
}
.file-meta {
  flex: none;
  font-size: 11.5px;
  color: var(--text-3);
  white-space: nowrap;
}
.file-meta.size {
  width: 62px;
  text-align: right;
}
.file-ops {
  flex: none;
  display: flex;
  justify-content: flex-end;
  gap: 4px;
  width: 158px;
}
.file-hint {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 100%;
  min-height: 140px;
  padding: 16px;
  color: var(--text-3);
  font-size: 12.5px;
  text-align: center;
}
.file-hint.err {
  color: var(--danger);
}
.file-tip {
  font-size: 11.5px;
  color: var(--text-3);
}
</style>
