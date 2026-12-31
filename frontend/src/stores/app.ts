import { computed, reactive } from 'vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import type { Connection, ConnectionInput, Database, Engine, Group, GroupKind, Table, Tab, TabType } from '@/types'
import { getPref, setPref } from '@/utils/prefs'

export interface ConnStatus {
  state: 'idle' | 'ok' | 'error' | 'loading'
  version?: string
  message?: string
}

let sqlSeq = 0
let tabSeq = 0

export const state = reactive({
  ready: false,
  version: '',
  theme: 'light' as 'light' | 'dark',
  connections: [] as Connection[],
  groups: [] as Group[],
  activeConnId: '',
  status: {} as Record<string, ConnStatus>,
  databases: [] as Database[],
  dbLoading: false,
  dbError: '',
  objects: {} as Record<string, Table[]>,
  objectsLoading: {} as Record<string, boolean>,
  objectsError: {} as Record<string, string>,
  activeDb: '',
  // MySQL 数据库使用频次（按数据源分别保存在本机 SQLite 并缓存 localStorage，用于侧栏常用数据库置顶排序）
  dbUsage: {} as Record<string, Record<string, number>>,
  tabs: [] as Tab[],
  activeTabKey: '',
  sidebarCollapsed: false,
  tableRev: {} as Record<string, number>,
  redisRev: 0,
  // SQL 编辑器表名联想的单槽缓存：只保留当前选中库的表，切换库时刷新
  sqlTables: {} as Record<string, Table[]>,
  sqlTablesLoading: {} as Record<string, boolean>,
  quickSql: { visible: false, seq: 0, template: '', db: '' },
  sqlInject: { tabKey: '', sql: '', seq: 0 },
  // 智能执行（光标处最近完整 SQL）由全局快捷键触发，经该信号送达当前 SQL 标签页
  smartRun: { seq: 0 },
  connDialog: { visible: false, editing: null as Connection | null },
  tableDialog: { visible: false, db: '' },
  ddlDialog: { visible: false, title: '', sql: [] as string[], confirmText: '执行', onConfirm: null as null | (() => Promise<void>) },
})

export function openConnDialog(conn: Connection | null = null) {
  state.connDialog.editing = conn
  state.connDialog.visible = true
}

export function openTableDialog(db: string) {
  state.tableDialog.db = db
  state.tableDialog.visible = true
}

export function openDdlPreview(title: string, sql: string[], onConfirm: () => Promise<void>, confirmText = '执行') {
  state.ddlDialog.title = title
  state.ddlDialog.sql = sql
  state.ddlDialog.onConfirm = onConfirm
  state.ddlDialog.confirmText = confirmText
  state.ddlDialog.visible = true
}

export function closeDdlPreview() {
  state.ddlDialog.visible = false
  state.ddlDialog.onConfirm = null
}

export function modeLabel(mode: string): string {
  return mode === 'admin' ? '管理' : mode === 'normal' ? '普通' : '只读'
}

export function modeClass(mode: string): string {
  return mode === 'admin' ? 'danger' : mode === 'normal' ? 'accent' : ''
}

export function modeHint(mode: string, engine: Engine = 'mysql'): string {
  if (engine === 'redis') {
    if (mode === 'admin') return '管理模式：允许读写命令及 FLUSHDB、CONFIG 等管理命令'
    if (mode === 'normal') return '普通模式：允许读命令与 SET/HSET/DEL 等数据写入，禁止管理命令'
    return '只读模式：仅允许 GET/SCAN/HGETALL 等读取类命令'
  }
  if (mode === 'admin') return '管理模式：允许查询、DML、库表结构与账号权限管理'
  if (mode === 'normal') return '普通模式：允许查询与 INSERT/UPDATE/DELETE，禁止结构管理'
  return '只读模式：仅允许查询'
}

export function engineOf(conn: Connection | null | undefined): Engine {
  return conn?.type === 'redis' ? 'redis' : 'mysql'
}

export function connEngine(connId: string): Engine {
  return engineOf(state.connections.find((x) => x.id === connId))
}

export const activeConn = computed(() => state.connections.find((c) => c.id === state.activeConnId) || null)
export const activeEngine = computed<Engine>(() => engineOf(activeConn.value))
export const activeTab = computed(() => state.tabs.find((t) => t.key === state.activeTabKey) || null)
export const activeStatus = computed(() => state.status[state.activeConnId] || { state: 'idle' as const })

export const objKey = (connId: string, db: string) => `${connId}:${db}`
export const tableKey = (connId: string, db: string, table: string) => `${connId}:${db}:${table}`

export function connMode(connId: string): 'readonly' | 'normal' | 'admin' {
  const c = state.connections.find((x) => x.id === connId)
  return c?.accessMode || 'readonly'
}

