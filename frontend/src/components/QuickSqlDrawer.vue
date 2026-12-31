<template>
  <el-drawer
    v-model="visible"
    class="quick-sql-drawer"
    size="min(860px, 100vw)"
    :with-header="false"
    append-to-body
    @closed="onClosed"
  >
    <div class="qs-shell" @keydown.ctrl.enter.prevent="execute" @keydown.meta.enter.prevent="execute">
      <header class="qs-head">
        <div class="qs-mark"><el-icon><Notebook /></el-icon></div>
        <div class="qs-head-main">
          <div class="qs-title">常用语句</div>
          <div class="qs-sub">{{ engine === 'redis' ? '选一个 Redis 命令模板，填好参数，直接执行 — 不用记命令语法' : '选一个模板，填好参数，直接执行 — 不用记 SQL 语法' }}</div>
        </div>
        <div v-if="conn" class="qs-ctx">
          <span class="tag" :class="store.modeClass(conn.accessMode)">{{ store.modeLabel(conn.accessMode) }}模式</span>
          <span class="tag qs-ctx-conn" :title="conn.name">{{ conn.name }}</span>
          <span v-if="execDb" class="tag accent"><el-icon><Coin /></el-icon>{{ engine === 'redis' ? `db${execDb}` : execDb }}</span>
        </div>
        <button class="icon-btn" title="关闭（Esc）" @click="visible = false"><el-icon><Close /></el-icon></button>
      </header>

      <div class="qs-body">
        <!-- 左侧：分类 + 模板列表 -->
        <aside class="qs-side">
          <div class="qs-search">
            <el-input v-model="search" :placeholder="engine === 'redis' ? '搜索模板，如 扫描 / 哈希 / 慢日志' : '搜索模板，如 账号 / 索引 / 表'" clearable size="small">
              <template #prefix><el-icon><Search /></el-icon></template>
            </el-input>
          </div>
          <div class="qs-groups">
            <div v-if="searching" class="qs-list-label">搜索结果 · {{ searchCount }}</div>
            <section
              v-for="g in displayedGroups"
              :key="g.cat.id"
              class="qs-group"
              :class="['ac-' + g.cat.id, { expanded: groupOpen(g.cat.id), current: tpl?.category === g.cat.id }]"
            >
              <component
                :is="searching ? 'div' : 'button'"
                class="qs-group-head"
                :class="{ static: searching }"
                :type="searching ? undefined : 'button'"
                :aria-expanded="searching ? undefined : groupOpen(g.cat.id)"
                @click="!searching && toggleGroup(g.cat.id)"
              >
                <span class="qs-cat-ic"><el-icon><component :is="ICONS[g.cat.icon]" /></el-icon></span>
                <span class="qs-cat-txt">
                  <b>{{ g.cat.title }}</b>
                  <small>{{ g.cat.desc }}</small>
                </span>
                <span class="qs-cat-cnt">{{ g.items.length }}</span>
                <el-icon class="qs-group-chev"><ArrowDown /></el-icon>
              </component>
              <div v-show="groupOpen(g.cat.id)" class="qs-group-body">
                <div class="qs-group-label">
                  <span class="qs-group-dot"></span>{{ g.cat.title }}
                </div>
                <button
                  v-for="t in g.items"
                  :key="t.id"
                  class="qs-card"
                  :class="{ active: t.id === selectedId }"
                  @click="select(t.id)"
                >
                  <span class="qs-card-ic"><el-icon><component :is="ICONS[t.icon] || ICONS.Document" /></el-icon></span>
                  <span class="qs-card-txt">
                    <span class="qs-card-title">
                      {{ t.title }}
                      <span v-if="t.danger" class="qs-flag danger">高危</span>
                      <span v-else-if="t.readonly" class="qs-flag">只读</span>
                    </span>
                    <span class="qs-card-desc">{{ t.desc }}</span>
                  </span>
                </button>
              </div>
            </section>
            <div v-if="searching && !displayedGroups.length" class="qs-empty-side">没有找到匹配「{{ search.trim() }}」的模板</div>
          </div>
        </aside>

        <!-- 右侧：参数 + 预览 + 操作 -->
        <section v-if="tpl" class="qs-main">
          <div ref="mainScrollEl" class="qs-main-scroll">
            <div class="qs-main-head">
              <span class="qs-main-ic" :class="'ac-' + tpl.category">
                <el-icon><component :is="ICONS[tpl.icon] || ICONS.Document" /></el-icon>
              </span>
              <div class="qs-main-title">
                <h3>{{ tpl.title }}</h3>
                <p>{{ tpl.desc }}</p>
              </div>
              <span v-if="tpl.requires === 'admin'" class="tag warning">仅管理模式</span>
              <span v-else-if="tpl.requires === 'normal'" class="tag accent">需普通及以上</span>
              <span v-else class="tag success">只读可用</span>
            </div>

            <el-form v-if="tpl.fields.length" class="qs-form" label-position="top" @submit.prevent>
              <div class="qs-grid">
                <div
                  v-for="f in visibleFields"
                  :key="f.key"
                  class="qs-field"
                  :class="{ wide: f.wide || f.type === 'textarea' || f.type === 'switch' }"
                >
                  <label class="qs-label" :for="`qs-${f.key}`">
                    {{ f.label }}<span v-if="f.required" class="req">*</span>
                  </label>
                  <el-input
                    v-if="!f.type || f.type === 'text' || f.type === 'password'"
                    :id="`qs-${f.key}`"
                    v-model="values[f.key]"
                    :type="f.type === 'password' ? 'password' : 'text'"
                    :show-password="f.type === 'password'"
                    :placeholder="f.placeholder"
                    :disabled="executing"
                    spellcheck="false"
                    @keyup.enter="execute"
                  >
                    <template v-if="f.regen" #append>
                      <button class="qs-regen" type="button" title="重新生成随机密码" @click="regenPassword(f.key)">
                        <el-icon><Refresh /></el-icon>
                      </button>
                    </template>
                  </el-input>
                  <el-select
                    v-else-if="f.type === 'select'"
                    v-model="values[f.key]"
                    :placeholder="f.placeholder || '请选择'"
                    :disabled="executing"
                    style="width: 100%"
                  >
                    <el-option v-for="o in optionsOf(f)" :key="o.value" :label="o.label" :value="o.value" />
                  </el-select>
                  <el-select
                    v-else-if="f.type === 'multiselect'"
                    v-model="values[f.key]"
                    multiple
                    collapse-tags
                    collapse-tags-tooltip
                    :max-collapse-tags="5"
                    :placeholder="f.placeholder || '请选择'"
                    :disabled="executing"
                    style="width: 100%"
                  >
                    <el-option v-for="o in optionsOf(f)" :key="o.value" :label="o.label" :value="o.value" />
                  </el-select>
                  <el-input
                    v-else-if="f.type === 'textarea'"
                    :id="`qs-${f.key}`"
                    v-model="values[f.key]"
                    type="textarea"
                    :rows="8"
                    resize="vertical"
                    :placeholder="f.placeholder"
                    :disabled="executing"
                    spellcheck="false"
                    class="qs-textarea"
                  />
                  <el-switch v-else-if="f.type === 'switch'" v-model="values[f.key]" :disabled="executing" />
                  <div v-if="errors[f.key]" class="qs-err">{{ errors[f.key] }}</div>
                  <div v-else-if="f.hint" class="qs-hint">{{ f.hint }}</div>
                </div>
              </div>
            </el-form>
            <div v-else class="qs-no-params">
              <el-icon><CircleCheck /></el-icon>
              此模板无需参数，点击下方「直接执行」即可
            </div>

            <div class="qs-preview">
              <div class="qs-preview-head">
                <span class="qs-preview-title"><el-icon><Document /></el-icon>{{ engine === 'redis' ? '命令预览' : 'SQL 预览' }}</span>
                <span class="qs-preview-meta">{{ stmtCount }} 条{{ engine === 'redis' ? '命令' : '语句' }}</span>
                <span class="spacer"></span>
                <button class="btn sm ghost" :disabled="!sql" :title="engine === 'redis' ? '复制命令' : '复制 SQL'" @click="copySql">
                  <el-icon><CopyDocument /></el-icon>复制
                </button>
              </div>
              <pre class="qs-code"><code><span v-for="(t, i) in sqlTokens" :key="i" :class="t.cls">{{ t.text }}</span></code></pre>
            </div>

            <transition name="qs-slide">
              <div v-if="result" class="qs-result" :class="result.ok ? 'ok' : 'bad'">
                <div class="qs-res-head">
                  <el-icon><CircleCheck v-if="result.ok" /><CircleClose v-else /></el-icon>
                  <b>{{ result.ok ? '执行成功' : '执行失败' }}</b>
                  <span v-if="result.elapsedMs !== undefined" class="dim">耗时 {{ formatDuration(result.elapsedMs) }}</span>
                  <span class="spacer"></span>
                  <span class="dim">{{ result.at }}</span>
                  <button class="icon-btn sm" title="关闭结果" @click="result = null"><el-icon><Close /></el-icon></button>
                </div>
                <div v-if="result.error" class="qs-res-err">{{ result.error }}</div>
                <pre v-if="result.replyText" class="qs-res-reply">{{ result.replyText }}</pre>
                <div v-for="(r, i) in result.items" :key="i" class="qs-res-item">
                  <span class="tag" :class="r.kind === 'rows' ? 'accent' : 'success'">
                    {{ r.type || (r.kind === 'rows' ? 'SELECT' : 'OK') }}
                  </span>
                  <span class="qs-res-msg">{{ r.message }}</span>
                  <span class="dim">{{ formatDuration(r.elapsedMs) }}</span>
                </div>
                <div v-for="(w, i) in result.warnings" :key="'w' + i" class="qs-res-warn">
                  <el-icon><Warning /></el-icon>{{ w }}
                </div>
              </div>
            </transition>
          </div>

          <footer class="qs-actions">
            <div class="qs-actions-tip" :class="{ warn: !allowed || !!firstError }">
              <template v-if="!allowed">
                当前为「{{ store.modeLabel(connMode) }}模式」，此模板需要「{{ REQUIRE_LABEL[tpl.requires] }}」，可切换权限或插入编辑器
              </template>
              <template v-else-if="firstError">请先补全：{{ firstError }}</template>
              <template v-else-if="tpl.danger">高危操作：执行前会再次确认</template>
              <template v-else>Ctrl/⌘ + Enter 直接执行</template>
            </div>
            <span class="spacer"></span>
            <button v-if="engine === 'mysql'" class="btn" :disabled="!sql || executing" title="写入 SQL 编辑器后再执行" @click="insertToEditor">
              <el-icon><EditPen /></el-icon>插入编辑器
            </button>
            <button class="btn primary qs-run" :disabled="!canRun || executing" :title="runTitle" @click="execute">
              <span v-if="executing" class="spinner sm"></span>
              <el-icon v-else><CaretRight /></el-icon>
              {{ executing ? '执行中…' : tpl.danger ? '确认并执行' : '直接执行' }}
            </button>
          </footer>
        </section>
        <section v-else class="qs-main qs-main-empty">
          <div class="qs-empty-panel">
            <span class="qs-empty-mark"><el-icon><Notebook /></el-icon></span>
            <h3>从左侧选择一条常用语句</h3>
            <p>展开分组后点击模板，这里会显示参数表单、{{ engine === 'redis' ? '命令' : 'SQL' }}预览与执行结果。</p>
          </div>
        </section>
      </div>
    </div>
  </el-drawer>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch, type Component } from 'vue'
