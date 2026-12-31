<template>
  <el-dialog
    v-model="visible"
    :title="editing ? '编辑数据源' : '新建数据源'"
    width="560px"
    append-to-body
    :close-on-click-modal="false"
    @closed="onClosed"
  >
    <el-form label-width="88px" class="conn-form" @submit.prevent>
      <el-form-item label="数据源类型">
        <div class="engine-grid">
          <label v-for="e in engines" :key="e.value" class="engine-card" :class="[e.value, { active: form.type === e.value }]">
            <input v-model="form.type" type="radio" :value="e.value" />
            <el-icon class="engine-ic"><component :is="e.icon" /></el-icon>
            <div class="engine-main">
              <div class="engine-name">{{ e.label }}</div>
              <div class="engine-desc">{{ e.desc }}</div>
            </div>
          </label>
        </div>
      </el-form-item>
      <el-form-item label="连接名称">
        <el-input v-model="form.name" :placeholder="isRedis ? '例如：本地 Redis' : '例如：本地开发库'" maxlength="60" />
      </el-form-item>
      <div class="row">
        <el-form-item label="主机" class="grow">
          <el-input v-model="form.host" placeholder="127.0.0.1" spellcheck="false" />
        </el-form-item>
        <el-form-item label="端口" class="port">
          <el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" />
        </el-form-item>
      </div>
      <el-form-item label="用户名" :required="!isRedis">
        <el-input
          v-model="form.user"
          :placeholder="isRedis ? '留空使用默认用户 default（Redis 6 ACL 用户可填写）' : 'root'"
          spellcheck="false"
          autocomplete="off"
        />
      </el-form-item>
      <el-form-item label="密码">
        <el-input
          v-model="form.password"
          type="password"
          show-password
          autocomplete="new-password"
          :disabled="form.clearPassword"
          :placeholder="editing?.hasPassword ? '已保存密码（留空表示不修改）' : isRedis ? 'Redis 密码（未启用认证可留空）' : '数据库密码'"
        />
        <div class="hint">
          <template v-if="editing?.hasPassword && !form.clearPassword">已安全保存密码，留空保持不变。</template>
          <template v-else>密码仅保存在本机（{{ keyring ? '系统凭据库' : 'AES-256 加密文件' }}），不会返回前端，也不会写入日志。</template>
        </div>
        <el-checkbox v-if="editing?.hasPassword" v-model="form.clearPassword" size="small" class="clear-check">
          清除已保存的密码
        </el-checkbox>
      </el-form-item>
      <el-form-item v-if="isRedis" label="默认 DB">
        <div class="db-row">
          <el-input-number v-model="dbIndex" :min="0" :max="63" controls-position="right" />
          <span class="hint inline">连接后默认选中的逻辑库序号（通常为 0-15，可在顶部切换）</span>
        </div>
      </el-form-item>
      <el-form-item v-else label="默认数据库">
        <el-input v-model="form.database" placeholder="可选：连接后自动选中该数据库" spellcheck="false" />
      </el-form-item>
      <el-form-item label="数据源分组">
        <el-select
          v-model="groupChoice"
          filterable
          allow-create
          default-first-option
          clearable
          placeholder="不分组（可直接输入新分组名）"
          style="width: 100%"
        >
          <el-option v-for="g in connGroups" :key="g.id" :label="g.name" :value="g.id" />
        </el-select>
      </el-form-item>
      <div class="row">
        <template v-if="!isRedis">
          <el-form-item label="连接字符集" class="grow">
            <el-select v-model="form.charset" filterable allow-create default-first-option style="width: 100%">
              <el-option v-for="cs in charsets" :key="cs" :label="cs" :value="cs" />
            </el-select>
          </el-form-item>
        </template>
        <span v-else class="grow"></span>
        <el-form-item label="连接超时" class="timeout">
          <el-input-number v-model="form.connectTimeout" :min="1" :max="60" controls-position="right" />
          <span class="unit">秒</span>
        </el-form-item>
      </div>
      <el-form-item label="操作权限">
        <div class="mode-grid">
          <label
            v-for="m in modes"
            :key="m.value"
            class="mode-card"
            :class="{ active: form.accessMode === m.value, danger: m.value === 'admin' }"
          >
            <input v-model="form.accessMode" type="radio" :value="m.value" />
            <div class="mode-main">
              <div class="mode-name">
                {{ m.label }}
                <span class="tag" :class="store.modeClass(m.value)">{{ m.tag }}</span>
              </div>
              <div class="mode-desc">{{ m.desc }}</div>
            </div>
          </label>
        </div>
        <div class="hint">
          权限由本地服务强制执行，且不能绕过数据库账号自身的权限；未明确授权时默认只读。
        </div>
      </el-form-item>
    </el-form>

    <div v-if="testResult" class="banner result" :class="testResult.ok ? 'success' : 'danger'">
      <el-icon><CircleCheck v-if="testResult.ok" /><CircleClose v-else /></el-icon>
      <span class="err-text">
        {{ testResult.message }}{{ testResult.version ? ' · ' + testResult.version : '' }}（{{ testResult.elapsedMs }} ms）
      </span>
    </div>
    <div v-if="error" class="banner result danger">
      <el-icon><CircleClose /></el-icon>
      <span class="err-text">{{ error }}</span>
    </div>

    <template #footer>
      <div class="dialog-footer">
        <button class="btn" :disabled="testing || saving" @click="test">
          <el-icon><Connection /></el-icon>{{ testing ? '测试中…' : '测试连接' }}
        </button>
        <span class="spacer"></span>
        <button class="btn" :disabled="saving" @click="visible = false">取消</button>
        <button class="btn primary" :disabled="saving || testing" @click="save">
          {{ saving ? '保存中…' : editing ? '保存修改' : '保存并连接' }}
        </button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { CircleCheck, CircleClose, Coin, Connection, Key } from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import type { AccessMode, ConnectionInput, Engine, TestResult } from '@/types'

