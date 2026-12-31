import { request, requestBlob } from './http'
import type {
  AlterOp, Connection, ConnectionInput, CreateTableRequest, Database, DdlResult, ExecResult,
  Favorite, Group, HistoryItem, QueryResponse, RedisExecResponse, RedisKeyDetail, RedisKeysResponse,
  RowsQuery, RowsResult, SqlFileDetail, SqlFileMeta, Table, TableStructure, TestResult, CellInput,
} from '@/types'

const seg = (s: string) => encodeURIComponent(s)

export const api = {
  meta: () => request<{ version: string; keyring: boolean }>('GET', '/api/meta'),
  getSettings: () => request<{ theme: string; prefs?: Record<string, string> }>('GET', '/api/settings'),
  putSettings: (theme: string) => request<{ theme: string }>('PUT', '/api/settings', { theme }),
  savePrefs: (prefs: Record<string, string | null>) => request<{ ok: boolean }>('PUT', '/api/settings/prefs', { prefs }),

  // 分组（数据源分组 / SQL 收藏分组）
  groups: () => request<{ groups: Group[] }>('GET', '/api/groups'),
  createGroup: (kind: 'connection' | 'query', name: string) => request<{ group: Group }>('POST', '/api/groups', { kind, name }),
  renameGroup: (id: string, name: string) => request<{ group: Group }>('PUT', `/api/groups/${seg(id)}`, { name }),
  deleteGroup: (id: string) => request<{ ok: boolean }>('DELETE', `/api/groups/${seg(id)}`),

  // 数据源
  listConnections: () => request<{ connections: Connection[] }>('GET', '/api/connections'),
  createConnection: (input: ConnectionInput) => request<{ connection: Connection }>('POST', '/api/connections', input),
  updateConnection: (id: string, input: ConnectionInput) => request<{ connection: Connection }>('PUT', `/api/connections/${seg(id)}`, input),
  deleteConnection: (id: string) => request<{ ok: boolean }>('DELETE', `/api/connections/${seg(id)}`),
  testConnection: (input: ConnectionInput) => request<TestResult>('POST', '/api/connections/test', input),
  pingConnection: (id: string) => request<TestResult>('POST', `/api/connections/${seg(id)}/ping`),

  // 数据库
  listDatabases: (connId: string) => request<{ version: string; databases: Database[] }>('GET', `/api/connections/${seg(connId)}/databases`),
  createDatabase: (connId: string, name: string, charset: string, collation: string) =>
    request<{ ok: boolean; sql: string }>('POST', `/api/connections/${seg(connId)}/databases`, { name, charset, collation }),
  dropDatabase: (connId: string, db: string) =>
    request<{ ok: boolean }>('DELETE', `/api/connections/${seg(connId)}/databases/${seg(db)}?confirm=${seg(db)}`),
  databaseInfo: (connId: string, db: string) =>
    request<{ info: Database; ddl: string }>('GET', `/api/connections/${seg(connId)}/databases/${seg(db)}/info`),
  listObjects: (connId: string, db: string) =>
    request<{ tables: Table[]; elapsedMs: number }>('GET', `/api/connections/${seg(connId)}/databases/${seg(db)}/objects`),

  // 表结构
  createTable: (connId: string, db: string, req: CreateTableRequest, preview: boolean) =>
    request<DdlResult>('POST', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables${preview ? '?preview=1' : ''}`, req),
  structure: (connId: string, db: string, table: string) =>
    request<TableStructure>('GET', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/structure`),
  alterTable: (connId: string, db: string, table: string, ops: AlterOp[], preview: boolean) =>
    request<DdlResult>('POST', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/alter${preview ? '?preview=1' : ''}`, { ops }),
  dropTable: (connId: string, db: string, table: string) =>
    request<{ ok: boolean }>('DELETE', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}?confirm=${seg(table)}`),

  // 记录
  queryRows: (connId: string, db: string, table: string, q: RowsQuery) =>
    request<RowsResult>('POST', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows/query`, q),
  insertRow: (connId: string, db: string, table: string, values: Record<string, CellInput>) =>
    request<{ ok: boolean; lastInsertId: number }>('POST', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows`, { values }),
  updateRow: (connId: string, db: string, table: string, old: Record<string, unknown>, changes: Record<string, CellInput>) =>
    request<{ ok: boolean; affected: number }>('PUT', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows`, { old, changes }),
  deleteRows: (connId: string, db: string, table: string, rows: Record<string, unknown>[]) =>
    request<{ ok: boolean; deleted: number }>('DELETE', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows`, { rows }),
  duplicateRow: (connId: string, db: string, table: string, row: Record<string, unknown>) =>
    request<{ ok: boolean; lastInsertId: number }>('POST', `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows/duplicate`, { row }),
  exportRows: (connId: string, db: string, table: string, q: RowsQuery) =>
    requestBlob(`/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows/export`, q),

  // SQL 工作台
  query: (payload: { queryId?: string; connectionId: string; database?: string; sql: string; maxRows?: number; timeoutMs?: number }, signal?: AbortSignal) =>
    request<QueryResponse>('POST', '/api/query', payload, signal),
  cancelQuery: (queryId: string) => request<{ ok: boolean; canceled: boolean }>('POST', '/api/query/cancel', { queryId }),
  history: (connId?: string) => request<{ history: HistoryItem[] }>('GET', `/api/history${connId ? `?connectionId=${seg(connId)}` : ''}`),
  clearHistory: () => request<{ ok: boolean }>('DELETE', '/api/history'),
  favorites: () => request<{ favorites: Favorite[] }>('GET', '/api/favorites'),
  addFavorite: (payload: { connectionId?: string; database?: string; groupId?: string; title?: string; sql: string }) =>
    request<{ favorite: Favorite }>('POST', '/api/favorites', payload),
  updateFavorite: (id: string, payload: { title?: string; groupId?: string }) =>
    request<{ favorite: Favorite }>('PUT', `/api/favorites/${seg(id)}`, payload),
  deleteFavorite: (id: string) => request<{ ok: boolean }>('DELETE', `/api/favorites/${seg(id)}`),

  // 导出（CSV / Excel）与 CSV 导入
  exportResult: (payload: { format: 'csv' | 'xlsx'; columns: string[]; rows: unknown[][]; name?: string }) =>
    requestBlob('/api/export', payload),
  importCsv: (connId: string, db: string, table: string, payload: { csv: string; hasHeader?: boolean; delimiter?: string; emptyAsNull?: boolean }) =>
    request<{ inserted: number; rows: number; columns: string[] }>(
      'POST',
      `/api/connections/${seg(connId)}/databases/${seg(db)}/tables/${seg(table)}/rows/import`,
      payload,
    ),

  // SQL 文件库（保存在本地 SQLite 的查询文件，支持文件夹分组）
  listSqlFiles: () => request<{ files: SqlFileMeta[] }>('GET', '/api/sql-files'),
  createSqlFile: (payload: { name: string; content: string; folder?: string }) =>
    request<SqlFileMeta>('POST', '/api/sql-files', payload),
  readSqlFile: (fileId: string) => request<SqlFileDetail>('GET', `/api/sql-files/${seg(fileId)}`),
  updateSqlFile: (fileId: string, payload: { name?: string; content?: string; folder?: string }) =>
    request<SqlFileMeta>('PUT', `/api/sql-files/${seg(fileId)}`, payload),
  renameSqlFolder: (folder: string, name: string) =>
    request<{ folder: string; files: number }>('PUT', `/api/sql-files/folders/${seg(folder)}`, { name }),
  deleteSqlFolder: (folder: string) =>
    request<{ folder: string; moved: number }>('DELETE', `/api/sql-files/folders/${seg(folder)}`),

  // Redis：命令执行与键浏览（与 SQL 工作台相互独立）
  redisExec: (payload: { queryId?: string; connectionId: string; db?: string; args?: string[]; command?: string; timeoutMs?: number }) =>
    request<RedisExecResponse>('POST', '/api/redis/exec', payload),
  redisKeys: (connId: string, db: string, pattern: string, cursor: string, count = 200) =>
    request<RedisKeysResponse>(
      'GET',
      `/api/redis/keys?connectionId=${seg(connId)}&db=${seg(db)}&pattern=${seg(pattern)}&cursor=${seg(cursor)}&count=${count}`,
    ),
  redisKey: (connId: string, db: string, key: string) =>
    request<RedisKeyDetail>('GET', `/api/redis/key?connectionId=${seg(connId)}&db=${seg(db)}&key=${seg(key)}`),
}

export type { ExecResult }
