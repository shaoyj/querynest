// 内置常用语句模板注册表：每个模板声明参数表单、命令生成逻辑与所需权限。
// 新增模板只需在这里追加一条定义，面板会自动渲染分类、表单与实时预览。

export type QuickSqlEngine = 'mysql' | 'redis'
export type QuickSqlCategoryId =
  | 'account' | 'database' | 'table' | 'dml' | 'ddl' | 'diagnose'
  | 'redis-browse' | 'redis-data' | 'redis-admin'
export type QuickSqlRequire = 'read' | 'normal' | 'admin'
export type QuickSqlFieldType = 'text' | 'password' | 'select' | 'multiselect' | 'textarea' | 'switch'
export type QuickSqlValues = Record<string, string | string[] | boolean>

export interface QuickSqlOption {
  label: string
  value: string
}

export interface QuickSqlField {
  key: string
  label: string
  type?: QuickSqlFieldType
  placeholder?: string
  hint?: string
  required?: boolean
  /** 独占整行（默认短字段两列排布） */
  wide?: boolean
  /** 密码字段生成「重新生成」按钮 */
  regen?: boolean
  default?: string | string[] | boolean | ((ctx: QuickSqlContext) => string | string[] | boolean)
  options?: QuickSqlOption[]
  /** 返回非空字符串表示校验失败原因 */
  validate?: (value: string, values: QuickSqlValues) => string
}

export interface QuickSqlContext {
  /** 当前上下文数据库（来自 SQL 标签页或侧栏选中库） */
  db: string
}

export interface QuickSqlTemplate {
  id: string
  category: QuickSqlCategoryId
  /** 适用数据源引擎，缺省为 mysql */
  engine?: QuickSqlEngine
  title: string
  desc: string
  icon: string
  requires: QuickSqlRequire
  /** 只读模板（SHOW / SELECT / 只读命令），执行后无需刷新架构 */
  readonly?: boolean
  /** 破坏性模板，执行前需要二次确认 */
  danger?: boolean
  keywords?: string
  fields: QuickSqlField[]
  build: (v: QuickSqlValues, ctx: QuickSqlContext) => string
}

export interface QuickSqlCategory {
  id: QuickSqlCategoryId
  /** 所属数据源引擎，缺省为 mysql */
  engine?: QuickSqlEngine
  title: string
  desc: string
  icon: string
}

const MYSQL_CATEGORIES: QuickSqlCategory[] = [
  { id: 'account', title: '账号与权限', desc: '建账号、授权、改密与回收权限', icon: 'Key' },
  { id: 'database', title: '数据库', desc: '新建、调整字符集与删除数据库', icon: 'Coin' },
  { id: 'table', title: '表与结构', desc: '新建表、复制结构与清理表', icon: 'Grid' },
  { id: 'dml', title: 'DML 数据操作', desc: '查询、插入、更新与删除表数据', icon: 'EditPen' },
  { id: 'ddl', title: 'DDL 结构变更', desc: '改字段、调属性、加删索引与表定义变更', icon: 'Tools' },
  { id: 'diagnose', title: '诊断与查询', desc: '表体积、连接进程与服务器状态', icon: 'Odometer' },
]

const REDIS_CATEGORIES: QuickSqlCategory[] = [
  { id: 'redis-browse', engine: 'redis', title: '键与浏览', desc: '扫描键、查看类型与过期时间', icon: 'Search' },
  { id: 'redis-data', engine: 'redis', title: '数据读写', desc: '读取或修改字符串、哈希、列表与集合', icon: 'EditPen' },
  { id: 'redis-admin', engine: 'redis', title: '运维与诊断', desc: '服务器信息、配置、连接与慢日志', icon: 'Odometer' },
]

export const QUICK_SQL_CATEGORIES: QuickSqlCategory[] = [...MYSQL_CATEGORIES, ...REDIS_CATEGORIES]

/** 模板/分类所属引擎（缺省 mysql），用于按当前数据源过滤常用语句。 */
export function engineOfCategory(cat: QuickSqlCategory): QuickSqlEngine {
  return cat.engine || 'mysql'
}

export function templateEngine(tpl: QuickSqlTemplate): QuickSqlEngine {
  return tpl.engine || 'mysql'
}

/** 返回指定引擎的分类，Redis 数据源不会展示 MySQL 模板与分类。 */
export function categoriesForEngine(engine: QuickSqlEngine): QuickSqlCategory[] {
  return QUICK_SQL_CATEGORIES.filter((c) => engineOfCategory(c) === engine)
}

/** 返回指定引擎的模板列表，用于按当前数据源过滤常用语句。 */
export function templatesForEngine(engine: QuickSqlEngine): QuickSqlTemplate[] {
  return QUICK_SQL_TEMPLATES.filter((t) => templateEngine(t) === engine)
}

export const REQUIRE_LABEL: Record<QuickSqlRequire, string> = {
  read: '只读可用',
  normal: '普通模式',
  admin: '仅管理模式',
}

// ---------- SQL 字面量辅助 ----------