import {
  ArrowDown, Brush, CaretRight, CircleCheck, CircleClose, Close, Coin, Connection, CopyDocument, Delete, Document,
  DocumentAdd, Edit, EditPen, Files, FolderAdd, Grid, Histogram, Key, List, Lock, Monitor, Notebook,
  Odometer, Plus, Refresh, Search, Setting, Tools, Unlock, User, UserFilled, View, Warning,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import { copyText, formatDuration } from '@/utils/format'
import {
  REQUIRE_LABEL, categoriesForEngine, findTemplate, initialValues, modeAllows, optionsOf, randomPassword,
  templateEngine, templatesForEngine, tokenizeSql, validateFields,
  type QuickSqlCategoryId, type QuickSqlEngine, type QuickSqlField, type QuickSqlTemplate,
} from '@/utils/quickSql'
import { isRedisWriteCommand, replyToText } from '@/utils/redis'
import type { ExecResult } from '@/types'

const ICONS: Record<string, Component> = {
  Brush, Connection, CopyDocument, Coin, Delete, Document, DocumentAdd, Edit, EditPen, Files, FolderAdd, Grid,
  Histogram, Key, List, Lock, Monitor, Odometer, Plus, Refresh, Search, Setting, Tools, Unlock, User, UserFilled,
  View,
}

interface RunResult {
  ok: boolean
  error?: string
  warnings: string[]
  items: ExecResult[]
  /** Redis 命令回复的文本化结果 */
  replyText?: string
  elapsedMs?: number
  at: string
}

const visible = computed({
  get: () => store.state.quickSql.visible,
  set: (v: boolean) => {
    if (!v) store.closeQuickSql()
  },
})

// 面板跟随当前标签页的数据源与库；没有对应标签页时使用当前激活连接。
const connId = computed(() => {
  const tab = store.activeTab.value
  if (tab && (tab.type === 'sql' || tab.type === 'redis')) return tab.connId
  return store.state.activeConnId
})
const conn = computed(() => store.state.connections.find((c) => c.id === connId.value) || null)
const engine = computed<QuickSqlEngine>(() => (store.connEngine(connId.value) === 'redis' ? 'redis' : 'mysql'))
const execDb = computed(() => {
  const s = store.state
  const tab = store.activeTab.value
  if (tab && tab.type === 'sql') {
    if (tab.connId === s.activeConnId && s.activeDb) return s.activeDb
    return tab.db || s.quickSql.db || ''
  }
  if (tab && tab.type === 'redis') return tab.db || s.quickSql.db || '0'
  if (engine.value === 'redis') return s.activeDb || s.quickSql.db || '0'
  return s.activeDb || s.quickSql.db || ''
})
const connMode = computed(() => store.connMode(connId.value))

const search = ref('')
// 手风琴分组：默认全部收起，同一时刻最多展开一个；展开的分组用组色容器标出归属
const expandedGroup = ref<QuickSqlCategoryId | null>(null)
const selectedId = ref('')
const values = ref<Record<string, any>>({})
const mainScrollEl = ref<HTMLElement | null>(null)
const executing = ref(false)
const result = ref<RunResult | null>(null)

const tpl = computed<QuickSqlTemplate | null>(() => {
  const t = selectedId.value ? findTemplate(selectedId.value) : undefined
  return t && templateEngine(t) === engine.value ? t : null
})
const searching = computed(() => !!search.value.trim())
const groups = computed(() => {
  const list = templatesForEngine(engine.value)
  return categoriesForEngine(engine.value).map((cat) => ({ cat, items: list.filter((t) => t.category === cat.id) }))
})
// 非搜索时展示全部有模板的分组（可用折叠状态控制），搜索时只展示命中模板的分组并全部展开
const displayedGroups = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return groups.value.filter((g) => g.items.length)
  return groups.value
    .map((g) => ({
      cat: g.cat,
      items: g.items.filter((t) => `${t.title} ${t.desc} ${t.keywords || ''} ${t.id}`.toLowerCase().includes(q)),
    }))
    .filter((g) => g.items.length)
})
const searchCount = computed(() => displayedGroups.value.reduce((n, g) => n + g.items.length, 0))
function isGroupExpanded(id: QuickSqlCategoryId): boolean {
  return expandedGroup.value === id
}
function groupOpen(id: QuickSqlCategoryId): boolean {
  return searching.value || isGroupExpanded(id)
}
function toggleGroup(id: QuickSqlCategoryId) {
  expandedGroup.value = expandedGroup.value === id ? null : id
}
const visibleFields = computed<QuickSqlField[]>(() => tpl.value?.fields || [])
const errors = computed<Record<string, string>>(() => (tpl.value ? validateFields(tpl.value, values.value) : {}))
const firstError = computed(() => {
  const t = tpl.value
  if (!t) return ''
  for (const f of t.fields) {
    if (errors.value[f.key]) return errors.value[f.key]
  }
  return ''
})
const sql = computed(() => {
  const t = tpl.value
  if (!t) return ''
  try {
    return t.build(values.value, { db: execDb.value }).trim()
  } catch {
    return ''
  }
})
const sqlTokens = computed(() => (engine.value === 'redis' ? [{ cls: '', text: sql.value }] : tokenizeSql(sql.value)))
const stmtCount = computed(() => {
  if (engine.value === 'redis') return sql.value ? 1 : 0
  return sql.value.split(';').map((s) => s.trim()).filter(Boolean).length
})
const allowed = computed(() => !!tpl.value && modeAllows(connMode.value, tpl.value.requires))
const canRun = computed(() => !!conn.value && !!tpl.value && !firstError.value && allowed.value && !!sql.value)
const runTitle = computed(() => {
  const t = tpl.value
  if (!conn.value) return '请先选择数据源'
  if (!t) return '请选择模板'
  if (!allowed.value) return `当前权限模式不足，需要${REQUIRE_LABEL[t.requires]}`
  if (firstError.value) return firstError.value
  return t.danger ? '确认后执行' : '直接执行'
})

