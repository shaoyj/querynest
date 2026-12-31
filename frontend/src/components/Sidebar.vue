<template>
  <aside ref="sidebarEl" class="sidebar">
    <!-- 数据源 -->
    <section ref="connsEl" class="pane conns-pane" :class="{ sized: connsHeight !== null }" :style="connsHeight !== null ? { height: connsHeight + 'px' } : undefined">
      <div
        class="pane-head"
        :class="{ 'drop-target': !!dragConnId && dropZone === UNGROUPED }"
        @dragover.prevent="onZoneOver($event, UNGROUPED)"
        @dragleave="onZoneLeave($event, UNGROUPED)"
        @drop.prevent="onZoneDrop"
      >
        <span class="pane-title">数据源</span>
        <span class="count">{{ store.state.connections.length }}</span>
        <span class="spacer"></span>
        <button class="icon-btn" title="新建数据源分组" @click="openGroupDialog('create')">
          <el-icon><FolderAdd /></el-icon>
        </button>
        <button class="icon-btn" title="新建数据源" @click="store.openConnDialog(null)">
          <el-icon><Plus /></el-icon>
        </button>
      </div>
      <div class="conn-list" :class="{ dragging: !!dragConnId }">
        <div
          v-for="sec in connSections"
          :key="sec.key"
          class="conn-section"
          :class="{ 'drop-target': !!dragConnId && dropZone === sectionZone(sec) }"
          @dragover.prevent="onZoneOver($event, sectionZone(sec))"
          @dragleave="onZoneLeave($event, sectionZone(sec))"
          @drop.prevent="onSectionDrop(sec)"
        >
          <div v-if="sec.group" class="group-head" @click="toggleGroup(sec.group.id)">
            <el-icon class="chev" :class="{ open: !collapsedGroups.has(sec.group.id) }"><ArrowRight /></el-icon>
            <span class="group-name ellipsis" :title="sec.group.name">{{ sec.group.name }}</span>
            <span class="count">{{ sec.items.length }}</span>
            <div class="node-actions" @click.stop>
              <el-dropdown trigger="click" @command="(cmd: string) => onGroupCmd(cmd, sec.group!)">
                <button class="icon-btn sm" title="分组操作"><el-icon><MoreFilled /></el-icon></button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="rename">重命名分组</el-dropdown-item>
                    <el-dropdown-item command="delete" divided>删除分组…</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </div>
          <template v-if="!sec.group || !collapsedGroups.has(sec.group.id)">
            <div
              v-for="c in sec.items"
              :key="c.id"
              class="conn-item"
              :class="{ active: c.id === store.state.activeConnId, grouped: !!sec.group, 'drag-src': dragConnId === c.id }"
              draggable="true"
              @dragstart="onConnDragStart($event, c)"
              @dragend="onConnDragEnd"
              @click="store.selectConnection(c.id)"
            >
              <span class="dot" :class="dotClass(c.id)"></span>
              <div class="conn-main">
                <div class="conn-name-row">
                  <span class="conn-name ellipsis" :title="c.name">{{ c.name }}</span>
                  <span class="tag engine-tag" :class="store.engineOf(c) === 'redis' ? 'redis' : ''">{{ store.engineOf(c) === 'redis' ? 'Redis' : 'MySQL' }}</span>
                  <span class="tag" :class="store.modeClass(c.accessMode)">{{ store.modeLabel(c.accessMode) }}</span>
                </div>
                <div class="conn-sub ellipsis">{{ c.user ? c.user + '@' : '' }}{{ c.host }}:{{ c.port }}</div>
              </div>
              <div class="conn-actions" @click.stop>
                <el-dropdown trigger="click" @command="(gid: string) => moveToGroup(c, gid)">
                  <button class="icon-btn sm" title="移动到分组"><el-icon><FolderOpened /></el-icon></button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item :disabled="!c.groupId" command="">未分组</el-dropdown-item>
                      <el-dropdown-item
                        v-for="g in connGroups"
                        :key="g.id"
                        :disabled="c.groupId === g.id"
                        :command="g.id"
                      >{{ g.name }}</el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
                <button class="icon-btn sm" title="编辑数据源" @click="store.openConnDialog(c)">
                  <el-icon><Edit /></el-icon>
                </button>
                <button class="icon-btn sm" title="删除数据源" @click="removeConn(c)">
                  <el-icon><Delete /></el-icon>
                </button>
              </div>
            </div>
          </template>
        </div>
        <div v-if="!store.state.connections.length" class="pane-empty">
          <p>还没有数据源</p>
          <button class="btn primary sm" @click="store.openConnDialog(null)">新建数据源</button>
        </div>
      </div>
    </section>

    <!-- 数据源 / 数据库 分隔条：拖动调整高度，双击恢复默认 -->
    <div
      v-if="!isRedis"
      class="pane-resizer"
      :class="{ dragging }"
      title="拖动调整数据源区域高度，双击恢复默认"
      @mousedown.prevent="startResize"
      @dblclick="resetConnsHeight"
    ></div>

    <!-- Redis：键空间浏览器（独立于 MySQL 的库表树） -->
    <RedisKeyBrowser v-if="isRedis" />

    <!-- 数据库 / 表 -->
    <section v-else class="pane dbs-pane">
      <div class="pane-head">
        <span class="pane-title">数据库</span>
        <span class="count">{{ dbCount }}</span>
        <span class="spacer"></span>
        <button v-if="isAdmin" class="icon-btn" title="新建数据库" :disabled="!conn" @click="openCreateDb">
          <el-icon><FolderAdd /></el-icon>
        </button>
        <el-dropdown trigger="click" @command="onDbViewCmd">
          <button class="icon-btn view-btn" :class="{ on: dbView.mode !== 'all' }" title="显示或隐藏数据库" :disabled="!conn">
            <el-icon><Filter /></el-icon>
            <span>{{ dbView.mode === 'all' ? '显示' : dbView.mode === 'hidden' ? '已隐藏' : '指定' }}</span>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="all">
                <span class="view-opt"><span class="view-opt-mark"><el-icon v-if="dbView.mode === 'all'"><Check /></el-icon></span>展示全部数据库</span>
              </el-dropdown-item>
              <el-dropdown-item command="pick">
                <span class="view-opt"><span class="view-opt-mark"><el-icon v-if="dbView.mode === 'pick'"><Check /></el-icon></span>展示指定数据库…</span>
              </el-dropdown-item>
              <el-dropdown-item command="hidden">
                <span class="view-opt"><span class="view-opt-mark"><el-icon v-if="dbView.mode === 'hidden'"><Check /></el-icon></span>隐藏全部数据库</span>
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
        <button class="icon-btn" title="刷新" :disabled="!conn" @click="refresh">
          <el-icon><Refresh /></el-icon>
        </button>
      </div>
      <div v-if="conn" class="search-box">
        <el-icon class="s-icon"><Search /></el-icon>
        <input v-model="filter" placeholder="搜索数据库 / 表 / 视图" spellcheck="false" />
        <button v-if="filter" class="clear-btn" title="清除" @click="filter = ''">×</button>
      </div>
      <div class="tree">
        <div v-if="!conn" class="pane-empty">
          <p>选择或新建一个数据源</p>
        </div>
        <div v-else-if="store.state.dbLoading && !store.state.databases.length" class="tree-hint">正在加载数据库…</div>
        <div v-else-if="store.state.dbError" class="tree-hint err">{{ store.state.dbError }}</div>
        <template v-else>
          <div v-if="dbViewEmpty" class="tree-empty">
            <p>{{ dbViewEmptyText }}</p>
            <div v-if="accessibleDbs.length" class="tree-empty-actions">
              <button class="btn sm" @click="setDbView('all')">展示全部数据库</button>
              <button class="btn sm" @click="openPickDialog">选择数据库…</button>
            </div>
          </div>
          <template v-else>
            <template v-for="row in dbRows" :key="row.key">
              <div v-if="row.label" class="db-section">{{ row.label }}</div>
              <div
                v-else-if="row.toggle"
                class="sys-toggle"
                :class="{ open: sysExpanded }"
                :title="sysExpanded ? '收起系统数据库' : '展开系统数据库'"
                @click="sysExpanded = !sysExpanded"
              >
                <el-icon class="chev" :class="{ open: sysExpanded }"><ArrowRight /></el-icon>
                <span class="sys-label">系统数据库</span>
                <span class="count">{{ systemDbs.length }}</span>
              </div>
              <template v-else-if="row.db">
                <div
                  class="db-node"
                  :class="{ active: store.state.activeDb === row.db.name }"
                  @click="onDbClick(row.db.name)"
                >
                  <el-icon class="chev" :class="{ open: isExpanded(row.db.name) }"><ArrowRight /></el-icon>
                  <el-icon class="db-icon"><Coin /></el-icon>
                  <span class="node-name ellipsis" :title="`${row.db.name}（${row.db.charset} / ${row.db.collation}）`">{{ row.db.name }}</span>
                  <span class="db-meta">{{ countLabel(row.db.name) }}</span>
                  <div class="node-actions" @click.stop>
                    <button v-if="isAdmin" class="icon-btn sm" title="新建表" @click="createTable(row.db.name)">
                      <el-icon><Plus /></el-icon>
                    </button>
                    <el-dropdown trigger="click" @command="(cmd: string) => onDbCmd(cmd, row.db!)">
                      <button class="icon-btn sm" title="更多操作"><el-icon><MoreFilled /></el-icon></button>
                      <template #dropdown>
                        <el-dropdown-menu>
                          <el-dropdown-item command="info">数据库信息</el-dropdown-item>
                          <el-dropdown-item command="quick">常用语句…</el-dropdown-item>
                          <el-dropdown-item command="refresh">刷新表列表</el-dropdown-item>
                          <el-dropdown-item v-if="isAdmin" command="create-table">新建表</el-dropdown-item>
                          <el-dropdown-item v-if="isAdmin" command="open-sql">在 SQL 工作台打开</el-dropdown-item>
                          <el-dropdown-item v-if="isAdmin" command="drop" divided>删除数据库…</el-dropdown-item>
                        </el-dropdown-menu>
                      </template>
                    </el-dropdown>
                  </div>
                </div>
                <template v-if="isExpanded(row.db.name)">
                  <div v-if="store.state.objectsLoading[keyOf(row.db.name)]" class="tree-hint">加载表…</div>
                  <div v-else-if="store.state.objectsError[keyOf(row.db.name)]" class="tree-hint err">
                    {{ store.state.objectsError[keyOf(row.db.name)] }}
                  </div>
                  <template v-else>
                    <div
                      v-for="t in visibleTables(row.db.name)"
                      :key="t.name"
                      class="table-node"
                      :class="{ active: isActiveTable(row.db.name, t.name) }"
                      @click="openTableData(row.db.name, t.name)"
                    >
                      <el-icon class="t-icon"><View v-if="t.type === 'VIEW'" /><Grid v-else /></el-icon>
                      <span class="node-name ellipsis" :title="tableTooltip(t)">{{ t.name }}</span>
                      <span v-if="t.type === 'VIEW'" class="tag">视图</span>
                      <div class="node-actions" @click.stop>
                        <button class="icon-btn sm" title="查看表结构" @click="openStructure(row.db.name, t.name)">
                          <el-icon><Setting /></el-icon>
                        </button>
                        <button v-if="isAdmin" class="icon-btn sm" title="删除表" @click="dropTable(row.db.name, t)">
                          <el-icon><Delete /></el-icon>
                        </button>
                      </div>
                    </div>
                    <div v-if="!visibleTables(row.db.name).length" class="tree-hint">没有匹配的表</div>
                  </template>
                </template>
              </template>
            </template>
            <div v-if="!dbRows.length" class="tree-hint">没有匹配的数据库</div>
          </template>
        </template>
      </div>
    </section>

    <!-- 数据源分组：新建 / 重命名 -->
    <el-dialog
      v-model="groupDialog.visible"
      :title="groupDialog.mode === 'create' ? '新建数据源分组' : '重命名分组'"
      width="380px"
      append-to-body
      :close-on-click-modal="false"
    >
      <el-form label-width="76px" @submit.prevent @keyup.enter="submitGroup">
        <el-form-item label="分组名称" required>
          <el-input v-model="groupDialog.name" placeholder="例如：生产环境" maxlength="40" autofocus />
        </el-form-item>
      </el-form>
      <template #footer>
        <button class="btn" @click="groupDialog.visible = false">取消</button>
        <button class="btn primary" :disabled="groupDialog.saving" @click="submitGroup">
          {{ groupDialog.mode === 'create' ? '创建' : '保存' }}
        </button>
      </template>
    </el-dialog>

    <!-- 新建数据库 -->
    <el-dialog v-model="dbDialog.visible" title="新建数据库" width="420px" append-to-body :close-on-click-modal="false">
      <el-form label-width="88px" @submit.prevent>
        <el-form-item label="数据库名" required>
          <el-input v-model="dbDialog.name" placeholder="例如 app_prod" maxlength="64" autofocus />
        </el-form-item>
        <el-form-item label="字符集">
          <el-select v-model="dbDialog.charset" style="width: 100%">
            <el-option v-for="cs in charsets" :key="cs" :label="cs" :value="cs" />
          </el-select>
        </el-form-item>
        <el-form-item label="排序规则">
          <el-input v-model="dbDialog.collation" placeholder="留空使用字符集默认排序规则" />
        </el-form-item>
      </el-form>
      <template #footer>
        <button class="btn" @click="dbDialog.visible = false">取消</button>
        <button class="btn primary" :disabled="dbDialog.saving" @click="submitCreateDb">创建</button>
      </template>
    </el-dialog>

    <!-- 展示指定数据库 -->
    <el-dialog v-model="pickDialog.visible" title="展示指定数据库" width="420px" append-to-body :close-on-click-modal="false">
      <p class="pick-hint">勾选需要在侧栏展示的数据库；未勾选的数据库不会出现在列表中，无权限访问的数据库不会列出。</p>
      <div class="pick-tools">
        <button class="btn sm" @click="pickAll">全选</button>
        <button class="btn sm" @click="pickNone">清空</button>
        <span class="pick-count">已选 {{ pickDialog.selected.length }} / {{ accessibleDbs.length }}</span>
      </div>
      <div class="pick-list">
        <el-checkbox-group v-model="pickDialog.selected">
          <el-checkbox v-for="d in accessibleDbs" :key="d.name" :value="d.name" class="pick-item">
            <span class="pick-name ellipsis" :title="d.name">{{ d.name }}</span>
            <span v-if="d.system" class="tag">系统</span>
          </el-checkbox>
        </el-checkbox-group>
        <div v-if="!accessibleDbs.length" class="tree-hint">没有可访问的数据库</div>
      </div>
      <template #footer>
        <button class="btn" @click="pickDialog.visible = false">取消</button>
        <button class="btn primary" @click="submitPick">保存</button>
      </template>
    </el-dialog>
  </aside>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  ArrowRight, Check, Coin, Delete, Edit, Filter, FolderAdd, FolderOpened, Grid, MoreFilled, Plus, Refresh, Search, Setting, View,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import RedisKeyBrowser from './RedisKeyBrowser.vue'