export function quoteIdent(name: string): string {
  return '`' + name.replace(/`/g, '``') + '`'
}

export function quoteStr(value: string): string {
  return "'" + value.replace(/\\/g, '\\\\').replace(/'/g, "''") + "'"
}

function sv(v: QuickSqlValues, key: string): string {
  const raw = v[key]
  return typeof raw === 'string' ? raw.trim() : ''
}

function arr(v: QuickSqlValues, key: string): string[] {
  const raw = v[key]
  return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === 'string') : []
}

export function randomPassword(len = 14): string {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*'
  const buf = new Uint32Array(len)
  crypto.getRandomValues(buf)
  return Array.from(buf, (n) => chars[n % chars.length]).join('')
}

// ---------- Redis 命令辅助 ----------

/** 把参数值编码为 redis-cli 风格命令行参数：安全字符直出，含空白/引号/反斜杠时用双引号转义。 */
function redisArg(value: string): string {
  const raw = value.trim()
  if (!raw) return '""'
  if (/^[^\s"'\\]+$/.test(raw)) return raw
  return (
    '"' +
    raw
      .replace(/\\/g, '\\\\')
      .replace(/"/g, '\\"')
      .replace(/\n/g, '\\n')
      .replace(/\r/g, '\\r')
      .replace(/\t/g, '\\t') +
    '"'
  )
}

function redisKeyRule(label = '键名') {
  return (value: string): string => {
    const t = value.trim()
    if (!t) return `请输入${label}`
    if (t.length > 512) return `${label}不能超过 512 个字符`
    if (/[\u0000-\u001f\u007f]/.test(t)) return `${label}不能包含控制字符`
    return ''
  }
}

function redisIntRule(label: string, allowNegative = true, allowEmpty = false) {
  return (value: string): string => {
    const t = value.trim()
    if (!t && allowEmpty) return ''
    if (!/^-?\d+$/.test(t)) return `${label}必须是整数`
    if (!allowNegative && t.startsWith('-')) return `${label}不能为负数`
    if (!allowEmpty && !t) return `请输入${label}`
    return ''
  }
}

const REDIS_CONFIG_PARAM = /^[A-Za-z][A-Za-z0-9_-]*$/

// ---------- 参数校验 ----------

function identRule(label: string) {
  return (value: string): string => {
    const t = value.trim()
    if (!t) return `请输入${label}`
    if (t.length > 64) return `${label}不能超过 64 个字符`
    if (/[\u0000-\u001f]/.test(t)) return `${label}不能包含控制字符`
    return ''
  }
}

function accountRule(label: string) {
  return (value: string): string => {
    const t = value.trim()
    if (!t) return `请输入${label}`
    if (t.length > 32) return `${label}不能超过 32 个字符`
    if (/\s/.test(t)) return `${label}不能包含空白字符`
    return ''
  }
}

function pwdRule(value: string): string {
  if (!value) return '请输入密码'
  if (value.length < 6) return '密码至少 6 位'
  if (value.length > 128) return '密码不能超过 128 个字符'
  return ''
}

function splitColumns(raw: string): string[] {
  return raw.split(',').map((s) => s.trim()).filter(Boolean)
}

function columnListRule(label = '列名') {
  return (value: string): string => {
    const cols = splitColumns(value)
    if (!cols.length) return `请填写至少一个${label}`
    for (const c of cols) {
      const msg = identRule(label)(c)
      if (msg) return msg
    }
    return ''
  }
}

/** 按逗号切分 SQL 值列表，引号内的逗号不切分（用于插入模板的值校验与整理） */
function splitSqlList(input: string): string[] {
  const out: string[] = []
  let cur = ''
  let quote = ''
  for (let i = 0; i < input.length; i++) {
    const ch = input[i]
    if (quote) {
      cur += ch
      if (ch === '\\' && i + 1 < input.length) cur += input[++i]
      else if (ch === quote) {
        if (input[i + 1] === quote) cur += input[++i]
        else quote = ''
      }
      continue
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      quote = ch
      cur += ch
      continue
    }
    if (ch === ',') {
      out.push(cur.trim())
      cur = ''
      continue
    }
    cur += ch
  }
  if (cur.trim() || out.length) out.push(cur.trim())
  return out
}

export function initialValues(tpl: QuickSqlTemplate, ctx: QuickSqlContext): QuickSqlValues {
  const values: QuickSqlValues = {}
  for (const f of tpl.fields) {
    if (typeof f.default === 'function') {
      const d = f.default(ctx)
      values[f.key] = Array.isArray(d) ? [...d] : d
    } else if (f.default !== undefined) {
      values[f.key] = Array.isArray(f.default) ? [...f.default] : f.default
    } else if (f.type === 'switch') {
      values[f.key] = false
    } else if (f.type === 'multiselect') {
      values[f.key] = []
    } else {
      values[f.key] = ''
    }
  }
  return values
}

export function validateFields(tpl: QuickSqlTemplate, values: QuickSqlValues): Record<string, string> {
  const errors: Record<string, string> = {}
  for (const f of tpl.fields) {
    const raw = values[f.key]
    const empty =
      raw === undefined || raw === null || (typeof raw === 'string' && !raw.trim()) || (Array.isArray(raw) && !raw.length)
    if (f.required && empty) {
      errors[f.key] = f.type === 'multiselect' ? `请选择${f.label}` : `请输入${f.label}`
      continue
    }
    if (f.validate && typeof raw === 'string' && !(f.required && empty)) {
      const msg = f.validate(raw, values)
      if (msg) errors[f.key] = msg
    }
  }
  return errors
}

export function optionsOf(field: QuickSqlField): QuickSqlOption[] {
  return field.options || []
}

// ---------- 公共字段 ----------

const PRIVILEGES: QuickSqlOption[] = [
  { label: 'SELECT', value: 'SELECT' },
  { label: 'INSERT', value: 'INSERT' },
  { label: 'UPDATE', value: 'UPDATE' },
  { label: 'DELETE', value: 'DELETE' },
  { label: 'CREATE', value: 'CREATE' },
  { label: 'DROP', value: 'DROP' },
  { label: 'ALTER', value: 'ALTER' },
  { label: 'INDEX', value: 'INDEX' },
  { label: 'CREATE VIEW', value: 'CREATE VIEW' },
  { label: 'SHOW VIEW', value: 'SHOW VIEW' },
  { label: 'EXECUTE', value: 'EXECUTE' },
  { label: 'ALL PRIVILEGES', value: 'ALL PRIVILEGES' },
]

function privilegeText(selected: string[]): string {
  if (!selected.length) return 'SELECT'
  if (selected.includes('ALL PRIVILEGES')) return 'ALL PRIVILEGES'
  return selected.join(', ')
}

function grantTarget(db: string): string {
  return !db || db === '*' ? '*.*' : `${quoteIdent(db)}.*`
}

function userField(): QuickSqlField {
  return {
    key: 'user',
    label: '账号名',
    placeholder: '例如 app_user',
    required: true,
    default: 'app_user',
    validate: accountRule('账号名'),
  }
}

function hostField(): QuickSqlField {
  return {
    key: 'host',
    label: '来源主机',
    placeholder: '% 表示任意主机',
    required: true,
    default: '%',
    hint: 'localhost 仅本机；% 任意主机；也可填 192.168.%',
    validate: (v) => (v.trim() ? '' : '请输入来源主机'),
  }
}

function passwordField(): QuickSqlField {
  return {
    key: 'password',
    label: '密码',
    type: 'password',
    placeholder: '至少 6 位',
    required: true,
    regen: true,
    default: () => randomPassword(),
    validate: pwdRule,
    hint: '已自动生成随机强密码，可修改或重新生成',
  }
}

function databaseField(required = true): QuickSqlField {
  return {
    key: 'database',
    label: '数据库',
    placeholder: '例如 shop',
    required,
    default: (ctx) => ctx.db || '*',
    hint: '* 表示所有数据库（*.*）',
    validate: required ? identRule('数据库名') : (v) => (v.trim() === '*' ? '' : identRule('数据库名')(v)),
  }
}

function tableField(label = '表名', placeholder = '例如 orders'): QuickSqlField {
  return {
    key: 'table',
    label,
    placeholder,
    required: true,
    validate: identRule(label),
  }
}

const CHARSET_OPTIONS: QuickSqlOption[] = [
  { label: 'utf8mb4（推荐）', value: 'utf8mb4' },
  { label: 'gbk', value: 'gbk' },
  { label: 'gb18030', value: 'gb18030' },
  { label: 'latin1', value: 'latin1' },
]

const COLLATION_OPTIONS: QuickSqlOption[] = [
  { label: '字符集默认', value: '' },
  { label: 'utf8mb4_general_ci', value: 'utf8mb4_general_ci' },
  { label: 'utf8mb4_unicode_ci', value: 'utf8mb4_unicode_ci' },
  { label: 'utf8mb4_0900_ai_ci（MySQL 8）', value: 'utf8mb4_0900_ai_ci' },
  { label: 'utf8mb4_bin', value: 'utf8mb4_bin' },
  { label: 'gbk_chinese_ci', value: 'gbk_chinese_ci' },
  { label: 'gbk_bin', value: 'gbk_bin' },
  { label: 'latin1_swedish_ci', value: 'latin1_swedish_ci' },
]

const TIMESTAMP_COLUMNS = [
  "`created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间'",
  "`updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'",
]

const TABLE_PRESETS: Record<string, { label: string; columns: string[]; keys: string[] }> = {
  basic: {
    label: '通用业务表',
    columns: [
      "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键'",
      "`name` VARCHAR(100) NOT NULL DEFAULT '' COMMENT '名称'",
      "`status` TINYINT NOT NULL DEFAULT 1 COMMENT '状态'",
      "`remark` VARCHAR(500) NULL DEFAULT NULL COMMENT '备注'",
      ...TIMESTAMP_COLUMNS,
    ],
    keys: ['PRIMARY KEY (`id`)'],
  },
  user: {
    label: '用户表',
    columns: [
      "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键'",
      "`username` VARCHAR(64) NOT NULL COMMENT '登录名'",
      "`password_hash` VARCHAR(255) NOT NULL COMMENT '密码哈希'",
      "`nickname` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '昵称'",
      "`status` TINYINT NOT NULL DEFAULT 1 COMMENT '状态：1 正常 0 禁用'",
      '`last_login_at` DATETIME NULL DEFAULT NULL COMMENT \'最近登录时间\'',
      ...TIMESTAMP_COLUMNS,
    ],
    keys: ['PRIMARY KEY (`id`)', 'UNIQUE KEY `uk_username` (`username`)'],
  },
  order: {
    label: '订单表',
    columns: [
      "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键'",
      "`order_no` VARCHAR(64) NOT NULL COMMENT '订单号'",
      "`user_id` BIGINT UNSIGNED NOT NULL COMMENT '用户 ID'",
      "`amount` DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '金额'",
      "`status` TINYINT NOT NULL DEFAULT 0 COMMENT '状态'",
      ...TIMESTAMP_COLUMNS,
    ],
    keys: ['PRIMARY KEY (`id`)', 'UNIQUE KEY `uk_order_no` (`order_no`)', 'KEY `idx_user_id` (`user_id`)'],
  },
  log: {
    label: '操作日志表',
    columns: [
      "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键'",
      "`level` VARCHAR(16) NOT NULL DEFAULT 'INFO' COMMENT '级别'",
      "`message` TEXT NULL COMMENT '内容'",
      "`created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间'",
    ],
    keys: ['PRIMARY KEY (`id`)', 'KEY `idx_created_at` (`created_at`)'],
  },
}

const DEFAULT_CUSTOM_COLUMNS = [
  "`id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键'",
  "`name` VARCHAR(100) NOT NULL DEFAULT '' COMMENT '名称'",
  "`status` TINYINT NOT NULL DEFAULT 1 COMMENT '状态'",
  ...TIMESTAMP_COLUMNS,
  'PRIMARY KEY (`id`)',
].join('\n')

function tableCommentClause(comment: string): string {
  return comment ? ` COMMENT=${quoteStr(comment)}` : ''
}

function buildCreateTable(
  table: string,
  comment: string,
  lines: string[],
): string {
  const body = lines.map((l) => `  ${l}`).join(',\n')
  return `CREATE TABLE IF NOT EXISTS ${quoteIdent(table)} (\n${body}\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4${tableCommentClause(comment)};`
}

// ---------- 模板 ----------

export const QUICK_SQL_TEMPLATES: QuickSqlTemplate[] = [
  // ===== 账号与权限 =====
  {
    id: 'account-grant',
    category: 'account',
    title: '新建账号并授权',
    desc: '创建带密码的账号，并把指定库的读写权限授予该账号',
    icon: 'UserFilled',
    requires: 'admin',
    keywords: 'create user grant 账号 用户 权限 授权',
    fields: [userField(), hostField(), passwordField(), databaseField(), {
      key: 'privileges',
      label: '授予权限',
      type: 'multiselect',
      wide: true,
      required: true,
      default: ['SELECT', 'INSERT', 'UPDATE', 'DELETE'],
      options: PRIVILEGES,
      hint: '按住 Ctrl/⌘ 可多选；勾选 ALL PRIVILEGES 表示除 GRANT OPTION 外的全部权限',
    }],
    build: (v) => {
      const acct = `${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))}`
      const target = grantTarget(sv(v, 'database'))
      return [
        `CREATE USER IF NOT EXISTS ${acct} IDENTIFIED BY ${quoteStr(sv(v, 'password'))};`,
        `GRANT ${privilegeText(arr(v, 'privileges'))} ON ${target} TO ${acct};`,
        'FLUSH PRIVILEGES;',
      ].join('\n')
    },
  },
  {
    id: 'account-create',
    category: 'account',
    title: '仅新建账号',
    desc: '只创建一个带密码的账号，暂不授予任何权限',
    icon: 'User',
    requires: 'admin',
    keywords: 'create user 账号 用户',
    fields: [userField(), hostField(), passwordField()],
    build: (v) =>
      `CREATE USER IF NOT EXISTS ${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))} IDENTIFIED BY ${quoteStr(sv(v, 'password'))};`,
  },
  {
    id: 'account-password',
    category: 'account',
    title: '修改账号密码',
    desc: '重置已有账号的登录密码',
    icon: 'Lock',
    requires: 'admin',
    keywords: 'alter user password 改密 密码',
    fields: [userField(), hostField(), passwordField()],
    build: (v) =>
      [
        `ALTER USER ${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))} IDENTIFIED BY ${quoteStr(sv(v, 'password'))};`,
        'FLUSH PRIVILEGES;',
      ].join('\n'),
  },
  {
    id: 'account-grant-more',
    category: 'account',
    title: '追加授权',
    desc: '给已有账号追加某个库的权限',
    icon: 'Key',
    requires: 'admin',
    keywords: 'grant 授权 权限 追加',
    fields: [userField(), hostField(), databaseField(), {
      key: 'privileges',
      label: '追加权限',
      type: 'multiselect',
      wide: true,
      required: true,
      default: ['SELECT'],
      options: PRIVILEGES,
    }],
    build: (v) => {
      const acct = `${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))}`
      return `GRANT ${privilegeText(arr(v, 'privileges'))} ON ${grantTarget(sv(v, 'database'))} TO ${acct};\nFLUSH PRIVILEGES;`
    },
  },
  {
    id: 'account-revoke',
    category: 'account',
    title: '回收权限',
    desc: '收回账号在指定库上的部分或全部权限',
    icon: 'Unlock',
    requires: 'admin',
    keywords: 'revoke 回收 权限',
    fields: [userField(), hostField(), databaseField(), {
      key: 'privileges',
      label: '回收权限',
      type: 'multiselect',
      wide: true,
      required: true,
      default: ['INSERT', 'UPDATE', 'DELETE'],
      options: PRIVILEGES,
      hint: '选择 ALL PRIVILEGES 将回收该库上的全部权限',
    }],
    build: (v) => {
      const acct = `${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))}`
      return `REVOKE ${privilegeText(arr(v, 'privileges'))} ON ${grantTarget(sv(v, 'database'))} FROM ${acct};`
    },
  },
  {
    id: 'account-show-grants',
    category: 'account',
    title: '查看账号授权',
    desc: '查看某个账号当前拥有的全部权限',
    icon: 'Search',
    requires: 'read',
    readonly: true,
    keywords: 'show grants 查看 权限 授权',
    fields: [userField(), hostField()],
    build: (v) => `SHOW GRANTS FOR ${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))};`,
  },
  {
    id: 'account-list',
    category: 'account',
    title: '查看已有账号',
    desc: '列出 MySQL 中的所有账号及来源主机',
    icon: 'List',
    requires: 'read',
    readonly: true,
    keywords: 'select mysql.user 账号 用户 列表',
    fields: [],
    build: () => 'SELECT user AS `账号`, host AS `来源主机` FROM mysql.user ORDER BY user, host;',
  },
  {
    id: 'account-drop',
    category: 'account',
    title: '删除账号',
    desc: '删除指定账号及其权限，操作不可恢复',
    icon: 'Delete',
    requires: 'admin',
    danger: true,
    keywords: 'drop user 删除 账号',
    fields: [userField(), hostField()],
    build: (v) => `DROP USER IF EXISTS ${quoteStr(sv(v, 'user'))}@${quoteStr(sv(v, 'host'))};`,
  },

  // ===== 数据库 =====
  {
    id: 'db-create',
    category: 'database',
    title: '新建数据库',
    desc: '创建一个使用 utf8mb4 的数据库，可指定排序规则',
    icon: 'FolderAdd',
    requires: 'admin',
    keywords: 'create database schema 新建 数据库',
    fields: [
      {
        key: 'name',
        label: '数据库名',
        placeholder: '例如 shop',
        required: true,
        default: 'new_database',
        validate: identRule('数据库名'),
      },
      { key: 'charset', label: '字符集', type: 'select', options: CHARSET_OPTIONS, default: 'utf8mb4', required: true },
      { key: 'collation', label: '排序规则', type: 'select', options: COLLATION_OPTIONS, default: '' },
    ],
    build: (v) => {
      const charset = sv(v, 'charset')
      const collation = sv(v, 'collation')
      const parts = [`CREATE DATABASE IF NOT EXISTS ${quoteIdent(sv(v, 'name'))}`]
      if (charset) parts.push(`CHARACTER SET ${charset}`)
      if (collation) parts.push(`COLLATE ${collation}`)
      return parts.join(' ') + ';'
    },
  },
  {
    id: 'db-alter',
    category: 'database',
    title: '修改库字符集',
    desc: '调整已有数据库的默认字符集与排序规则',
    icon: 'Edit',
    requires: 'admin',
    keywords: 'alter database 字符集 排序规则',
    fields: [
      {
        key: 'database',
        label: '数据库',
        placeholder: '例如 shop',
        required: true,
        default: (ctx) => ctx.db || '',
        validate: identRule('数据库名'),
      },
      { key: 'charset', label: '新字符集', type: 'select', options: CHARSET_OPTIONS, default: 'utf8mb4', required: true },
      { key: 'collation', label: '新排序规则', type: 'select', options: COLLATION_OPTIONS, default: '' },
    ],
    build: (v) => {
      const parts = [`ALTER DATABASE ${quoteIdent(sv(v, 'database'))}`, `CHARACTER SET ${sv(v, 'charset')}`]
      if (sv(v, 'collation')) parts.push(`COLLATE ${sv(v, 'collation')}`)
      return parts.join(' ') + ';'
    },
  },
  {
    id: 'db-list',
    category: 'database',
    title: '查看数据库列表',
    desc: '列出当前实例上的全部数据库',
    icon: 'Coin',
    requires: 'read',
    readonly: true,
    keywords: 'show databases 查看 列表',
    fields: [],
    build: () => 'SHOW DATABASES;',
  },
  {
    id: 'db-drop',
    category: 'database',
    title: '删除数据库',
    desc: '永久删除数据库及其中的所有表，操作不可恢复',
    icon: 'Delete',
    requires: 'admin',
    danger: true,
    keywords: 'drop database 删除 数据库',
    fields: [
      {
        key: 'database',
        label: '数据库',
        placeholder: '请输入要删除的库名，例如 old_db',
        required: true,
        default: '',
        validate: identRule('数据库名'),
        hint: '为避免误删，不预填当前库；确认框会再次提示，删除后不可恢复',
      },
    ],
    build: (v) => `DROP DATABASE IF EXISTS ${quoteIdent(sv(v, 'database'))};`,
  },

  // ===== 表与结构 =====
  {
    id: 'table-create',
    category: 'table',
    title: '新建表',
    desc: '按业务预设快速建表：自动带主键、时间戳与 InnoDB + utf8mb4',
    icon: 'Grid',
    requires: 'admin',
    keywords: 'create table 新建 建表 表',
    fields: [
      { ...tableField(), default: 'new_table', key: 'table' },
      {
        key: 'preset',
        label: '字段预设',
        type: 'select',
        required: true,
        default: 'basic',
        options: Object.entries(TABLE_PRESETS).map(([value, p]) => ({ value, label: p.label })),
        hint: '需要自由定义字段时请选择「新建表（自定义字段）」',
      },
      { key: 'comment', label: '表注释', placeholder: '例如 订单表（可选）', wide: true, default: '' },
    ],
    build: (v) => {
      const preset = TABLE_PRESETS[sv(v, 'preset')] || TABLE_PRESETS.basic
      return buildCreateTable(sv(v, 'table'), sv(v, 'comment'), [...preset.columns, ...preset.keys])
    },
  },
  {
    id: 'table-create-custom',
    category: 'table',
    title: '新建表（自定义字段）',
    desc: '直接编辑字段定义，每一行一个字段或索引',
    icon: 'DocumentAdd',
    requires: 'admin',
    keywords: 'create table 自定义 字段 建表',
    fields: [
      { ...tableField(), default: 'new_table', key: 'table' },
      { key: 'comment', label: '表注释', placeholder: '可选', default: '' },
      {
        key: 'columns',
        label: '字段定义（每行一项，末尾不加逗号）',
        type: 'textarea',
        wide: true,
        required: true,
        default: DEFAULT_CUSTOM_COLUMNS,
        hint: '列定义与索引定义各占一行，例如 `id` BIGINT PRIMARY KEY、PRIMARY KEY (`id`)',
        validate: (v) => (v.trim() ? '' : '请输入至少一个字段定义'),
      },
    ],
    build: (v) => {
      const lines = sv(v, 'columns')
        .split('\n')
        .map((l) => l.trim().replace(/,$/, ''))
        .filter(Boolean)
      return buildCreateTable(sv(v, 'table'), sv(v, 'comment'), lines)
    },
  },
  {
    id: 'table-copy',
    category: 'table',
    title: '复制表结构',
    desc: '按已有表的结构创建一个空的新表（不复制数据）',
    icon: 'CopyDocument',
    requires: 'admin',
    keywords: 'create table like 复制 结构',
    fields: [
      { ...tableField('源表名', '例如 orders'), key: 'table' },
      {
        key: 'target',
        label: '新表名',
        placeholder: '例如 orders_copy',
        required: true,
        default: 'orders_copy',
        validate: identRule('新表名'),
      },
    ],
    build: (v) => `CREATE TABLE IF NOT EXISTS ${quoteIdent(sv(v, 'target'))} LIKE ${quoteIdent(sv(v, 'table'))};`,
  },
  {
    id: 'table-structure',
    category: 'table',
    title: '查看表结构',
    desc: '查看指定表的完整建表语句（SHOW CREATE TABLE）',
    icon: 'View',
    requires: 'read',
    readonly: true,
    keywords: 'show create table desc 查看 结构',
    fields: [{ ...tableField(), key: 'table' }],
    build: (v) => `SHOW CREATE TABLE ${quoteIdent(sv(v, 'table'))};`,
  },
  {
    id: 'table-truncate',
    category: 'table',
    title: '清空表数据',
    desc: '清空表中全部数据并重置自增主键，表结构保留',
    icon: 'Brush',
    requires: 'admin',
    danger: true,
    keywords: 'truncate 清空 数据',
    fields: [{ ...tableField(), key: 'table' }],
    build: (v) => `TRUNCATE TABLE ${quoteIdent(sv(v, 'table'))};`,
  },
  {
    id: 'table-drop',
    category: 'table',
    title: '删除表',
    desc: '永久删除表及其中的数据，操作不可恢复',
    icon: 'Delete',
    requires: 'admin',
    danger: true,
    keywords: 'drop table 删除 表',
    fields: [{ ...tableField(), key: 'table' }],
    build: (v) => `DROP TABLE IF EXISTS ${quoteIdent(sv(v, 'table'))};`,
  },

  // ===== DML 数据操作 =====
  {
    id: 'dml-select',
    category: 'dml',
    title: '查询表数据',
    desc: '按条件查询指定表的数据，可控制返回字段、排序与条数',
    icon: 'Search',
    requires: 'read',
    readonly: true,
    keywords: 'select 查询 数据 where order limit',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'columns',
        label: '查询字段（逗号分隔，* 表示全部）',
        wide: true,
        required: true,
        default: '*',
        validate: (v) => {
          const t = v.trim()
          if (!t) return '请输入查询字段'
          if (t === '*') return ''
          for (const c of splitColumns(t)) {
            if (c === '*') continue
            const msg = identRule('字段名')(c)
            if (msg) return msg
          }
          return ''
        },
      },
      {
        key: 'where',
        label: '筛选条件（WHERE 之后的部分）',
        wide: true,
        placeholder: '例如 status = 1 AND amount > 100，留空查全部',
        default: '',
      },
      {
        key: 'order',
        label: '排序（ORDER BY 之后的部分）',
        placeholder: '例如 id DESC，留空不排序',
        default: '',
      },
      {
        key: 'limit',
        label: '返回条数',
        type: 'select',
        default: '20',
        options: [20, 50, 100, 500].map((n) => ({ label: `${n} 行`, value: String(n) })),
      },
    ],
    build: (v) => {
      const rawCols = sv(v, 'columns')
      const cols = rawCols === '*' ? '*' : splitColumns(rawCols).map(quoteIdent).join(', ')
      const where = sv(v, 'where')
      const order = sv(v, 'order')
      return [
        `SELECT ${cols}`,
        `FROM ${quoteIdent(sv(v, 'table'))}`,
        where ? `WHERE ${where}` : '',
        order ? `ORDER BY ${order}` : '',
        `LIMIT ${parseInt(sv(v, 'limit'), 10) || 20};`,
      ].filter(Boolean).join('\n')
    },
  },
  {
    id: 'dml-insert',
    category: 'dml',
    title: '插入一行数据',
    desc: '向指定表插入一行，列名与值按顺序一一对应',
    icon: 'DocumentAdd',
    requires: 'normal',
    keywords: 'insert into values 插入 新增 一条',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'columns',
        label: '列名（逗号分隔）',
        wide: true,
        required: true,
        default: 'name, status',
        validate: columnListRule('列名'),
      },
      {
        key: 'values',
        label: '值（逗号分隔，与列名一一对应）',
        wide: true,
        required: true,
        default: "'新记录', 1",
        hint: '字符串用单引号包裹，数字不加引号，NULL 直接写 NULL；值里含逗号时放在引号内即可',
        validate: (v, vals) => {
          const cols = splitColumns(typeof vals.columns === 'string' ? vals.columns : '')
          if (!cols.length) return ''
          const items = splitSqlList(v)
          if (items.length !== cols.length) return `值的数量（${items.length}）需与列名数量（${cols.length}）一致`
          return ''
        },
      },
    ],
    build: (v) => {
      const cols = splitColumns(sv(v, 'columns')).map(quoteIdent).join(', ')
      const vals = splitSqlList(sv(v, 'values')).join(', ')
      return `INSERT INTO ${quoteIdent(sv(v, 'table'))} (${cols}) VALUES (${vals});`
    },
  },
  {
    id: 'dml-insert-batch',
    category: 'dml',
    title: '批量插入多行',
    desc: '一次插入多行数据，每行填写一组括号包裹的值',
    icon: 'Files',
    requires: 'normal',
    keywords: 'insert batch values 批量 插入 多行',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'columns',
        label: '列名（逗号分隔）',
        wide: true,
        required: true,
        default: 'name, status',
        validate: columnListRule('列名'),
      },
      {
        key: 'rows',
        label: '值列表（每行一组，格式 (值1, 值2)）',
        type: 'textarea',
        wide: true,
        required: true,
        default: "('示例一', 1),\n('示例二', 0)",
        hint: '每行一组括号值，行尾逗号可省略；字符串用单引号包裹，NULL 直接写 NULL',
        validate: (v) => {
          const lines = v.split('\n').map((l) => l.trim().replace(/,$/, '')).filter(Boolean)
          if (!lines.length) return '请至少填写一行值'
          const bad = lines.findIndex((l) => !(l.startsWith('(') && l.endsWith(')')))
          if (bad >= 0) return `第 ${bad + 1} 行需为 (值1, 值2) 的元组形式`
          return ''
        },
      },
    ],
    build: (v) => {
      const cols = splitColumns(sv(v, 'columns')).map(quoteIdent).join(', ')
      const rows = sv(v, 'rows')
        .split('\n')
        .map((l) => l.trim().replace(/,$/, ''))
        .filter(Boolean)
      return `INSERT INTO ${quoteIdent(sv(v, 'table'))} (${cols}) VALUES\n  ${rows.join(',\n  ')};`
    },
  },
  {
    id: 'dml-update',
    category: 'dml',
    title: '更新表数据',
    desc: '按条件修改若干字段的值，必须填写 WHERE 条件',
    icon: 'Edit',
    requires: 'normal',
    keywords: 'update set where 更新 修改 数据',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'set',
        label: '更新内容（SET 之后的部分）',
        wide: true,
        required: true,
        default: "`name` = '新值'",
        hint: '多个字段用逗号分隔，例如 `status` = 0, `updated_at` = NOW()',
      },
      {
        key: 'where',
        label: '更新条件（WHERE 之后的部分）',
        wide: true,
        required: true,
        default: 'id = 1',
        placeholder: '例如 id = 1 或 status = 0 AND created_at < ...',
        hint: '条件必填，避免误更新整张表；建议先用「查询表数据」确认范围',
      },
    ],
    build: (v) => `UPDATE ${quoteIdent(sv(v, 'table'))}\nSET ${sv(v, 'set')}\nWHERE ${sv(v, 'where')};`,
  },
  {
    id: 'dml-delete',
    category: 'dml',
    title: '删除表数据',
    desc: '按条件删除表中的行，必须填写 WHERE 条件',
    icon: 'Delete',
    requires: 'normal',
    danger: true,
    keywords: 'delete from where 删除 数据 行',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'where',
        label: '删除条件（WHERE 之后的部分）',
        wide: true,
        required: true,
        default: 'id = 1',
        placeholder: '例如 id = 1',
        hint: '条件必填，删除后不可恢复；建议先用「查询表数据」确认范围',
      },
    ],
    build: (v) => `DELETE FROM ${quoteIdent(sv(v, 'table'))}\nWHERE ${sv(v, 'where')};`,
  },

  // ===== DDL 结构变更 =====
  {
    id: 'ddl-add-column',
    category: 'ddl',
    title: '新增字段',
    desc: '给已有表增加一个字段，可指定插入位置',
    icon: 'Plus',
    requires: 'admin',
    keywords: 'alter table add column 新增 添加 字段 列',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'column',
        label: '字段名',
        placeholder: '例如 phone',
        required: true,
        default: 'new_column',
        validate: identRule('字段名'),
      },
      {
        key: 'definition',
        label: '字段定义',
        wide: true,
        placeholder: "VARCHAR(255) NOT NULL DEFAULT ''",
        required: true,
        default: "VARCHAR(255) NOT NULL DEFAULT ''",
      },
      {
        key: 'after',
        label: '插入到字段之后',
        placeholder: '留空则追加到末尾',
        default: '',
        validate: (v) => (v.trim() ? identRule('字段名')(v) : ''),
      },
    ],
    build: (v) => {
      const after = sv(v, 'after')
      return `ALTER TABLE ${quoteIdent(sv(v, 'table'))} ADD COLUMN ${quoteIdent(sv(v, 'column'))} ${sv(v, 'definition')}${after ? ` AFTER ${quoteIdent(after)}` : ''};`
    },
  },
  {
    id: 'ddl-modify-column',
    category: 'ddl',
    title: '调整字段属性',
    desc: '修改字段的数据类型、是否可空、默认值或注释',
    icon: 'Edit',
    requires: 'admin',
    keywords: 'alter table modify column 修改 调整 字段 属性 类型 默认值 注释',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'column',
        label: '字段名',
        placeholder: '例如 name',
        required: true,
        default: 'name',
        validate: identRule('字段名'),
      },
      {
        key: 'definition',
        label: '新的字段定义（需写完整）',
        wide: true,
        required: true,
        default: "VARCHAR(255) NOT NULL DEFAULT '' COMMENT '名称'",
        hint: 'MODIFY 会用新定义整体替换原定义，请写全类型、是否可空、默认值与注释',
      },
      {
        key: 'after',
        label: '移动到字段之后',
        placeholder: '留空保持原位置',
        default: '',
        validate: (v) => (v.trim() ? identRule('字段名')(v) : ''),
      },
    ],
    build: (v) => {
      const after = sv(v, 'after')
      return `ALTER TABLE ${quoteIdent(sv(v, 'table'))} MODIFY COLUMN ${quoteIdent(sv(v, 'column'))} ${sv(v, 'definition')}${after ? ` AFTER ${quoteIdent(after)}` : ''};`
    },
  },
  {
    id: 'ddl-change-column',
    category: 'ddl',
    title: '重命名字段',
    desc: '修改字段名，并可同时调整字段定义',
    icon: 'EditPen',
    requires: 'admin',
    keywords: 'alter table change column rename 重命名 字段 列',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'old',
        label: '原字段名',
        placeholder: '例如 old_column',
        required: true,
        default: 'old_column',
        validate: identRule('原字段名'),
      },
      {
        key: 'name',
        label: '新字段名',
        placeholder: '例如 new_column',
        required: true,
        default: 'new_column',
        validate: (v, vals) => {
          const msg = identRule('新字段名')(v)
          if (msg) return msg
          const old = typeof vals.old === 'string' ? vals.old.trim() : ''
          return v.trim() === old ? '新字段名不能与原字段名相同' : ''
        },
      },
      {
        key: 'definition',
        label: '字段定义（需写完整）',
        wide: true,
        required: true,
        default: "VARCHAR(255) NOT NULL DEFAULT ''",
        hint: 'CHANGE 需要完整定义，即使只改字段名也要写全类型与约束',
      },
    ],
    build: (v) =>
      `ALTER TABLE ${quoteIdent(sv(v, 'table'))} CHANGE COLUMN ${quoteIdent(sv(v, 'old'))} ${quoteIdent(sv(v, 'name'))} ${sv(v, 'definition')};`,
  },
  {
    id: 'ddl-drop-column',
    category: 'ddl',
    title: '删除字段',
    desc: '从表中删除一个字段及其数据，操作不可恢复',
    icon: 'Delete',
    requires: 'admin',
    danger: true,
    keywords: 'alter table drop column 删除 字段 列',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'column',
        label: '字段名',
        placeholder: '例如 old_column',
        required: true,
        default: 'old_column',
        validate: identRule('字段名'),
      },
    ],
    build: (v) => `ALTER TABLE ${quoteIdent(sv(v, 'table'))} DROP COLUMN ${quoteIdent(sv(v, 'column'))};`,
  },
  {
    id: 'ddl-add-index',
    category: 'ddl',
    title: '添加索引',
    desc: '在表的若干字段上创建普通索引或唯一索引',
    icon: 'Connection',
    requires: 'admin',
    keywords: 'create index unique 索引',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'index',
        label: '索引名',
        placeholder: '例如 idx_user_id',
        required: true,
        default: 'idx_new_column',
        validate: identRule('索引名'),
      },
      {
        key: 'columns',
        label: '字段列表（逗号分隔）',
        wide: true,
        placeholder: '例如 user_id, created_at',
        required: true,
        default: 'name',
        validate: columnListRule('字段名'),
      },
      { key: 'unique', label: '唯一索引（UNIQUE）', type: 'switch', default: false },
    ],
    build: (v) => {
      const cols = splitColumns(sv(v, 'columns')).map(quoteIdent).join(', ')
      const unique = v.unique === true ? 'UNIQUE ' : ''
      return `CREATE ${unique}INDEX ${quoteIdent(sv(v, 'index'))} ON ${quoteIdent(sv(v, 'table'))} (${cols});`
    },
  },
  {
    id: 'ddl-drop-index',
    category: 'ddl',
    title: '删除索引',
    desc: '删除表上的一个普通索引或唯一索引',
    icon: 'Delete',
    requires: 'admin',
    keywords: 'alter table drop index 删除 索引',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'index',
        label: '索引名',
        placeholder: '例如 idx_user_id',
        required: true,
        default: 'idx_new_column',
        validate: identRule('索引名'),
      },
    ],
    build: (v) => `ALTER TABLE ${quoteIdent(sv(v, 'table'))} DROP INDEX ${quoteIdent(sv(v, 'index'))};`,
  },
  {
    id: 'ddl-rename-table',
    category: 'ddl',
    title: '重命名表',
    desc: '修改表的名称，表数据与结构保持不变',
    icon: 'EditPen',
    requires: 'admin',
    keywords: 'rename table 重命名 表',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'target',
        label: '新表名',
        placeholder: '例如 orders_new',
        required: true,
        default: 'orders_new',
        validate: (v, vals) => {
          const msg = identRule('新表名')(v)
          if (msg) return msg
          const src = typeof vals.table === 'string' ? vals.table.trim() : ''
          return v.trim() === src ? '新表名不能与原表名相同' : ''
        },
      },
    ],
    build: (v) => `RENAME TABLE ${quoteIdent(sv(v, 'table'))} TO ${quoteIdent(sv(v, 'target'))};`,
  },
  {
    id: 'ddl-table-comment',
    category: 'ddl',
    title: '修改表注释',
    desc: '更新表的注释说明，留空可清空注释',
    icon: 'Document',
    requires: 'admin',
    keywords: 'alter table comment 表注释 说明',
    fields: [
      { ...tableField(), key: 'table' },
      {
        key: 'comment',
        label: '表注释',
        wide: true,
        default: '业务数据表',
        placeholder: '留空则清空注释',
        validate: (v) => (v.length > 2048 ? '注释不能超过 2048 个字符' : ''),
      },
    ],
    build: (v) => `ALTER TABLE ${quoteIdent(sv(v, 'table'))} COMMENT=${quoteStr(sv(v, 'comment'))};`,
  },

  // ===== 诊断与查询 =====
  {
    id: 'diag-tables',
    category: 'diagnose',
    title: '查看库中表',
    desc: '列出指定库中的全部表与视图',
    icon: 'Files',
    requires: 'read',
    readonly: true,
    keywords: 'show tables 查看 表列表',
    fields: [
      {
        key: 'database',
        label: '数据库',
        placeholder: '留空则使用当前库',
        default: (ctx) => ctx.db || '',
        validate: (v) => (v.trim() ? identRule('数据库名')(v) : ''),
      },
    ],
    build: (v) => {
      const db = sv(v, 'database')
      return db ? `SHOW FULL TABLES FROM ${quoteIdent(db)};` : 'SHOW FULL TABLES;'
    },
  },
  {
    id: 'diag-size',
    category: 'diagnose',
    title: '表体积排行',
    desc: '按数据与索引占用空间排序，快速定位大表',
    icon: 'Histogram',
    requires: 'read',
    readonly: true,
    keywords: 'information_schema 大小 体积 排行 大表',
    fields: [
      {
        key: 'database',
        label: '数据库',
        required: true,
        default: (ctx) => ctx.db || '',
        validate: identRule('数据库名'),
      },
      {
        key: 'limit',
        label: '显示行数',
        type: 'select',
        default: '20',
        options: [10, 20, 50, 100].map((n) => ({ label: `${n} 行`, value: String(n) })),
      },
    ],
    build: (v) =>
      [
        'SELECT table_name AS `表名`,',
        '       table_rows AS `估算行数`,',
        '       ROUND((data_length + index_length) / 1024 / 1024, 2) AS `占用(MB)`',
        'FROM information_schema.TABLES',
        `WHERE table_schema = ${quoteStr(sv(v, 'database'))}`,
        'ORDER BY (data_length + index_length) DESC',
        `LIMIT ${parseInt(sv(v, 'limit'), 10) || 20};`,
      ].join('\n'),
  },
  {
    id: 'diag-processlist',
    category: 'diagnose',
    title: '查看连接进程',
    desc: '查看当前所有连接及正在执行的语句',
    icon: 'Monitor',
    requires: 'read',
    readonly: true,
    keywords: 'show processlist 进程 连接 会话',
    fields: [],
    build: () => 'SHOW FULL PROCESSLIST;',
  },
  {
    id: 'diag-status',
    category: 'diagnose',
    title: '查看服务器状态',
    desc: '查看运行时长、连接数、慢查询等关键指标',
    icon: 'Odometer',
    requires: 'read',
    readonly: true,
    keywords: 'show status 状态 指标 监控 慢查询',
    fields: [],
    build: () =>
      [
        'SHOW GLOBAL STATUS WHERE Variable_name IN (',
        "  'Uptime', 'Threads_connected', 'Max_used_connections',",
        "  'Questions', 'Slow_queries', 'Innodb_row_lock_waits'",
        ');',
      ].join('\n'),
  },
  {
    id: 'diag-variables',
    category: 'diagnose',
    title: '查看关键变量',
    desc: '查看版本、字符集、最大连接数、慢查询阈值等配置',
    icon: 'Setting',
    requires: 'read',
    readonly: true,
    keywords: 'show variables 变量 配置 参数',
    fields: [],
    build: () =>
      [
        'SHOW VARIABLES WHERE Variable_name IN (',
        "  'version', 'character_set_server', 'collation_server',",
        "  'max_connections', 'slow_query_log', 'long_query_time', 'datadir'",
        ');',
      ].join('\n'),
  },

  // ---------- Redis：键与浏览 ----------
  {
    id: 'redis-scan',
    engine: 'redis',
    category: 'redis-browse',
    title: '按键模式扫描键',
    desc: '用 SCAN 渐进式遍历匹配模式的键，避免 KEYS 阻塞',
    icon: 'Search',
    requires: 'read',
    readonly: true,
    keywords: 'scan keys 键 扫描 遍历 匹配 pattern',
    fields: [
      {
        key: 'pattern',
        label: '匹配模式',
        placeholder: '例如 user:* 或 *',
        required: true,
        default: '*',
        hint: '支持 glob 通配：* 任意字符、? 单字符、[abc] 字符集',
        validate: (value) => (/[\u0000-\u001f]/.test(value) ? '匹配模式不能包含控制字符' : ''),
      },
      {
        key: 'count',
        label: '每次扫描数量',
        type: 'select',
        default: '100',
        options: ['100', '500', '1000'].map((n) => ({ label: `${n} 个`, value: n })),
      },
    ],
    build: (v) => `SCAN 0 MATCH ${redisArg(sv(v, 'pattern') || '*')} COUNT ${parseInt(sv(v, 'count'), 10) || 100}`,
  },
  {
    id: 'redis-type',
    engine: 'redis',
    category: 'redis-browse',
    title: '查看键类型',
    desc: '查看指定键的数据类型（string / hash / list / set / zset 等）',
    icon: 'Files',
    requires: 'read',
    readonly: true,
    keywords: 'type 类型 键 key',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() }],
    build: (v) => `TYPE ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-ttl',
    engine: 'redis',
    category: 'redis-browse',
    title: '查看键过期时间',
    desc: '查看键剩余生存时间（秒）；永不过期为 -1，不存在为 -2',
    icon: 'Odometer',
    requires: 'read',
    readonly: true,
    keywords: 'ttl 过期 时间 expire 键 key',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() }],
    build: (v) => `TTL ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-dbsize',
    engine: 'redis',
    category: 'redis-browse',
    title: '统计当前库键数量',
    desc: '返回当前逻辑库中的键总数',
    icon: 'Histogram',
    requires: 'read',
    readonly: true,
    keywords: 'dbsize 数量 统计 键 count',
    fields: [],
    build: () => 'DBSIZE',
  },

  // ---------- Redis：数据读写 ----------
  {
    id: 'redis-get',
    engine: 'redis',
    category: 'redis-data',
    title: '读取字符串值',
    desc: 'GET 读取指定键的字符串内容',
    icon: 'Document',
    requires: 'read',
    readonly: true,
    keywords: 'get 读取 字符串 string 键 key',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1:name', required: true, default: 'user:1:name', validate: redisKeyRule() }],
    build: (v) => `GET ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-hgetall',
    engine: 'redis',
    category: 'redis-data',
    title: '查看哈希全部字段',
    desc: 'HGETALL 读取哈希键的所有字段与值',
    icon: 'List',
    requires: 'read',
    readonly: true,
    keywords: 'hgetall 哈希 hash 字段 field 读取',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() }],
    build: (v) => `HGETALL ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-lrange',
    engine: 'redis',
    category: 'redis-data',
    title: '查看列表区间',
    desc: 'LRANGE 按下标范围读取列表元素',
    icon: 'List',
    requires: 'read',
    readonly: true,
    keywords: 'lrange 列表 list 区间 range',
    fields: [
      { key: 'key', label: '键名', placeholder: '例如 queue:jobs', required: true, default: 'queue:jobs', validate: redisKeyRule() },
      { key: 'start', label: '起始下标', required: true, default: '0', validate: redisIntRule('起始下标') },
      { key: 'stop', label: '结束下标', required: true, default: '-1', hint: '-1 表示最后一个元素', validate: redisIntRule('结束下标') },
    ],
    build: (v) => `LRANGE ${redisArg(sv(v, 'key'))} ${parseInt(sv(v, 'start'), 10) || 0} ${parseInt(sv(v, 'stop'), 10) || 0}`,
  },
  {
    id: 'redis-smembers',
    engine: 'redis',
    category: 'redis-data',
    title: '查看集合成员',
    desc: 'SMEMBERS 读取集合中的全部成员',
    icon: 'Grid',
    requires: 'read',
    readonly: true,
    keywords: 'smembers 集合 set 成员',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 tags:article:1', required: true, default: 'tags:article:1', validate: redisKeyRule() }],
    build: (v) => `SMEMBERS ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-set',
    engine: 'redis',
    category: 'redis-data',
    title: '写入字符串值',
    desc: 'SET 写入字符串，可选设置过期秒数',
    icon: 'EditPen',
    requires: 'normal',
    keywords: 'set 写入 字符串 string 过期 ex',
    fields: [
      { key: 'key', label: '键名', placeholder: '例如 user:1:name', required: true, default: 'user:1:name', validate: redisKeyRule() },
      { key: 'value', label: '值', placeholder: '例如 张三', wide: true, default: '' },
      {
        key: 'ttl',
        label: '过期秒数（可选）',
        placeholder: '留空表示不过期',
        default: '',
        validate: redisIntRule('过期秒数', false, true),
      },
    ],
    build: (v) => {
      const ttl = sv(v, 'ttl')
      return `SET ${redisArg(sv(v, 'key'))} ${redisArg(sv(v, 'value'))}${ttl ? ` EX ${parseInt(ttl, 10)}` : ''}`
    },
  },
  {
    id: 'redis-hset',
    engine: 'redis',
    category: 'redis-data',
    title: '写入哈希字段',
    desc: 'HSET 为哈希键写入单个字段',
    icon: 'EditPen',
    requires: 'normal',
    keywords: 'hset 哈希 hash 字段 field 写入',
    fields: [
      { key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() },
      { key: 'field', label: '字段名', placeholder: '例如 name', required: true, default: 'name' },
      { key: 'value', label: '字段值', placeholder: '例如 张三', wide: true, default: '' },
    ],
    build: (v) => `HSET ${redisArg(sv(v, 'key'))} ${redisArg(sv(v, 'field'))} ${redisArg(sv(v, 'value'))}`,
  },
  {
    id: 'redis-expire',
    engine: 'redis',
    category: 'redis-data',
    title: '设置键过期时间',
    desc: 'EXPIRE 为已存在的键设置过期秒数',
    icon: 'Odometer',
    requires: 'normal',
    keywords: 'expire 过期 ttl 时间',
    fields: [
      { key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() },
      { key: 'seconds', label: '过期秒数', required: true, default: '3600', validate: redisIntRule('过期秒数', false) },
    ],
    build: (v) => `EXPIRE ${redisArg(sv(v, 'key'))} ${parseInt(sv(v, 'seconds'), 10) || 3600}`,
  },
  {
    id: 'redis-del',
    engine: 'redis',
    category: 'redis-data',
    title: '删除键',
    desc: 'DEL 删除指定键，执行前会再次确认',
    icon: 'Delete',
    requires: 'normal',
    danger: true,
    keywords: 'del 删除 delete 键 key',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() }],
    build: (v) => `DEL ${redisArg(sv(v, 'key'))}`,
  },

  // ---------- Redis：运维与诊断 ----------
  {
    id: 'redis-info',
    engine: 'redis',
    category: 'redis-admin',
    title: '查看服务器信息',
    desc: 'INFO 按分区查看版本、内存、连接、复制等运行信息',
    icon: 'Monitor',
    requires: 'read',
    readonly: true,
    keywords: 'info 服务器 信息 状态 版本 memory clients stats replication keyspace',
    fields: [
      {
        key: 'section',
        label: '信息分区',
        type: 'select',
        default: 'server',
        options: [
          { label: 'server · 服务器与版本', value: 'server' },
          { label: 'clients · 连接客户端', value: 'clients' },
          { label: 'memory · 内存使用', value: 'memory' },
          { label: 'stats · 运行统计', value: 'stats' },
          { label: 'replication · 主从复制', value: 'replication' },
          { label: 'persistence · 持久化', value: 'persistence' },
          { label: 'keyspace · 各逻辑库键统计', value: 'keyspace' },
        ],
      },
    ],
    build: (v) => `INFO ${sv(v, 'section') || 'server'}`,
  },
  {
    id: 'redis-config-get',
    engine: 'redis',
    category: 'redis-admin',
    title: '查看配置项',
    desc: 'CONFIG GET 查看指定配置参数的当前值',
    icon: 'Setting',
    requires: 'read',
    readonly: true,
    keywords: 'config get 配置 参数 maxmemory',
    fields: [
      {
        key: 'param',
        label: '配置参数',
        placeholder: '例如 maxmemory',
        required: true,
        default: 'maxmemory',
        hint: '支持通配符，如 maxmemory-*',
        validate: (value) => (value.trim() && !/^[A-Za-z0-9_*-]+$/.test(value.trim()) ? '配置参数格式不正确' : ''),
      },
    ],
    build: (v) => `CONFIG GET ${redisArg(sv(v, 'param'))}`,
  },
  {
    id: 'redis-client-list',
    engine: 'redis',
    category: 'redis-admin',
    title: '查看客户端连接',
    desc: 'CLIENT LIST 列出当前连接到 Redis 的客户端',
    icon: 'Connection',
    requires: 'read',
    readonly: true,
    keywords: 'client list 客户端 连接 会话',
    fields: [],
    build: () => 'CLIENT LIST',
  },
  {
    id: 'redis-slowlog',
    engine: 'redis',
    category: 'redis-admin',
    title: '查看慢查询日志',
    desc: 'SLOWLOG GET 查看最近的慢命令记录',
    icon: 'Odometer',
    requires: 'read',
    readonly: true,
    keywords: 'slowlog 慢查询 慢日志 性能',
    fields: [
      {
        key: 'count',
        label: '条数',
        type: 'select',
        default: '10',
        options: ['10', '20', '50'].map((n) => ({ label: `${n} 条`, value: n })),
      },
    ],
    build: (v) => `SLOWLOG GET ${parseInt(sv(v, 'count'), 10) || 10}`,
  },
  {
    id: 'redis-memory-usage',
    engine: 'redis',
    category: 'redis-admin',
    title: '查看键内存占用',
    desc: 'MEMORY USAGE 估算指定键及其值占用的内存字节数',
    icon: 'Coin',
    requires: 'read',
    readonly: true,
    keywords: 'memory usage 内存 占用 键 key',
    fields: [{ key: 'key', label: '键名', placeholder: '例如 user:1', required: true, default: 'user:1', validate: redisKeyRule() }],
    build: (v) => `MEMORY USAGE ${redisArg(sv(v, 'key'))}`,
  },
  {
    id: 'redis-config-set',
    engine: 'redis',
    category: 'redis-admin',
    title: '修改配置项',
    desc: 'CONFIG SET 在运行时修改 Redis 配置，仅管理模式可用',
    icon: 'Tools',
    requires: 'admin',
    keywords: 'config set 修改 配置 参数',
    fields: [
      {
        key: 'param',
        label: '配置参数',
        placeholder: '例如 maxmemory-policy',
        required: true,
        default: 'maxmemory-policy',
        validate: (value) => (value.trim() && !REDIS_CONFIG_PARAM.test(value.trim()) ? '配置参数只能包含字母、数字、下划线与连字符' : ''),
      },
      { key: 'value', label: '配置值', placeholder: '例如 allkeys-lru', required: true, default: 'allkeys-lru', wide: true },
    ],
    build: (v) => `CONFIG SET ${redisArg(sv(v, 'param'))} ${redisArg(sv(v, 'value'))}`,
  },
  {
    id: 'redis-bgsave',
    engine: 'redis',
    category: 'redis-admin',
    title: '触发后台持久化',
    desc: 'BGSAVE 在后台生成 RDB 快照，仅管理模式可用',
    icon: 'Refresh',
    requires: 'admin',
    keywords: 'bgsave 持久化 快照 rdb 备份',
    fields: [],
    build: () => 'BGSAVE',
  },
  {
    id: 'redis-flushdb',
    engine: 'redis',
    category: 'redis-admin',
    title: '清空当前逻辑库',
    desc: 'FLUSHDB 删除当前逻辑库的全部键，不可恢复；仅管理模式可用',
    icon: 'Delete',
    requires: 'admin',
    danger: true,
    keywords: 'flushdb 清空 删除 全部 键',
    fields: [],
    build: () => 'FLUSHDB',
  },
]

export function findTemplate(id: string): QuickSqlTemplate | undefined {
  return QUICK_SQL_TEMPLATES.find((t) => t.id === id)
}


/** 判断当前连接权限模式是否满足模板所需权限 */
export function modeAllows(mode: string, requires: QuickSqlRequire): boolean {
  if (requires === 'read') return true
  if (requires === 'normal') return mode === 'normal' || mode === 'admin'
  return mode === 'admin'
}

const SQL_KEYWORDS = new Set(
  (
    'CREATE USER IF NOT EXISTS IDENTIFIED BY GRANT REVOKE ON TO FROM ALL PRIVILEGES FLUSH OPTION ALTER DROP ' +
    'DATABASE TABLE LIKE ADD COLUMN AFTER INDEX UNIQUE TRUNCATE SHOW FULL TABLES GRANTS FOR GLOBAL STATUS ' +
    'VARIABLES WHERE IN SELECT AS ORDER ROUND LIMIT CHARACTER SET COLLATE ENGINE DEFAULT CHARSET ' +
    'AUTO_INCREMENT PRIMARY KEY NULL COMMENT ' +
    // 建表 DDL 常见词：数据类型、列约束与表选项
    'UNSIGNED SIGNED ZEROFILL NOT DEFAULT CURRENT_TIMESTAMP CURRENT_DATE CURRENT_TIME LOCALTIME LOCALTIMESTAMP NOW ' +
    'ON UPDATE DELETE CASCADE RESTRICT SET ENUM BINARY VARBINARY TINYINT SMALLINT MEDIUMINT INT BIGINT FLOAT DOUBLE ' +
    'DECIMAL NUMERIC CHAR VARCHAR TEXT MEDIUMTEXT LONGTEXT TINYBLOB BLOB MEDIUMBLOB LONGBLOB JSON DATE DATETIME ' +
    'TIMESTAMP TIME YEAR BIT BOOLEAN BOOL GENERATED ALWAYS STORED VIRTUAL EXPRESSION USING BTREE HASH FOREIGN KEY ' +
    'REFERENCES CHECK CONSTRAINT WITH ROW_FORMAT DYNAMIC COMPACT REDUNDANT COMPRESSED STATS_PERSISTENT PARTITION ' +
    'VALUES INTO INSERT REPLACE VIEW TRIGGER PROCEDURE FUNCTION AND OR ASC DESC MODIFY CHANGE RENAME TO'
  ).split(' '),
)

const SQL_TOKEN =
  /(--[^\n]*|\/\*[\s\S]*?\*\/)|(`(?:[^`]|``)*`)|('(?:[^'\\]|\\.|'')*')|(\b\d+(?:\.\d+)?\b)|([A-Za-z_][A-Za-z0-9_]*)|(\s+)|([^\s])/g

export interface SqlToken {
  text: string
  cls: string
}

/** 把 SQL 切分为带样式类名的词法片段，供预览使用文本插值渲染（不使用 v-html）。 */
export function tokenizeSql(sql: string): SqlToken[] {
  const tokens: SqlToken[] = []
  let m: RegExpExecArray | null
  SQL_TOKEN.lastIndex = 0
  while ((m = SQL_TOKEN.exec(sql))) {
    const [text, comment, ident, str, num, word] = m
    let cls = ''
    if (comment) cls = 'sq-c'
    else if (ident) cls = 'sq-i'
    else if (str) cls = 'sq-s'
    else if (num) cls = 'sq-n'
    else if (word && SQL_KEYWORDS.has(word.toUpperCase())) cls = 'sq-k'
    tokens.push({ text, cls })
  }
  return tokens
}