function resetValues() {
  const t = tpl.value
  values.value = t ? { ...initialValues(t, { db: execDb.value }) } : {}
}

function select(id: string) {
  const t = findTemplate(id)
  if (!t || templateEngine(t) !== engine.value) return
  selectedId.value = id
  expandedGroup.value = t.category
  result.value = null
  resetValues()
  nextTick(() => mainScrollEl.value?.scrollTo({ top: 0 }))
}

function regenPassword(key: string) {
  values.value[key] = randomPassword()
}

function onClosed() {
  executing.value = false
  result.value = null
  search.value = ''
  expandedGroup.value = null
}

// 打开面板：带模板预设时定位到该模板并展开所属分组；普通打开默认全部收起
function openWithPreset(preset: string) {
  search.value = ''
  result.value = null
  const target = preset ? findTemplate(preset) : undefined
  if (target && templateEngine(target) === engine.value) {
    selectedId.value = target.id
    expandedGroup.value = target.category
    resetValues()
    return
  }
  selectedId.value = ''
  expandedGroup.value = null
  values.value = {}
}

watch(engine, () => {
  search.value = ''
  result.value = null
  if (!tpl.value) {
    selectedId.value = ''
    values.value = {}
  }
  if (expandedGroup.value && !groups.value.some((g) => g.cat.id === expandedGroup.value)) {
    expandedGroup.value = null
  }
})