export function canWrite(connId: string): boolean {
  return connMode(connId) !== 'readonly'
}

export function canAdmin(connId: string): boolean {
  return connMode(connId) === 'admin'
}

export function applyTheme(theme: 'light' | 'dark') {
  state.theme = theme
  document.documentElement.classList.toggle('dark', theme === 'dark')
  // 主题由 PUT /api/settings 持久化；这里只写 localStorage 供下次挂载前立即应用，避免闪烁
  try {
    localStorage.setItem('querynest.theme', theme)
  } catch {
    /* ignore quota / privacy mode */
  }
}

export async function toggleTheme() {
  const next = state.theme === 'dark' ? 'light' : 'dark'
  applyTheme(next)
  try {
    await api.putSettings(next)
  } catch {
    /* 主题仅本地生效即可，不打断操作 */
  }
}

export async function initApp() {
  const localTheme = getPref('querynest.theme')
  if (localTheme === 'dark' || localTheme === 'light') applyTheme(localTheme)
  try {
    const [meta, settings, conns, groupsRes] = await Promise.all([api.meta(), api.getSettings(), api.listConnections(), api.groups()])
    state.version = meta.version
    state.connections = conns.connections
    state.groups = groupsRes.groups
    if (!localTheme && (settings.theme === 'dark' || settings.theme === 'light')) applyTheme(settings.theme)
    const last = getPref('querynest.lastConn') || ''
    state.ready = true
    if (last && state.connections.some((c) => c.id === last)) {
      await selectConnection(last)
    } else if (state.connections.length) {
      await selectConnection(state.connections[0].id)
    }
  } catch (e) {
    state.ready = true
    throw e
  }
}

// ---------- 分组（数据源分组 / SQL 收藏分组） ----------

export function groupsOf(kind: GroupKind): Group[] {
  return state.groups.filter((g) => g.kind === kind)
}

export async function loadGroups() {
  const res = await api.groups()
  state.groups = res.groups
}

// moveConnectionToGroup 把数据源改挂到指定分组（空字符串 = 未分组）；仅更新分组字段，密码保持不变。
export async function moveConnectionToGroup(id: string, groupId: string): Promise<void> {
  const c = state.connections.find((x) => x.id === id)
  if (!c || (c.groupId || '') === groupId) return
  const input: ConnectionInput = {
    name: c.name,
    type: engineOf(c),
    host: c.host,
    port: c.port,
    user: c.user,
    password: '',
    clearPassword: false,
    database: c.database || '',
    charset: c.charset || '',
    connectTimeout: c.connectTimeout,
    accessMode: c.accessMode,
    groupId,
  }
  const res = await api.updateConnection(id, input)
  const idx = state.connections.findIndex((x) => x.id === id)
  if (idx >= 0) state.connections[idx] = res.connection
}

// createGroup 创建分组；若同种类下已存在同名分组则直接复用（保存时输入新分组名不会重复创建）。
export async function createGroup(kind: GroupKind, name: string): Promise<Group> {
  const trimmed = name.trim()
  const existing = state.groups.find((g) => g.kind === kind && g.name === trimmed)
  if (existing) return existing
  const res = await api.createGroup(kind, trimmed)
  state.groups.push(res.group)
  return res.group
}

export async function renameGroup(id: string, name: string): Promise<Group> {
  const res = await api.renameGroup(id, name)
  const idx = state.groups.findIndex((g) => g.id === id)
  if (idx >= 0) state.groups[idx] = res.group
  return res.group
}

export async function deleteGroup(id: string): Promise<void> {
  await api.deleteGroup(id)
  state.groups = state.groups.filter((g) => g.id !== id)
  // 与后端一致：删除分组后成员变为未分组，数据本身保留
  for (const c of state.connections) {
    if (c.groupId === id) c.groupId = ''
  }
}

export async function reloadConnections() {
  const res = await api.listConnections()
  state.connections = res.connections
  if (state.activeConnId && !state.connections.some((c) => c.id === state.activeConnId)) {
    state.activeConnId = ''
    state.databases = []
    state.activeDb = ''
  }
}

export async function selectConnection(id: string) {
  if (state.activeConnId === id && state.databases.length) return
  state.activeConnId = id
  state.activeDb = ''
  state.databases = []
  state.dbError = ''
  setPref('querynest.lastConn', id)
  await loadDatabases(id)
}