const visible = computed({
  get: () => store.state.connDialog.visible,
  set: (v: boolean) => (store.state.connDialog.visible = v),
})
const editing = computed(() => store.state.connDialog.editing)
const keyring = ref(false)
const charsets = ['utf8mb4', 'utf8mb3', 'utf8', 'latin1', 'gbk', 'gb18030']
const engines: { value: Engine; label: string; desc: string; icon: unknown }[] = [
  { value: 'mysql', label: 'MySQL / MariaDB', desc: 'SQL 工作台 · 表数据与结构管理', icon: Coin },
  { value: 'redis', label: 'Redis', desc: '命令控制台 · 键浏览与分类型编辑', icon: Key },
]
const mysqlModes: { value: AccessMode; label: string; tag: string; desc: string }[] = [
  { value: 'readonly', label: '只读模式', tag: '只读', desc: '仅允许 SELECT / SHOW 等查询，禁止一切修改操作' },
  { value: 'normal', label: '普通操作模式', tag: '普通', desc: '允许查询与 INSERT / UPDATE / DELETE，禁止库表结构管理' },
  { value: 'admin', label: '管理模式', tag: '管理', desc: '允许常见 DDL 与 DML，可管理数据库、数据表与账号权限' },
]
const redisModes: { value: AccessMode; label: string; tag: string; desc: string }[] = [
  { value: 'readonly', label: '只读模式', tag: '只读', desc: '仅允许 GET / SCAN / HGETALL 等读取类命令，禁止一切写入' },
  { value: 'normal', label: '普通操作模式', tag: '普通', desc: '允许读取与 SET / HSET / DEL / EXPIRE 等数据写入，禁止管理命令' },
  { value: 'admin', label: '管理模式', tag: '管理', desc: '允许全部已支持命令，含 FLUSHDB / CONFIG / ACL 等管理操作' },
]