watch(
  () => store.state.quickSql.seq,
  () => {
    openWithPreset(store.state.quickSql.template)
  },
)
if (store.state.quickSql.visible) openWithPreset(store.state.quickSql.template)

async function copySql() {
  if (!sql.value) return
  if (await copyText(sql.value)) ElMessage.success(engine.value === 'redis' ? '命令已复制' : 'SQL 已复制')
  else ElMessage.error('复制失败，请手动选择复制')
}

function insertToEditor() {
  if (!sql.value || engine.value !== 'mysql') return
  store.openSqlWithText(connId.value, execDb.value, sql.value)
  store.closeQuickSql()
  ElMessage.success('已插入 SQL 编辑器，可继续修改后执行')
}

async function execute() {
  if (!canRun.value || executing.value || !tpl.value) return
  const t = tpl.value
  const text = sql.value
  if (t.danger) {
    try {
      await ElMessageBox.confirm(
        `即将执行「${t.title}」：${t.desc}。请确认目标对象无误，执行后不可恢复。`,
        '高危操作确认',
        { confirmButtonText: '确认执行', cancelButtonText: '取消', type: 'warning', confirmButtonClass: 'el-button--danger' },
      )
    } catch {
      return
    }
  }
  const qid = `${engine.value === 'redis' ? 'r' : 'q'}_${Date.now()}_${Math.random().toString(36).slice(2, 9)}`
  const started = Date.now()
  const now = () => new Date().toLocaleTimeString('zh-CN', { hour12: false })
  executing.value = true
  result.value = null
  try {
    if (engine.value === 'redis') {
      const res = await api.redisExec({
        queryId: qid,
        connectionId: connId.value,
        db: execDb.value,
        command: text,
        timeoutMs: 30000,
      })
      const errMsg = res.error?.message || (res.reply?.type === 'error' ? res.reply.text || '执行失败' : '')
      result.value = {
        ok: !errMsg,
        error: errMsg || undefined,
        warnings: [],
        items: [],
        replyText: res.reply && res.reply.type !== 'error' ? replyToText(res.reply) : undefined,
        elapsedMs: res.elapsedMs,
        at: now(),
      }
      if (errMsg) {
        ElMessage.error(errMsg)
      } else {
        ElMessage.success(t.readonly ? '查询完成' : '执行成功')
        if (isRedisWriteCommand(text.trim().split(/\s+/)[0])) store.bumpRedis()
      }
      return
    }
    const res = await api.query({
      queryId: qid,
      connectionId: connId.value,
      database: execDb.value,
      sql: text,
      maxRows: 500,
      timeoutMs: 30000,
    })
    result.value = {
      ok: !res.error,
      error: res.error?.message,
      warnings: res.warnings || [],
      items: res.results || [],
      elapsedMs: res.elapsedMs,
      at: now(),
    }
    if (res.error) {
      ElMessage.error(res.error.message)
    } else {
      ElMessage.success(t.readonly ? '查询完成' : '执行成功')
      if (!t.readonly) await refreshSchema()
    }
  } catch (e) {
    const msg = errorMessage(e)
    result.value = { ok: false, error: msg, warnings: [], items: [], elapsedMs: Date.now() - started, at: now() }
    ElMessage.error(msg)
  } finally {
    executing.value = false
  }
}

