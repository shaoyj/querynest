export type AccessMode = 'readonly' | 'normal' | 'admin'

// 数据源引擎类型；不同引擎拥有独立的查询界面与命令风格。
export type Engine = 'mysql' | 'redis'

export type GroupKind = 'connection' | 'query'

// 数据源分组 / SQL 收藏分组
export interface Group {
  id: string
  kind: GroupKind
  name: string
  sortOrder: number
  createdAt: string
}

export interface Connection {
  id: string
  name: string
  type?: Engine
  host: string
  port: number
  user: string
  database?: string
  charset?: string
  connectTimeout?: number
  accessMode: AccessMode
  groupId?: string
  hasPassword: boolean
  createdAt: string
  updatedAt: string
}

export interface ConnectionInput {
  name: string
  type?: Engine
  host: string
  port: number
  user: string
  password: string
  clearPassword?: boolean
  database?: string
  charset?: string
  connectTimeout?: number
  accessMode: AccessMode
  groupId?: string
  id?: string
}

export interface TestResult {
  ok: boolean
  version?: string
  message: string
  elapsedMs: number
}

export interface Database {
  name: string
  charset: string
  collation: string
  system?: boolean
}

export interface Table {
  name: string
  type: string
  engine?: string
  rows: number
  dataSize: number
  indexSize: number
  comment?: string
  collation?: string
}

export interface Column {
  position: number
  name: string
  type: string
  dataType: string
  nullable: boolean
  default: string | null
  extra: string
  key: string
  comment: string
  charset?: string
  collation?: string
  autoIncrement: boolean
  generated: boolean
}

export interface IndexColumn {
  name: string
  length?: number
  desc?: boolean
}

export interface Index {
  name: string
  unique: boolean
  type: string
  columns: IndexColumn[]
}

export interface TableStructure {
  columns: Column[]
  indexes: Index[]
  primaryKey: string[]
  autoIncrement?: string
  comment: string
  engine?: string
  collation?: string
  ddl: string
}

export type DefaultMode = 'none' | 'null' | 'value' | 'expr'

export interface ColumnDef {
  name: string
  type: string
  notNull: boolean
  defaultMode: DefaultMode
  defaultValue?: string
  autoIncrement?: boolean
  comment?: string
  first?: boolean
  after?: string
}

export interface IndexDef {
  name: string
  primary?: boolean
  unique?: boolean
  columns: IndexColumn[]
}

export type AlterAction =
  | 'add_column'
  | 'modify_column'
  | 'drop_column'
  | 'add_index'
  | 'drop_index'
  | 'rename_table'
  | 'comment'

export interface AlterOp {
  action: AlterAction
  column?: ColumnDef
  originalName?: string
  name?: string
  index?: IndexDef
  newName?: string
  comment?: string
}

export interface CreateTableRequest {
  name: string
  comment?: string
  columns: ColumnDef[]
  indexes: IndexDef[]
}

export interface DdlResult {
  sql: string[]
  executed: boolean
}

export interface ColumnMeta {
  name: string
  type: string
}

export interface BinaryValue {
  $binary: string
  $size: number
  $truncated?: boolean
}

export type CellValue = null | string | number | boolean | BinaryValue | unknown

export interface ExecResult {
  kind: 'rows' | 'exec'
  statement: string
  type: string
  columns?: ColumnMeta[]
  rows?: CellValue[][]
  rowCount: number
  affected: number
  lastInsertId?: number
  truncated: boolean
  elapsedMs: number
  message: string
}

export interface Filter {
  column: string
  op: string
  value: string
  value2?: string
}

export interface Sort {
  column: string
  desc: boolean
}

export interface RowsQuery {
  filters?: Filter[]
  filterLogic?: 'and' | 'or'
  search?: string
  sort?: Sort[]
  page?: number
  pageSize?: number
  count?: boolean
}

export interface RowsResult {
  columns: ColumnMeta[]
  rows: CellValue[][]
  total: number
  page: number
  pageSize: number
  elapsedMs: number
  primaryKey: string[]
  hasPrimaryKey: boolean
  binaryColumns?: string[]
}

export interface CellInput {
  set: boolean
  null?: boolean
  value?: string
}

export interface QueryResponse {
  results: ExecResult[]
  error?: { code: string; message: string }
  elapsedMs: number
  canceled?: boolean
  warnings?: string[]
}

export interface HistoryItem {
  id: string
  connectionId: string
  database: string
  sql: string
  success: boolean
  elapsedMs: number
  executedAt: string
}

export interface Favorite {
  id: string
  connectionId?: string
  database?: string
  groupId?: string
  title?: string
  sql: string
  createdAt: string
}

// ---------- Redis ----------

export type RedisReplyType = 'simple' | 'error' | 'integer' | 'bulk' | 'nil' | 'array'

export interface RedisReply {
  type: RedisReplyType
  text?: string
  int?: number
  items?: RedisReply[]
  truncated?: boolean
  size?: number
}

export interface RedisExecResponse {
  reply?: RedisReply
  error?: { code: string; message: string }
  elapsedMs: number
  canceled?: boolean
  command?: string
}

export interface RedisKeyItem {
  key: string
  type: string
  ttl: number
}

export interface RedisKeysResponse {
  keys: RedisKeyItem[]
  cursor: string
  done: boolean
}

export interface RedisZItem {
  member: string
  score: string
}

export interface RedisStreamEntry {
  id: string
  fields: [string, string][]
}

export interface RedisKeyDetail {
  key: string
  type: string
  exists: boolean
  ttl: number
  length?: number
  truncated?: boolean
  value?: string
  valueSize?: number
  pairs?: [string, string][]
  list?: string[]
  members?: string[]
  zset?: RedisZItem[]
  stream?: RedisStreamEntry[]
}

export type TabType = 'sql' | 'data' | 'structure' | 'dbinfo' | 'redis' | 'rediskey'

export interface Tab {
  key: string
  type: TabType
  title: string
  connId: string
  db: string
  table?: string
  /** 查询标签绑定的本地 .sql 文件绝对路径（保存 / 打开后记录） */
  filePath?: string
}

export interface SqlFileEntry {
  name: string
  path: string
  size?: number
  modifiedAt?: string
}

export interface SqlDirListing {
  dir: string
  parent: string
  home: string
  dirs: SqlFileEntry[]
  files: SqlFileEntry[]
}

export interface SqlFileContent {
  path: string
  name: string
  content: string
  size: number
  modifiedAt: string
}

export type FieldKind = 'int' | 'string' | 'text' | 'date' | 'json' | 'binary' | 'other'

export interface FieldSpec {
  name: string
  type: string
  dataType: string
  nullable: boolean
  default: string | null
  autoIncrement: boolean
  generated: boolean
  comment?: string
  kind: FieldKind
}