const blank = (): ConnectionInput => ({
  name: '',
  type: 'mysql',
  host: '127.0.0.1',
  port: 3306,
  user: 'root',
  password: '',
  clearPassword: false,
  database: '',
  charset: 'utf8mb4',
  connectTimeout: 8,
  accessMode: 'readonly',
  groupId: '',
})
const form = reactive<ConnectionInput>(blank())
// groupChoice 既可以是已有分组 ID，也可以是用户直接输入的新分组名称。
const groupChoice = ref<string>('')
const connGroups = computed(() => store.groupsOf('connection'))
const testing = ref(false)
const saving = ref(false)
const testResult = ref<TestResult | null>(null)
const error = ref('')
let hydrating = false

const isRedis = computed(() => form.type === 'redis')
const modes = computed(() => (isRedis.value ? redisModes : mysqlModes))
// dbIndex 与 form.database 双向同步：Redis 用逻辑库序号，MySQL 用默认库名。
const dbIndex = computed({
  get: () => {
    const n = Number.parseInt(form.database || '0', 10)
    return Number.isFinite(n) ? n : 0
  },
  set: (v: number) => {
    form.database = String(Number.isFinite(v) ? v : 0)
  },
})

// 切换数据源类型时只调整仍处于「另一种类型默认值」的字段，避免覆盖用户输入。
watch(
  () => form.type,
  (t) => {
    if (hydrating || !store.state.connDialog.visible) return
    testResult.value = null
    error.value = ''
    if (t === 'redis') {
      if (form.port === 3306) form.port = 6379
      if (form.user === 'root') form.user = ''
      form.database = '0'
      form.charset = ''
    } else {
      if (form.port === 6379) form.port = 3306
      if (!form.user.trim()) form.user = 'root'
      if (/^\d+$/.test((form.database || '').trim())) form.database = ''
      form.charset = 'utf8mb4'
    }
  },
  { flush: 'sync' },
)

watch(
  () => store.state.connDialog.visible,
  (v) => {
    if (!v) return
    testResult.value = null
    error.value = ''
    api.meta().then((m) => (keyring.value = m.keyring)).catch(() => undefined)
    const c = editing.value
    hydrating = true
    Object.assign(form, blank())
    if (c) {
      const eng = store.engineOf(c)
      Object.assign(form, {
        name: c.name, type: eng, host: c.host, port: c.port, user: c.user, password: '', clearPassword: false,
        database: c.database || (eng === 'redis' ? '0' : ''), charset: c.charset || (eng === 'redis' ? '' : 'utf8mb4'),
        connectTimeout: c.connectTimeout || 8, accessMode: c.accessMode || 'readonly', groupId: c.groupId || '',
      })
      groupChoice.value = c.groupId && connGroups.value.some((g) => g.id === c.groupId) ? c.groupId : ''
    } else {
      groupChoice.value = ''
    }
    hydrating = false
  },
)

// resolveGroup 把选择/输入的分组解析为分组 ID；输入了不存在的名称时自动创建分组。
async function resolveGroup(): Promise<string> {
  const v = (groupChoice.value || '').trim()
  if (!v) return ''
  const byId = connGroups.value.find((g) => g.id === v)
  if (byId) return byId.id
  const byName = connGroups.value.find((g) => g.name === v)
  if (byName) return byName.id
  const created = await store.createGroup('connection', v)
  return created.id
}

function payload(): ConnectionInput {
  return { ...form, type: form.type || 'mysql', id: editing.value?.id }
}

function validate(): string {
  if (!form.host.trim()) return '主机地址不能为空'
  if (!form.port || form.port < 1 || form.port > 65535) return '端口必须在 1-65535 之间'
  if (!isRedis.value && !form.user.trim()) return '用户名不能为空'
  if (isRedis.value && form.database && !/^\d+$/.test(form.database)) return '默认 DB 序号必须是非负整数'
  return ''
}