async function refreshSchema() {
  const cid = connId.value
  if (!cid || cid !== store.state.activeConnId) return
  const db = execDb.value
  try {
    await store.loadDatabases(cid)
    if (db && store.state.objects[store.objKey(cid, db)]) await store.refreshObjects(db, cid)
  } catch {
    /* 刷新架构失败不影响执行结果展示 */
  }
}
</script>

<style scoped>
.quick-sql-drawer :deep(.el-drawer__body) {
  padding: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.qs-shell {
  --c: var(--accent);
  --c-soft: var(--accent-soft);
  --sq-k: #2f6feb;
  --sq-i: #0e8a6a;
  --sq-s: #b45309;
  --sq-n: #7c3aed;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--panel);
  color: var(--text);
}
.ac-account {
  --c: #2f6feb;
  --c-soft: rgba(47, 111, 235, 0.12);
}
.ac-database {
  --c: #0e8a6a;
  --c-soft: rgba(14, 138, 106, 0.13);
}
.ac-table {
  --c: #b45309;
  --c-soft: rgba(180, 83, 9, 0.14);
}
.ac-dml {
  --c: #0f766e;
  --c-soft: rgba(15, 118, 110, 0.12);
}
.ac-ddl {
  --c: #be123c;
  --c-soft: rgba(190, 18, 60, 0.11);
}
.ac-diagnose {
  --c: #7c3aed;
  --c-soft: rgba(124, 58, 237, 0.13);
}
.ac-redis-browse {
  --c: #0e7490;
  --c-soft: rgba(14, 116, 144, 0.12);
}
.ac-redis-data {
  --c: #b91c1c;
  --c-soft: rgba(185, 28, 28, 0.11);
}
.ac-redis-admin {
  --c: #4f46e5;
  --c-soft: rgba(79, 70, 229, 0.12);
}
:global(html.dark) .qs-shell {
  --sq-k: #7aa7ff;
  --sq-i: #4cc9a0;
  --sq-s: #f0a63a;
  --sq-n: #b794ff;
}
:global(html.dark) .qs-shell .ac-account {
  --c: #7aa7ff;
  --c-soft: rgba(122, 167, 255, 0.16);
}
:global(html.dark) .qs-shell .ac-database {
  --c: #4cc9a0;
  --c-soft: rgba(76, 201, 160, 0.15);
}
:global(html.dark) .qs-shell .ac-table {
  --c: #f0a63a;
  --c-soft: rgba(240, 166, 58, 0.16);
}
:global(html.dark) .qs-shell .ac-dml {
  --c: #2dd4bf;
  --c-soft: rgba(45, 212, 191, 0.15);
}
:global(html.dark) .qs-shell .ac-ddl {
  --c: #fb7185;
  --c-soft: rgba(251, 113, 133, 0.15);
}
:global(html.dark) .qs-shell .ac-diagnose {
  --c: #b794ff;
  --c-soft: rgba(183, 148, 255, 0.16);
}
:global(html.dark) .qs-shell .ac-redis-browse {
  --c: #4cc9e8;
  --c-soft: rgba(76, 201, 232, 0.15);
}
:global(html.dark) .qs-shell .ac-redis-data {
  --c: #f87171;
  --c-soft: rgba(248, 113, 113, 0.15);
}
:global(html.dark) .qs-shell .ac-redis-admin {
  --c: #a5b4fc;
  --c-soft: rgba(165, 180, 252, 0.16);
}

/* ===== 头部 ===== */
.qs-head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--border);
  background: linear-gradient(135deg, var(--panel) 0%, var(--panel-2) 100%);
}
.qs-mark {
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 9px;
  display: grid;
  place-items: center;
  font-size: 18px;
  color: #fff;
  background: linear-gradient(135deg, var(--accent), #7c5cff);
  box-shadow: 0 4px 12px -4px var(--accent-border);
}
.qs-head-main {
  min-width: 0;
}
.qs-title {
  font-size: 15px;
  font-weight: 700;
  letter-spacing: 0.2px;
  line-height: 1.3;
}
.qs-sub {
  font-size: 11.5px;
  color: var(--text-3);
  margin-top: 1px;
}
.qs-ctx {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  justify-content: flex-end;
  min-width: 0;
}
.qs-ctx-conn {
  max-width: 150px;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* ===== 主体 ===== */
.qs-body {
  flex: 1;
  min-height: 0;
  display: flex;
}
.qs-side {
  width: 268px;
  flex: none;
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-right: 1px solid var(--border);
  background: var(--panel-2);
}
.qs-search {
  padding: 10px 10px 6px;
}
.qs-groups {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 8px 12px;
  border-top: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.qs-group {
  border-radius: 10px;
  transition: background 0.15s, box-shadow 0.15s;
}
.qs-group-head {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  color: var(--text-2);
  cursor: pointer;
  text-align: left;
  transition: background 0.12s, color 0.12s, border-color 0.12s;
}
.qs-group-head:hover {
  background: var(--panel-3);
  color: var(--text);
}
.qs-group-head.static {
  cursor: default;
}
.qs-group-head.static:hover {
  background: transparent;
  color: var(--text-2);
}
.qs-group.current .qs-group-head {
  background: var(--panel);
  border-color: var(--border);
  color: var(--text);
  box-shadow: var(--shadow-sm);
}
/* 展开的分组用组色底 + 左侧色条包裹标题与卡片，明确归属关系 */
.qs-group.expanded {
  background: var(--c-soft);
  box-shadow: inset 3px 0 0 var(--c);
}
.qs-group.expanded .qs-group-head,
.qs-group.expanded .qs-group-head:hover {
  background: transparent;
  border-color: transparent;
  box-shadow: none;
  color: var(--text);
}
.qs-group.expanded .qs-cat-ic {
  background: var(--c);
  color: #fff;
}
.qs-group.expanded .qs-cat-cnt {
  color: var(--c);
  background: var(--panel);
}
.qs-group-chev {
  flex: none;
  font-size: 12px;
  color: var(--text-3);
  transform: rotate(-90deg);
  transition: transform 0.15s ease;
}
.qs-group.expanded .qs-group-chev {
  transform: rotate(0deg);
}
.qs-group-head.static .qs-group-chev {
  display: none;
}
.qs-group-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0 4px 0 9px;
  padding: 4px 0 8px 8px;
  border-left: 2px solid var(--c);
}
.qs-group-label {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 1px 7px 1px 6px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 600;
  line-height: 16px;
  letter-spacing: 0.2px;
  color: var(--c);
  background: var(--panel);
}
.qs-group-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--c);
}
.qs-cat-ic {
  width: 24px;
  height: 24px;
  flex: none;
  border-radius: 6px;
  display: grid;
  place-items: center;
  font-size: 14px;
  color: var(--c);
  background: var(--c-soft);
}
.qs-cat-txt {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 1px;
}
.qs-cat-txt b {
  font-size: 12.5px;
  font-weight: 600;
}
.qs-cat-txt small {
  font-size: 10.5px;
  color: var(--text-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.qs-cat-cnt {
  margin-left: auto;
  flex: none;
  min-width: 18px;
  height: 16px;
  line-height: 16px;
  padding: 0 5px;
  border-radius: 8px;
  font-size: 10.5px;
  text-align: center;
  color: var(--text-3);
  background: var(--panel-3);
}
.qs-group.current .qs-cat-cnt {
  color: var(--c);
  background: var(--c-soft);
}
.qs-list-label {
  font-size: 10.5px;
  color: var(--text-3);
  padding: 0 2px 2px;
  letter-spacing: 0.3px;
}
.qs-card {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 8px 9px;
  border: 1px solid transparent;
  border-radius: 9px;
  background: var(--panel);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.14s, box-shadow 0.14s, transform 0.14s;
}
.qs-card:hover {
  border-color: var(--border-strong);
  transform: translateY(-1px);
  box-shadow: var(--shadow-sm);
}
.qs-card.active {
  border-color: var(--c);
  box-shadow: 0 0 0 1px var(--c) inset, 0 5px 14px -8px var(--c);
}
.qs-card-ic {
  width: 26px;
  height: 26px;
  flex: none;
  border-radius: 7px;
  display: grid;
  place-items: center;
  font-size: 14px;
  color: var(--c);
  background: var(--c-soft);
  transition: background 0.14s, color 0.14s;
}
.qs-card.active .qs-card-ic {
  background: var(--c);
  color: #fff;
}
.qs-card-txt {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.qs-card-title {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
  line-height: 1.35;
}
.qs-flag {
  font-size: 10px;
  font-weight: 500;
  line-height: 15px;
  padding: 0 4px;
  border-radius: 3px;
  background: var(--panel-3);
  color: var(--text-3);
  flex: none;
}
.qs-flag.danger {
  background: var(--danger-soft);
  color: var(--danger);
}
.qs-card-desc {
  font-size: 11px;
  line-height: 1.45;
  color: var(--text-3);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.qs-empty-side {
  padding: 26px 8px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}

/* ===== 右侧 ===== */
.qs-main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--panel);
}
.qs-main-empty {
  align-items: center;
  justify-content: center;
}
.qs-empty-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  max-width: 340px;
  padding: 24px;
  text-align: center;
}
.qs-empty-mark {
  width: 46px;
  height: 46px;
  margin-bottom: 4px;
  border-radius: 13px;
  display: grid;
  place-items: center;
  font-size: 22px;
  color: var(--accent);
  background: var(--accent-soft);
}
.qs-empty-panel h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 650;
  color: var(--text);
}
.qs-empty-panel p {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
}
.qs-main-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 16px 18px 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.qs-main-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
}
.qs-main-ic {
  width: 36px;
  height: 36px;
  flex: none;
  border-radius: 10px;
  display: grid;
  place-items: center;
  font-size: 19px;
  color: var(--c);
  background: var(--c-soft);
}
.qs-main-title {
  min-width: 0;
  flex: 1;
}
.qs-main-title h3 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 700;
  line-height: 1.35;
}
.qs-main-title p {
  margin: 3px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-3);
}
.qs-main-head > .tag {
  flex: none;
  margin-top: 2px;
}