import type { Connection, Database, Group, Table } from '@/types'

const CONNS_H_KEY = 'querynest.sidebar.connsHeight'

const filter = ref('')
const expanded = ref<Set<string>>(new Set())
const sysExpanded = ref(false)
type DbViewMode = 'all' | 'pick' | 'hidden'
const dbView = ref<{ mode: DbViewMode; names: string[] }>({ mode: 'all', names: [] })
const pickDialog = reactive({ visible: false, selected: [] as string[] })
const dbDialog = reactive({ visible: false, name: '', charset: 'utf8mb4', collation: '', saving: false })
const collapsedGroups = ref<Set<string>>(new Set())
const groupDialog = reactive({ visible: false, mode: 'create' as 'create' | 'rename', id: '', name: '', saving: false })
const charsets = ['utf8mb4', 'utf8mb3', 'utf8', 'latin1', 'gbk', 'gb18030']

const sidebarEl = ref<HTMLElement>()
const connsEl = ref<HTMLElement>()
const connsHeight = ref<number | null>(readConnsHeight())
const dragging = ref(false)

function readConnsHeight(): number | null {
  try {
    const v = Number(localStorage.getItem(CONNS_H_KEY))
    return Number.isFinite(v) && v > 0 ? v : null
  } catch {
    return null
  }
}