export async function loadDatabases(connId: string) {
  if (!connId) return
  state.dbLoading = true
  state.dbError = ''
  state.status[connId] = { state: 'loading', version: state.status[connId]?.version }
  try {
    const res = await api.listDatabases(connId)
    if (state.activeConnId !== connId) return
    state.databases = res.databases
    state.status[connId] = { state: 'ok', version: res.version }
    const conn = state.connections.find((c) => c.id === connId)
    const saved = getPref(`querynest.lastDb.${connId}`) || ''
    // 默认选中库只从当前账号可访问的数据库中选取，避免把无权访问的默认库设为当前库
    const pick = [state.activeDb, saved, conn?.database || ''].find((n) => n && res.databases.some((d) => d.name === n))
    if (pick) setActiveDb(pick, false)
    else if (state.activeDb && !res.databases.some((d) => d.name === state.activeDb)) state.activeDb = ''
  } catch (e) {
    if (state.activeConnId !== connId) return
    state.dbError = errorMessage(e)
    state.status[connId] = { state: 'error', message: state.dbError }
    state.databases = []
  } finally {
    if (state.activeConnId === connId) state.dbLoading = false
  }
}

export function setActiveDb(db: string, track = true) {
  state.activeDb = db
  if (state.activeConnId) {
    setPref(`querynest.lastDb.${state.activeConnId}`, db)
    if (track && db && connEngine(state.activeConnId) !== 'redis') recordDbUsage(state.activeConnId, db)
  }
}

// ensureDbUsage 读取（并缓存到响应式状态）指定数据源的数据库使用频次。
export function ensureDbUsage(connId: string): Record<string, number> {
  if (!connId) return {}
  const cached = state.dbUsage[connId]
  if (cached) return cached
  const usage: Record<string, number> = {}
  try {
    const raw = getPref(`querynest.dbUsage.${connId}`)
    const parsed = raw ? JSON.parse(raw) : null
    if (parsed && typeof parsed === 'object') {
      for (const [name, count] of Object.entries(parsed)) {
        if (typeof count === 'number' && count > 0) usage[name] = count
      }
    }
  } catch {
    /* ignore */
  }
  state.dbUsage[connId] = usage
  return usage
}

function recordDbUsage(connId: string, db: string) {
  const usage = ensureDbUsage(connId)
  usage[db] = (usage[db] || 0) + 1
  setPref(`querynest.dbUsage.${connId}`, JSON.stringify(usage))
}

export async function loadObjects(db: string, force = false) {
  const connId = state.activeConnId
  if (!connId || !db) return
  const key = objKey(connId, db)
  if (state.objects[key] && !force) return
  state.objectsLoading[key] = true
  delete state.objectsError[key]
  try {
    const res = await api.listObjects(connId, db)
    state.objects[key] = res.tables
    state.sqlTables[key] = res.tables
  } catch (e) {
    state.objectsError[key] = errorMessage(e)
  } finally {
    state.objectsLoading[key] = false
  }
}

export async function refreshObjects(db: string, connId = state.activeConnId) {
  if (!connId || !db) return
  const key = objKey(connId, db)
  state.objectsLoading[key] = true
  try {
    const res = await api.listObjects(connId, db)
    state.objects[key] = res.tables
    state.sqlTables[key] = res.tables
    delete state.objectsError[key]
  } catch (e) {
    state.objectsError[key] = errorMessage(e)
  } finally {
    state.objectsLoading[key] = false
  }
}

export async function loadSqlTables(connId: string, db: string) {
  const key = objKey(connId, db)
  if (state.sqlTablesLoading[key]) return
  state.sqlTablesLoading[key] = true
  try {
    const res = await api.listObjects(connId, db)
    state.sqlTables[key] = res.tables
  } catch {
    // 拉取失败保留已有缓存，下次打开查询页再重试
  } finally {
    delete state.sqlTablesLoading[key]
  }
}

export function dropObjectsCache(connId: string) {
  for (const k of Object.keys(state.objects)) {
    if (k.startsWith(connId + ':')) delete state.objects[k]
  }
}

export function touchTable(connId: string, db: string, table: string) {
  const key = tableKey(connId, db, table)
  state.tableRev[key] = (state.tableRev[key] || 0) + 1
}

function pushTab(tab: Omit<Tab, 'key'> & { key?: string }): Tab {
  const key = tab.key || `${tab.type}:${++tabSeq}`
  const exist = state.tabs.find((t) => t.key === key)
  if (exist) {
    state.activeTabKey = key
    return exist
  }
  const full: Tab = { ...tab, key }
  state.tabs.push(full)
  state.activeTabKey = key
  return full
}

// 表统一打开为多标签视图（字段 / 索引 / 数据 / 建表 SQL），与 Sequel ACE 的表窗口一致。
export function openDataTab(connId: string, db: string, table: string) {
  return openStructureTab(connId, db, table)
}

export function openStructureTab(connId: string, db: string, table: string) {
  return pushTab({ type: 'structure', title: table, connId, db, table, key: `structure:${connId}:${db}:${table}` })
}