/* 表单 */
.qs-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}
.qs-field {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.qs-field.wide {
  grid-column: 1 / -1;
}
.qs-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--text-2);
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.qs-label .req {
  color: var(--danger);
}
.qs-hint {
  font-size: 11px;
  line-height: 1.45;
  color: var(--text-3);
}
.qs-err {
  font-size: 11px;
  line-height: 1.45;
  color: var(--danger);
  font-weight: 500;
}
.qs-regen {
  border: none;
  background: transparent;
  color: var(--text-2);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  padding: 0 2px;
}
.qs-regen:hover {
  color: var(--accent);
}
.qs-textarea :deep(.el-textarea__inner) {
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.6;
}
.qs-no-params {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 11px 12px;
  border: 1px dashed var(--border-strong);
  border-radius: 9px;
  background: var(--panel-2);
  font-size: 12.5px;
  color: var(--text-2);
}
.qs-no-params .el-icon {
  color: var(--success);
  font-size: 16px;
}

/* SQL 预览 */
.qs-preview {
  border: 1px solid var(--border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--panel-2);
}
.qs-preview-head {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 5px 8px 5px 11px;
  border-bottom: 1px solid var(--border);
}
.qs-preview-title {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-2);
}
.qs-preview-title .el-icon {
  font-size: 13px;
}
.qs-preview-meta {
  font-size: 10.5px;
  color: var(--text-3);
  background: var(--panel-3);
  padding: 0 6px;
  line-height: 16px;
  border-radius: 8px;
}
.qs-preview-head .btn.ghost {
  color: var(--text-2);
}
.qs-code {
  margin: 0;
  padding: 12px 14px;
  min-height: 66px;
  max-height: 300px;
  overflow: auto;
  background: var(--panel);
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
  tab-size: 2;
  color: var(--text);
}
.qs-code .sq-k {
  color: var(--sq-k);
  font-weight: 600;
}
.qs-code .sq-i {
  color: var(--sq-i);
}
.qs-code .sq-s {
  color: var(--sq-s);
}
.qs-code .sq-n {
  color: var(--sq-n);
}
.qs-code .sq-c {
  color: var(--text-3);
  font-style: italic;
}