function startResize(e: MouseEvent) {
  const side = sidebarEl.value
  const pane = connsEl.value
  if (!side || !pane) return
  const total = side.getBoundingClientRect().height
  const startY = e.clientY
  const startH = pane.getBoundingClientRect().height
  const minH = 96
  const maxH = Math.max(minH, total - 130)
  dragging.value = true
  const onMove = (ev: MouseEvent) => {
    connsHeight.value = Math.round(Math.min(maxH, Math.max(minH, startH + ev.clientY - startY)))
  }
  const onUp = () => {
    dragging.value = false
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    if (connsHeight.value !== null) {
      try {
        localStorage.setItem(CONNS_H_KEY, String(connsHeight.value))
      } catch {
        /* ignore */
      }
    }
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
  document.body.style.cursor = 'row-resize'
  document.body.style.userSelect = 'none'
}

function resetConnsHeight() {
  connsHeight.value = null
  try {
    localStorage.removeItem(CONNS_H_KEY)
  } catch {
    /* ignore */
  }
}

const conn = computed(() => store.activeConn.value)
const isRedis = computed(() => store.activeEngine.value === 'redis')
const isAdmin = computed(() => !!conn.value && conn.value.accessMode === 'admin')
const connId = computed(() => store.state.activeConnId)

const keyOf = (db: string) => store.objKey(connId.value, db)
const objectsOf = (db: string): Table[] => store.state.objects[keyOf(db)] || []
const isExpanded = (db: string) => expanded.value.has(db) || !!filter.value.trim()

// 可访问的数据库（后端已按账号实际权限过滤，没有权限的库不会返回）
const accessibleDbs = computed<Database[]>(() => store.state.databases)
// 显示范围偏好：all 展示全部可访问库（系统库折叠）；pick 仅展示指定库；hidden 全部隐藏
const scopedDbs = computed<Database[]>(() => {
  if (dbView.value.mode === 'hidden') return []
  if (dbView.value.mode === 'pick') {
    const picked = new Set(dbView.value.names)
    return accessibleDbs.value.filter((d) => picked.has(d.name))
  }
  return accessibleDbs.value
})
// 指定展示时系统库直接展示，不再折叠到「系统数据库」分组
const scopedRegular = computed<Database[]>(() =>
  dbView.value.mode === 'pick' ? scopedDbs.value : scopedDbs.value.filter((d) => !d.system),
)
const scopedSystem = computed<Database[]>(() =>
  dbView.value.mode === 'pick' ? [] : scopedDbs.value.filter((d) => d.system),
)
const dbCount = computed(() => scopedRegular.value.length + scopedSystem.value.length)
const dbViewEmpty = computed(() => dbView.value.mode === 'hidden' || (dbView.value.mode === 'pick' && !scopedDbs.value.length))
const dbViewEmptyText = computed(() => {
  if (!accessibleDbs.value.length) return '没有可访问的数据库'
  if (dbView.value.mode === 'hidden') return '已隐藏全部数据库'
  return '指定的数据库当前不可访问'
})

// 常用数据库排序：默认数据库置顶；其余常用库按使用频次从高到低（并列时当前选中库优先），未使用库保持默认顺序
const regularGroups = computed(() => {
  const usage = store.state.dbUsage[connId.value] || {}
  const defaultDb = conn.value?.database || ''
  const activeDb = store.state.activeDb
  const isTop = (d: Database) => d.name === defaultDb || d.name === activeDb || (usage[d.name] || 0) > 0
  const top: Database[] = []
  const rest: Database[] = []
  for (const d of scopedRegular.value) {
    if (isTop(d)) top.push(d)
    else rest.push(d)
  }
  const rank = (d: Database, key: 'default' | 'active') => (d.name === (key === 'default' ? defaultDb : activeDb) ? 1 : 0)
  top.sort(
    (a, b) =>
      rank(b, 'default') - rank(a, 'default') ||
      (usage[b.name] || 0) - (usage[a.name] || 0) ||
      rank(b, 'active') - rank(a, 'active'),
  )
  return { top, rest }
})
const matchesFilter = (d: Database, q: string): boolean =>
  !q || d.name.toLowerCase().includes(q) || objectsOf(d.name).some((t) => t.name.toLowerCase().includes(q))
const filteredTop = computed(() => regularGroups.value.top.filter((d) => matchesFilter(d, filter.value.trim().toLowerCase())))
const filteredRest = computed(() => regularGroups.value.rest.filter((d) => matchesFilter(d, filter.value.trim().toLowerCase())))
const systemDbs = computed(() => scopedSystem.value.filter((d) => matchesFilter(d, filter.value.trim().toLowerCase())))

interface DbRow {
  key: string
  db: Database | null
  toggle: boolean
  label?: string
}
// 系统数据库默认折叠；搜索时直接展示命中项，不再额外点击展开
const dbRows = computed<DbRow[]>(() => {
  const rows: DbRow[] = []
  const q = filter.value.trim()
  if (!q && filteredTop.value.length) rows.push({ key: '__frequent__', db: null, toggle: false, label: '常用' })
  for (const db of filteredTop.value) rows.push({ key: db.name, db, toggle: false })
  for (const db of filteredRest.value) rows.push({ key: db.name, db, toggle: false })
  if (!systemDbs.value.length) return rows
  if (!q) {
    rows.push({ key: '__sys__', db: null, toggle: true })
    if (!sysExpanded.value) return rows
  }
  for (const db of systemDbs.value) rows.push({ key: db.name, db, toggle: false })
  return rows
})

// ---------- 数据库显示偏好（按数据源保存到 localStorage） ----------
const dbViewKey = (cid: string) => `querynest.dbView.${cid}`

function loadDbView(cid: string) {
  let next: { mode: DbViewMode; names: string[] } = { mode: 'all', names: [] }
  if (cid) {
    try {
      const raw = localStorage.getItem(dbViewKey(cid))
      const parsed = raw ? JSON.parse(raw) : null
      if (parsed && (parsed.mode === 'all' || parsed.mode === 'pick' || parsed.mode === 'hidden')) {
        next = {
          mode: parsed.mode,
          names: Array.isArray(parsed.names) ? parsed.names.filter((n: unknown): n is string => typeof n === 'string') : [],
        }
      }
    } catch {
      /* ignore */
    }
  }
  dbView.value = next
}

function setDbView(mode: DbViewMode, names: string[] = []) {
  dbView.value = { mode, names }
  const cid = connId.value
  if (!cid) return
  try {
    localStorage.setItem(dbViewKey(cid), JSON.stringify(dbView.value))
  } catch {
    /* ignore */
  }
}

function onDbViewCmd(cmd: string) {
  if (cmd === 'all') setDbView('all')
  else if (cmd === 'hidden') setDbView('hidden')
  else if (cmd === 'pick') openPickDialog()
}

function openPickDialog() {
  const all = accessibleDbs.value.map((d) => d.name)
  const current =
    dbView.value.mode === 'hidden'
      ? []
      : dbView.value.mode === 'pick'
        ? dbView.value.names.filter((n) => all.includes(n))
        : all
  pickDialog.selected = current
  pickDialog.visible = true
}

function pickAll() {
  pickDialog.selected = accessibleDbs.value.map((d) => d.name)
}

function pickNone() {
  pickDialog.selected = []
}

function submitPick() {
  const accessible = new Set(accessibleDbs.value.map((d) => d.name))
  const names = pickDialog.selected.filter((n) => accessible.has(n))
  if (names.length) setDbView('pick', names)
  else setDbView('hidden')
  pickDialog.visible = false
}

function visibleTables(db: string): Table[] {
  const q = filter.value.trim().toLowerCase()
  const list = objectsOf(db)
  if (!q || db.toLowerCase().includes(q)) return list
  return list.filter((t) => t.name.toLowerCase().includes(q))
}

function countLabel(db: string): string {
  const list = store.state.objects[keyOf(db)]
  if (!list) return ''
  return String(list.length)
}

function dotClass(id: string): string {
  const s = store.state.status[id]?.state || 'idle'
  return s === 'ok' ? 'ok' : s === 'error' ? 'error' : s === 'loading' ? 'loading' : 'idle'
}

function tableTooltip(t: Table): string {
  const parts = [t.name]
  if (t.comment) parts.push(t.comment)
  if (t.type !== 'VIEW' && t.rows) parts.push(`约 ${t.rows} 行`)
  return parts.join(' · ')
}

function isActiveTable(db: string, table: string): boolean {
  const t = store.activeTab.value
  return !!t && t.connId === connId.value && t.db === db && t.table === table && (t.type === 'data' || t.type === 'structure')
}

async function onDbClick(db: string) {
  store.setActiveDb(db)
  if (expanded.value.has(db)) {
    expanded.value.delete(db)
    expanded.value = new Set(expanded.value)
  } else {
    expanded.value.add(db)
    expanded.value = new Set(expanded.value)
    await store.loadObjects(db)
  }
}

watch(
  () => store.state.activeConnId,
  (cid) => {
    expanded.value = new Set()
    filter.value = ''
    sysExpanded.value = false
    loadDbView(cid)
    if (cid) store.ensureDbUsage(cid)
  },
  { immediate: true },
)

watch(
  () => [store.state.activeConnId, store.state.activeDb, store.state.databases.length] as const,
  async ([cid, db]) => {
    if (db && cid && store.connEngine(cid) !== 'redis') {
      if (dbView.value.mode === 'all' && store.state.databases.some((d) => d.name === db && d.system)) sysExpanded.value = true
      if (!expanded.value.has(db)) {
        expanded.value.add(db)
        expanded.value = new Set(expanded.value)
      }
      await store.loadObjects(db)
    }
  },
  { immediate: true },
)

async function refresh() {
  const cid = connId.value
  if (!cid) return
  await store.loadDatabases(cid)
  if (store.state.activeDb) await store.refreshObjects(store.state.activeDb, cid)
  for (const db of Array.from(expanded.value)) await store.refreshObjects(db, cid)
  if (store.state.dbError) ElMessage.error(store.state.dbError)
}

function openTableData(db: string, table: string) {
  store.setActiveDb(db)
  store.openDataTab(connId.value, db, table)
}

function openStructure(db: string, table: string) {
  store.setActiveDb(db)
  store.openStructureTab(connId.value, db, table)
}

function createTable(db: string) {
  store.setActiveDb(db)
  store.openTableDialog(db)
}

function onDbCmd(cmd: string, db: Database) {
  if (cmd === 'info') store.openDatabaseTab(connId.value, db.name)
  else if (cmd === 'refresh') store.refreshObjects(db.name, connId.value)
  else if (cmd === 'create-table') createTable(db.name)
  else if (cmd === 'quick') openQuickSql(db.name)
  else if (cmd === 'open-sql') store.openSqlTab(connId.value, db.name, `-- ${db.name}\nSHOW TABLES;`)
  else if (cmd === 'drop') dropDatabase(db)
}

// openQuickSql 复用当前数据源已有的 SQL 标签页（无则新建）并打开常用语句面板。
function openQuickSql(db: string) {
  store.setActiveDb(db)
  const existing = store.state.tabs.find((t) => t.type === 'sql' && t.connId === connId.value)
  if (existing) {
    existing.db = db
    store.state.activeTabKey = existing.key
  } else {
    store.openSqlTab(connId.value, db)
  }
  store.openQuickSql('', db)
}

async function dropDatabase(db: Database) {
  try {
    const { value } = await ElMessageBox.prompt(
      `此操作将永久删除数据库 "${db.name}" 及其中的所有表，无法恢复。请输入数据库名以确认：`,
      '删除数据库',
      {
        confirmButtonText: '永久删除',
        cancelButtonText: '取消',
        type: 'warning',
        inputPlaceholder: db.name,
        inputValidator: (v: string) => (v === db.name ? true : '输入的数据库名不一致'),
      },
    )
    if (value !== db.name) return
    await api.dropDatabase(connId.value, db.name)
    store.closeTabsForDb(connId.value, db.name)
    if (store.state.activeDb === db.name) store.state.activeDb = ''
    expanded.value.delete(db.name)
    expanded.value = new Set(expanded.value)
    delete store.state.objects[store.objKey(connId.value, db.name)]
    await store.loadDatabases(connId.value)
    ElMessage.success(`已删除数据库 ${db.name}`)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function dropTable(db: string, t: Table) {
  const kind = t.type === 'VIEW' ? '视图' : '表'
  try {
    const { value } = await ElMessageBox.prompt(
      `此操作将永久删除${kind} "${db}.${t.name}" 及其全部数据，无法恢复。请输入${kind}名以确认：`,
      `删除${kind}`,
      {
        confirmButtonText: '永久删除',
        cancelButtonText: '取消',
        type: 'warning',
        inputPlaceholder: t.name,
        inputValidator: (v: string) => (v === t.name ? true : '名称不一致'),
      },
    )
    if (value !== t.name) return
    await api.dropTable(connId.value, db, t.name)
    store.closeTabsForTable(connId.value, db, t.name)
    await store.refreshObjects(db, connId.value)
    store.touchTable(connId.value, db, t.name)
    ElMessage.success(`已删除${kind} ${t.name}`)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

function removeConn(c: Connection) {
  ElMessageBox.confirm(`删除数据源「${c.name}」将同时清除其已保存的密码与连接配置，是否继续？`, '删除数据源', {
    confirmButtonText: '删除',
    cancelButtonText: '取消',
    type: 'warning',
  })
    .then(async () => {
      await api.deleteConnection(c.id)
      store.closeTabsByConn(c.id)
      store.dropObjectsCache(c.id)
      delete store.state.status[c.id]
      await store.reloadConnections()
      if (store.state.activeConnId === c.id) {
        store.state.activeConnId = ''
        store.state.databases = []
        store.state.activeDb = ''
        if (store.state.connections.length) await store.selectConnection(store.state.connections[0].id)
      }
      ElMessage.success('数据源已删除')
    })
    .catch((e) => {
      if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
    })
}

interface ConnSection {
  key: string
  group: Group | null
  items: Connection[]
}

const connSections = computed<ConnSection[]>(() => {
  const list = store.state.connections
  const groups = store.groupsOf('connection')
  const groupIds = new Set(groups.map((g) => g.id))
  const out: ConnSection[] = []
  const ungrouped = list.filter((c) => !c.groupId || !groupIds.has(c.groupId))
  if (ungrouped.length) out.push({ key: '__ungrouped__', group: null, items: ungrouped })
  for (const g of groups) {
    out.push({ key: g.id, group: g, items: list.filter((c) => c.groupId === g.id) })
  }
  return out
})

function toggleGroup(id: string) {
  const next = new Set(collapsedGroups.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsedGroups.value = next
}

// ---------- 数据源拖动 / 移动到分组 ----------
const UNGROUPED = '__ungrouped__'
const dragConnId = ref('')
const dropZone = ref('')
const connGroups = computed(() => store.groupsOf('connection'))

function sectionZone(sec: ConnSection): string {
  return sec.group ? sec.group.id : UNGROUPED
}

function onConnDragStart(e: DragEvent, c: Connection) {
  dragConnId.value = c.id
  dropZone.value = ''
  // 拖拽时不要顺带选中卡片文字
  window.getSelection()?.removeAllRanges()
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', c.id)
  }
}

function onConnDragEnd() {
  dragConnId.value = ''
  dropZone.value = ''
}

function onZoneOver(e: DragEvent, zone: string) {
  if (!dragConnId.value) return
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  if (dropZone.value !== zone) dropZone.value = zone
}

function onZoneLeave(e: DragEvent, zone: string) {
  const el = e.currentTarget as HTMLElement | null
  const to = e.relatedTarget as Node | null
  if (el && to && el.contains(to)) return
  if (dropZone.value === zone) dropZone.value = ''
}

function onSectionDrop(sec: ConnSection) {
  void applyDragMove(sec.group ? sec.group.id : '')
}

function onZoneDrop() {
  void applyDragMove('')
}

function applyDragMove(groupId: string) {
  const id = dragConnId.value
  dragConnId.value = ''
  dropZone.value = ''
  const c = store.state.connections.find((x) => x.id === id)
  if (c) void moveToGroup(c, groupId)
}

async function moveToGroup(c: Connection, groupId: string) {
  if ((c.groupId || '') === groupId) return
  try {
    await store.moveConnectionToGroup(c.id, groupId)
    if (groupId) {
      const next = new Set(collapsedGroups.value)
      next.delete(groupId)
      collapsedGroups.value = next
      const g = connGroups.value.find((x) => x.id === groupId)
      ElMessage.success(`已移动到分组「${g?.name || ''}」`)
    } else {
      ElMessage.success('已移出分组')
    }
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function openGroupDialog(mode: 'create' | 'rename', g?: Group) {
  groupDialog.mode = mode
  groupDialog.id = g?.id || ''
  groupDialog.name = g?.name || ''
  groupDialog.visible = true
}

async function submitGroup() {
  const name = groupDialog.name.trim()
  if (!name) {
    ElMessage.warning('请输入分组名称')
    return
  }
  groupDialog.saving = true
  try {
    if (groupDialog.mode === 'create') {
      await store.createGroup('connection', name)
      ElMessage.success(`分组「${name}」已创建`)
    } else {
      await store.renameGroup(groupDialog.id, name)
      ElMessage.success('分组已重命名')
    }
    groupDialog.visible = false
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    groupDialog.saving = false
  }
}

async function onGroupCmd(cmd: string, g: Group) {
  if (cmd === 'rename') {
    openGroupDialog('rename', g)
    return
  }
  if (cmd === 'delete') {
    try {
      await ElMessageBox.confirm(
        `删除分组「${g.name}」后，组内数据源将变为未分组（数据源不会被删除），是否继续？`,
        '删除分组',
        { confirmButtonText: '删除分组', cancelButtonText: '取消', type: 'warning' },
      )
      await store.deleteGroup(g.id)
      ElMessage.success('分组已删除')
    } catch (e) {
      if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
    }
  }
}

function openCreateDb() {
  dbDialog.name = ''
  dbDialog.charset = 'utf8mb4'
  dbDialog.collation = ''
  dbDialog.visible = true
}

async function submitCreateDb() {
  const name = dbDialog.name.trim()
  if (!name) {
    ElMessage.warning('请输入数据库名')
    return
  }
  dbDialog.saving = true
  try {
    await api.createDatabase(connId.value, name, dbDialog.charset, dbDialog.collation.trim())
    dbDialog.visible = false
    await store.loadDatabases(connId.value)
    ElMessage.success(`数据库 ${name} 已创建`)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    dbDialog.saving = false
  }
}
</script>

<style scoped>
.sidebar {
  width: var(--sidebar-w);
  flex: none;
  display: flex;
  flex-direction: column;
  background: var(--panel-2);
  border-right: 1px solid var(--border);
  min-height: 0;
}
.pane {
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.conns-pane {
  flex: none;
  max-height: 42%;
  border-bottom: 1px solid var(--border);
}
.conns-pane.sized {
  max-height: calc(100% - 130px);
}
.pane-resizer {
  flex: none;
  height: 5px;
  margin: -3px 0;
  cursor: row-resize;
  position: relative;
  z-index: 2;
  background: transparent;
}
.pane-resizer::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: 2px;
  height: 1px;
  background: transparent;
  transition: background 0.12s;
}
.pane-resizer:hover::after,
.pane-resizer.dragging::after {
  top: 1px;
  height: 3px;
  background: var(--accent);
  opacity: 0.55;
}
.dbs-pane {
  flex: 1;
}
.pane-head {
  height: 34px;
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 8px 0 12px;
}
.pane-title {
  font-size: 11.5px;
  font-weight: 650;
  letter-spacing: 0.4px;
  color: var(--text-2);
  text-transform: uppercase;
}
.count {
  font-size: 11px;
  color: var(--text-3);
  background: var(--panel-3);
  border-radius: 8px;
  padding: 0 6px;
  line-height: 16px;
}
.conn-list {
  overflow-y: auto;
  padding: 0 6px 8px;
  min-height: 0;
}
.conn-section {
  border-radius: var(--radius);
  outline: 1px solid transparent;
  outline-offset: -1px;
  transition: background 0.12s, outline-color 0.12s;
}
.conn-list.dragging .conn-section {
  min-height: 32px;
  outline: 1px dashed var(--border);
}
.conn-section.drop-target {
  background: var(--accent-soft);
  outline: 1px dashed var(--accent);
}
.pane-head.drop-target {
  background: var(--accent-soft);
  outline: 1px dashed var(--accent);
  outline-offset: -3px;
  border-radius: var(--radius);
}
.group-head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 6px 28px 4px 6px;
  cursor: pointer;
  user-select: none;
  color: var(--text-2);
  font-size: 11.5px;
  font-weight: 600;
  border-radius: var(--radius);
}
.group-head:hover {
  background: var(--panel-3);
  --node-bg: var(--panel-3);
}
.group-head .chev {
  font-size: 11px;
  transition: transform 0.12s;
  color: var(--text-3);
}
.group-head .chev.open {
  transform: rotate(90deg);
}
.group-head .group-name {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 160px;
}
.conn-item.grouped {
  padding-left: 20px;
}
.conn-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 6px 7px 8px;
  border-radius: var(--radius);
  cursor: pointer;
  border: 1px solid transparent;
  position: relative;
  user-select: none;
}
.conn-item.drag-src {
  opacity: 0.4;
}
.conn-item:hover {
  background: var(--panel-3);
  --node-bg: var(--panel-3);
}
.conn-item.active {
  background: var(--panel);
  --node-bg: var(--panel);
  border-color: var(--border);
  box-shadow: var(--shadow-sm);
}
.conn-item.active::before {
  content: '';
  position: absolute;
  left: 0;
  top: 8px;
  bottom: 8px;
  width: 2px;
  border-radius: 2px;
  background: var(--accent);
}
.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
  background: var(--text-3);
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
.conn-main {
  flex: 1;
  min-width: 0;
}
.conn-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.conn-name {
  font-weight: 550;
  font-size: 12.5px;
  flex: 0 1 auto;
}
.conn-sub {
  box-sizing: border-box;
  padding-right: 80px;
  font-size: 11.5px;
  color: var(--text-3);
  margin-top: 1px;
  font-family: var(--font-mono);
}
/* 操作按钮为绝对定位浮层：不参与布局，悬停只改变透明度，绝不挤压名称 / 标签或改变卡片高度 */
.conn-actions,
.node-actions {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
  display: flex;
  align-items: center;
  gap: 1px;
  opacity: 0;
  visibility: hidden;
  z-index: 2;
}
/* 数据源卡片：按钮固定在副标题行右侧，名称与标签行永远不被遮挡 */
.conn-actions {
  top: auto;
  bottom: 4px;
  transform: none;
}
.conn-actions::before,
.node-actions::before {
  content: '';
  position: absolute;
  left: -10px;
  right: 0;
  top: 0;
  bottom: 0;
  z-index: -1;
  border-radius: var(--radius);
  background: linear-gradient(to right, transparent, var(--node-bg, transparent) 10px);
  pointer-events: none;
}
.conn-item:hover .conn-actions,
.conn-item.active .conn-actions,
.conn-item:focus-within .conn-actions,
.group-head:hover .node-actions,
.group-head:focus-within .node-actions,
.db-node:hover .node-actions,
.db-node:focus-within .node-actions,
.table-node:hover .node-actions,
.table-node:focus-within .node-actions {
  opacity: 1;
  visibility: visible;
}
/* 拖动数据源时不显示操作浮层，避免视觉干扰 */
.conn-list.dragging .conn-actions {
  opacity: 0;
  visibility: hidden;
}
.icon-btn.sm {
  width: 22px;
  height: 22px;
}
.icon-btn.sm .el-icon {
  font-size: 13px;
}
.pane-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 18px 12px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}
.pane-empty p {
  margin: 0;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 8px 8px;
  padding: 0 8px;
  height: 28px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  flex: none;
}
.search-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.search-box .s-icon {
  font-size: 13px;
  color: var(--text-3);
  flex: none;
}
.search-box input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 12.5px;
}
.search-box .clear-btn {
  border: none;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
  font-size: 15px;
  line-height: 1;
  padding: 0 2px;
}
.tree {
  flex: 1;
  overflow-y: auto;
  padding: 0 6px 12px;
  min-height: 0;
}
.tree-hint {
  padding: 6px 12px 6px 30px;
  font-size: 12px;
  color: var(--text-3);
}
.tree-hint.err {
  color: var(--danger);
  white-space: normal;
  word-break: break-all;
}
.sys-toggle {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 8px 0 6px;
  border-radius: 5px;
  cursor: pointer;
  user-select: none;
  color: var(--text-2);
  font-size: 12px;
  font-weight: 550;
}
.sys-toggle:hover {
  background: var(--panel-3);
}
.sys-toggle .sys-label {
  flex: none;
}
.sys-toggle .count {
  flex: none;
  font-weight: 400;
}
.icon-btn.on {
  color: var(--accent);
}
.icon-btn.view-btn {
  width: auto;
  gap: 3px;
  padding: 0 6px;
  font-size: 11.5px;
}
.icon-btn.view-btn .el-icon {
  font-size: 13px;
}
.view-opt {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.view-opt-mark {
  width: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--accent);
}
.view-opt-mark .el-icon {
  font-size: 12px;
}
.db-section {
  padding: 6px 8px 2px;
  font-size: 11px;
  color: var(--text-3);
  letter-spacing: 0.4px;
  user-select: none;
}
.tree-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 22px 12px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}
.tree-empty p {
  margin: 0;
}
.tree-empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
}
.pick-hint {
  margin: 0 0 10px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-2);
}
.pick-tools {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
}
.pick-count {
  margin-left: auto;
  font-size: 12px;
  color: var(--text-3);
}
.pick-list {
  max-height: 300px;
  overflow-y: auto;
  padding: 6px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
}
.pick-item {
  display: flex;
  width: 100%;
  height: 30px;
  margin-right: 0;
}
.pick-item :deep(.el-checkbox__label) {
  flex: 1;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.pick-name {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
}
.db-node,
.table-node {
  position: relative;
  display: flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  /* 预留右侧操作按钮区，悬停显示的浮层不覆盖名称 / 表计数 / 视图标签 */
  padding: 0 52px 0 4px;
  border-radius: 5px;
  cursor: pointer;
  color: var(--text);
  font-size: 12.5px;
}
.db-node:hover,
.table-node:hover {
  background: var(--panel-3);
  --node-bg: var(--panel-3);
}
.db-node.active {
  color: var(--accent);
}
.table-node {
  padding-left: 24px;
}
.table-node.active {
  background: var(--accent-soft);
  --node-bg: var(--accent-soft);
  color: var(--accent);
  font-weight: 550;
}
.chev {
  font-size: 11px;
  color: var(--text-3);
  transition: transform 0.12s;
  flex: none;
}
.chev.open {
  transform: rotate(90deg);
}
.db-icon {
  font-size: 14px;
  color: var(--text-2);
  flex: none;
}
.db-node.active .db-icon {
  color: var(--accent);
}
.t-icon {
  font-size: 13px;
  color: var(--text-3);
  flex: none;
}
.table-node.active .t-icon {
  color: var(--accent);
}
.node-name {
  flex: 1;
  min-width: 0;
}
.db-meta {
  font-size: 11px;
  color: var(--text-3);
  flex: none;
}
.table-node .tag {
  height: 16px;
  line-height: 16px;
  font-size: 10.5px;
  padding: 0 4px;
  flex: none;
}
</style>