async function test() {
  const msg = validate()
  if (msg) {
    error.value = msg
    return
  }
  testing.value = true
  error.value = ''
  testResult.value = null
  try {
    testResult.value = await api.testConnection(payload())
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    testing.value = false
  }
}

async function save() {
  const msg = validate()
  if (msg) {
    error.value = msg
    return
  }
  saving.value = true
  error.value = ''
  try {
    form.groupId = await resolveGroup()
    if (editing.value) {
      await api.updateConnection(editing.value.id, form)
      await store.reloadConnections()
      if (store.state.activeConnId === editing.value.id) {
        await store.loadDatabases(editing.value.id)
      }
      ElMessage.success('数据源已更新')
    } else {
      const res = await api.createConnection(form)
      await store.reloadConnections()
      await store.selectConnection(res.connection.id)
      ElMessage.success('数据源已创建并连接')
    }
    visible.value = false
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}

function onClosed() {
  form.password = ''
  testResult.value = null
  error.value = ''
}
</script>

<style scoped>
.conn-form :deep(.el-form-item) {
  margin-bottom: 14px;
}
.conn-form :deep(.el-form-item__label) {
  white-space: nowrap;
}
.conn-form :deep(.el-form-item__label) {
  white-space: nowrap;
}
.row {
  display: flex;
  gap: 10px;
}
.row .grow {
  flex: 1;
  min-width: 0;
}
.row .port {
  width: 206px;
  flex: none;
}
.row .port :deep(.el-input-number) {
  width: 104px;
}
.row .timeout {
  width: 214px;
  flex: none;
}
.row .timeout :deep(.el-input-number) {
  width: 100px;
}
.unit {
  margin-left: 6px;
  color: var(--text-3);
}
.hint {
  margin-top: 4px;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--text-3);
}
.clear-check {
  margin-top: 2px;
  height: 22px;
}
.clear-check :deep(.el-checkbox__label) {
  font-size: 12px;
  color: var(--text-2);
}
.mode-grid {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
}
.mode-card {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  cursor: pointer;
  background: var(--panel);
  transition: border-color 0.12s, background 0.12s;
}
.mode-card:hover {
  border-color: var(--border-strong);
}
.mode-card.active {
  border-color: var(--accent-border);
  background: var(--accent-soft);
}
.mode-card.danger.active {
  border-color: var(--danger);
  background: var(--danger-soft);
}
.mode-card input {
  margin: 2px 0 0;
  accent-color: var(--accent);
  flex: none;
}
.mode-card.danger input {
  accent-color: var(--danger);
}
.mode-name {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 550;
  font-size: 12.5px;
  line-height: 18px;
}
.mode-desc {
  font-size: 11.5px;
  color: var(--text-2);
  line-height: 1.5;
  margin-top: 1px;
}
.engine-grid {
  display: flex;
  gap: 8px;
  width: 100%;
}
.engine-card {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  cursor: pointer;
  transition: border-color 0.12s, background 0.12s;
}
.engine-card:hover {
  border-color: var(--border-strong);
}
.engine-card input {
  display: none;
}
.engine-card .engine-ic {
  font-size: 19px;
  color: var(--text-3);
  flex: none;
}
.engine-card.mysql.active {
  border-color: var(--accent-border);
  background: var(--accent-soft);
}
.engine-card.mysql.active .engine-ic {
  color: var(--accent);
}
.engine-card.redis.active {
  border-color: var(--redis-border);
  background: var(--redis-soft);
}
.engine-card.redis.active .engine-ic {
  color: var(--redis);
}
.engine-main {
  min-width: 0;
}
.engine-name {
  font-weight: 600;
  font-size: 12.5px;
  line-height: 17px;
}
.engine-desc {
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.4;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.db-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
}
.db-row :deep(.el-input-number) {
  width: 104px;
  flex: none;
}
.hint.inline {
  margin-top: 0;
}
.result {
  margin-top: 4px;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
}
.dialog-footer {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