export function openDatabaseTab(connId: string, db: string) {
  return pushTab({ type: 'dbinfo', title: `${db} · 信息`, connId, db, key: `dbinfo:${connId}:${db}` })
}

export function openSqlTab(connId: string, db: string, sql = '') {
  sqlSeq += 1
  return pushTab({ type: 'sql', title: `查询 ${sqlSeq}`, connId, db, key: `sql:${++tabSeq}` })
}

export function openQuickSql(template = '', db = '') {
  state.quickSql = { visible: true, seq: state.quickSql.seq + 1, template, db: db || state.activeDb }
}

export function closeQuickSql() {
  state.quickSql.visible = false
}

// requestSmartRun 通知当前 SQL 标签页执行「智能执行」：先高亮光标处最近完整 SQL，再按一次才执行。
export function requestSmartRun() {
  state.smartRun.seq += 1
}

// injectSql 把 SQL 写入指定 SQL 标签页的编辑器（替代 ref 透传，面板与标签页解耦）。
export function injectSql(tabKey: string, sql: string) {
  state.sqlInject = { tabKey, sql, seq: state.sqlInject.seq + 1 }
}

// openSqlWithText 确保当前数据源有一个 SQL 标签页，并把文本写入其编辑器。
export function openSqlWithText(connId: string, db: string, text: string) {
  const active = state.tabs.find((t) => t.key === state.activeTabKey && t.type === 'sql' && t.connId === connId)
  const target = active || state.tabs.find((t) => t.type === 'sql' && t.connId === connId) || openSqlTab(connId, db)
  target.db = db
  state.activeTabKey = target.key
  injectSql(target.key, text)
  return target
}

// openRedisTab 打开 Redis 命令控制台（独立于 SQL 工作台的查询界面）。
export function openRedisTab(connId: string, db: string) {
  const n = state.tabs.filter((t) => t.type === 'redis' && t.connId === connId).length + 1
  return pushTab({ type: 'redis', title: `Redis 控制台 ${n}`, connId, db, key: `redis:${++tabSeq}` })
}

export function openRedisKeyTab(connId: string, db: string, key: string) {
  const title = key.length > 28 ? key.slice(0, 28) + '…' : key
  return pushTab({ type: 'rediskey', title, connId, db, table: key, key: `rediskey:${connId}:${db}:${key}` })
}

// applySqlFileRename 把 SQL 文件库中的重命名同步到所有绑定该文件的查询标签。
export function applySqlFileRename(fileId: string, name: string) {
  for (const t of state.tabs) {
    if (t.fileId === fileId) t.title = name
  }
}

// bumpRedis 通知键浏览器重新扫描当前逻辑库（命令或键详情发生写入后调用）。
export function bumpRedis() {
  state.redisRev += 1
}

export function closeTab(key: string) {
  const idx = state.tabs.findIndex((t) => t.key === key)
  if (idx < 0) return
  state.tabs.splice(idx, 1)
  if (state.activeTabKey === key) {
    const next = state.tabs[idx] || state.tabs[idx - 1]
    state.activeTabKey = next ? next.key : ''
  }
}

function closeTabsWhere(pred: (t: Tab) => boolean) {
  const removed = new Set(state.tabs.filter(pred).map((t) => t.key))
  if (!removed.size) return
  state.tabs = state.tabs.filter((t) => !pred(t))
  if (removed.has(state.activeTabKey)) {
    state.activeTabKey = state.tabs.length ? state.tabs[state.tabs.length - 1].key : ''
  }
}

export function closeTabsByConn(connId: string) {
  closeTabsWhere((t) => t.connId === connId)
}

export function closeTabsForTable(connId: string, db: string, table: string) {
  closeTabsWhere((t) => t.connId === connId && t.db === db && t.table === table)
}

export function closeTabsForDb(connId: string, db: string) {
  closeTabsWhere((t) => t.connId === connId && t.db === db)
}

export async function pingConnection(connId: string): Promise<{ ok: boolean; version?: string; message: string }> {
  try {
    const res = await api.pingConnection(connId)
    if (res.ok) state.status[connId] = { state: 'ok', version: res.version, message: res.message }
    else state.status[connId] = { state: 'error', message: res.message }
    return res
  } catch (e) {
    const message = errorMessage(e)
    state.status[connId] = { state: 'error', message }
    return { ok: false, message }
  }
}

export function tabTypeLabel(type: TabType): string {
  switch (type) {
    case 'sql':
      return 'SQL'
    case 'data':
      return '数据'
    case 'structure':
      return '结构'
    case 'dbinfo':
      return '库信息'
    case 'redis':
      return 'Redis'
    case 'rediskey':
      return '键'
  }
}