/* 执行结果 */
.qs-result {
  border: 1px solid var(--border);
  border-left-width: 3px;
  border-radius: 10px;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 7px;
  background: var(--panel);
  font-size: 12px;
}
.qs-result.ok {
  border-left-color: var(--success);
}
.qs-result.bad {
  border-left-color: var(--danger);
}
.qs-res-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}
.qs-result.ok .qs-res-head > .el-icon {
  color: var(--success);
  font-size: 16px;
}
.qs-result.bad .qs-res-head > .el-icon {
  color: var(--danger);
  font-size: 16px;
}
.qs-res-err {
  padding: 7px 9px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--panel-2);
  color: var(--danger);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
}
.qs-res-reply {
  margin: 0;
  padding: 8px 10px;
  max-height: 220px;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel-2);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--text);
}
.qs-res-item {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--text-2);
}
.qs-res-msg {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
}
.qs-res-warn {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  color: var(--warning);
  line-height: 1.45;
}
.qs-res-warn .el-icon {
  flex: none;
  margin-top: 1px;
}

/* 底部操作 */
.qs-actions {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 11px 18px;
  border-top: 1px solid var(--border);
  background: var(--panel);
}
.qs-actions .btn {
  height: 30px;
  padding: 0 12px;
}
.qs-actions-tip {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  color: var(--text-3);
}
.qs-actions-tip.warn {
  color: var(--warning);
  font-weight: 500;
}
.qs-run {
  min-width: 112px;
  font-weight: 600;
  box-shadow: 0 4px 12px -5px var(--accent-border);
}
.spinner {
  width: 13px;
  height: 13px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: qs-spin 0.7s linear infinite;
  display: inline-block;
}
.spinner.sm {
  width: 11px;
  height: 11px;
}
@keyframes qs-spin {
  to {
    transform: rotate(360deg);
  }
}
.qs-slide-enter-active,
.qs-slide-leave-active {
  transition: opacity 0.16s ease, transform 0.16s ease;
}
.qs-slide-enter-from,
.qs-slide-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@media (max-width: 720px) {
  .qs-side {
    width: 208px;
  }
  .qs-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .qs-actions-tip {
    display: none;
  }
}
</style>
