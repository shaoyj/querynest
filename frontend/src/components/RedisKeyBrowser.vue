<template>
  <section class="pane redis-pane">
    <div class="pane-head">
      <span class="pane-title">键空间</span>
      <span class="count">{{ keys.length }}</span>
      <span class="spacer"></span>
      <button class="icon-btn" :title="canWrite ? '新建键' : '只读模式不可写入'" :disabled="!canWrite" @click="openNewDialog">
        <el-icon><Plus /></el-icon>
      </button>
      <button class="icon-btn" title="重新扫描" :disabled="loading" @click="reload()">
        <el-icon><Refresh /></el-icon>
      </button>
    </div>
    <div class="search-box">
      <el-icon class="s-icon"><Search /></el-icon>
      <input v-model="pattern" placeholder="匹配模式，如 user:* 或 *" spellcheck="false" @keydown.enter="reload()" />
      <button v-if="pattern !== '*'" class="clear-btn" title="重置为 *" @click="pattern = '*'">×</button>
    </div>
    <div class="scan-meta">
      <span class="mono">db{{ db }}</span>
      <span>·</span>
      <span v-if="loading">扫描中…</span>
      <span v-else-if="error" class="err">扫描失败</span>
      <span v-else>{{ done ? `共 ${keys.length} 个键` : `已加载 ${keys.length} 个，可继续加载` }}</span>
    </div>
    <div class="key-list">
      <div v-if="error" class="tree-hint err">{{ error }}</div>
      <div v-else-if="loading && !keys.length" class="tree-hint">正在扫描键空间…</div>
      <template v-else>
        <div v-for="k in keys" :key="k.key" class="key-item" :class="{ active: isActiveKey(k.key) }" @click="openKey(k.key)">
          <span class="type-badge" :class="`tb-${k.type}`" :title="redisTypeLabel(k.type)">{{ redisTypeShort(k.type) }}</span>
          <span class="key-name ellipsis" :title="k.key">{{ k.key }}</span>
          <span v-if="k.ttl >= 0" class="ttl" :title="formatTTLFull(k.ttl)">{{ formatTTL(k.ttl) }}</span>
          <div class="key-actions" @click.stop>
            <button class="icon-btn sm" title="复制键名" @click="copyKey(k.key)"><el-icon><DocumentCopy /></el-icon></button>
            <button v-if="canWrite" class="icon-btn sm" title="删除键" @click="removeKey(k)"><el-icon><Delete /></el-icon></button>
          </div>
        </div>
        <div v-if="!keys.length && !loading" class="pane-empty">
          <p>{{ pattern.trim() === '*' || !pattern.trim() ? '当前逻辑库还没有键' : '没有匹配该模式的键' }}</p>
          <button v-if="canWrite" class="btn primary sm" @click="openNewDialog">新建键</button>
          <span v-else class="dim">只读模式下仅可浏览与查看</span>
        </div>
        <div v-if="!done && keys.length" class="more-row">
          <button class="btn sm" :disabled="loading" @click="loadMore">{{ loading ? '加载中…' : '加载更多' }}</button>
        </div>
      </template>
    </div>

    <!-- 新建键 -->
    <el-dialog v-model="dlg.visible" title="新建键" width="420px" append-to-body :close-on-click-modal="false">
      <el-form label-width="76px" @submit.prevent @keyup.enter="submitNewKey">
        <el-form-item label="键名" required>
          <el-input v-model="dlg.key" placeholder="例如 user:1001" maxlength="512" spellcheck="false" autofocus />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="dlg.type" style="width: 100%">
            <el-option v-for="t in newKeyTypes" :key="t.value" :label="t.label" :value="t.value" />
          </el-select>
        </el-form-item>
        <template v-if="dlg.type === 'hash'">
          <el-form-item label="字段" required>
            <el-input v-model="dlg.field" placeholder="例如 name" spellcheck="false" />
          </el-form-item>
          <el-form-item label="值">
            <el-input v-model="dlg.value" placeholder="字段值" spellcheck="false" />
          </el-form-item>
        </template>
        <template v-else-if="dlg.type === 'zset'">
          <el-form-item label="成员" required>
            <el-input v-model="dlg.value" placeholder="有序集合成员" spellcheck="false" />
          </el-form-item>
          <el-form-item label="分数">
            <el-input-number v-model="dlg.score" :precision="2" :step="1" controls-position="right" style="width: 140px" />
          </el-form-item>
        </template>
        <template v-else>
          <el-form-item :label="dlg.type === 'string' ? '值' : dlg.type === 'list' ? '元素' : '成员'">
            <el-input v-model="dlg.value" :placeholder="dlg.type === 'string' ? '字符串值（可为空）' : '第一个成员'" spellcheck="false" />
          </el-form-item>
        </template>
        <div class="dlg-hint">创建后可直接在键详情页继续添加、编辑或设置过期时间。</div>
      </el-form>
      <template #footer>
        <button class="btn" @click="dlg.visible = false">取消</button>
        <button class="btn primary" :disabled="dlg.saving || !canWrite" @click="submitNewKey">
          {{ dlg.saving ? '创建中…' : '创建键' }}
        </button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { Delete, DocumentCopy, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import { copyText } from '@/utils/format'
import { formatTTL, formatTTLFull, redisTypeLabel, redisTypeShort } from '@/utils/redis'
import type { RedisKeyItem } from '@/types'

const pattern = ref('*')
const keys = ref<RedisKeyItem[]>([])
const cursor = ref('0')
const done = ref(true)
const loading = ref(false)
const error = ref('')
let reqSeq = 0
let debounceTimer: ReturnType<typeof setTimeout> | null = null

const connId = computed(() => store.state.activeConnId)
const db = computed(() => store.state.activeDb || store.activeConn.value?.database || '0')
const canWrite = computed(() => store.canWrite(connId.value))

const newKeyTypes = [
  { value: 'string', label: 'String · 字符串' },
  { value: 'hash', label: 'Hash · 哈希表' },
  { value: 'list', label: 'List · 列表' },
  { value: 'set', label: 'Set · 集合' },
  { value: 'zset', label: 'ZSet · 有序集合' },
]
const dlg = reactive({
  visible: false,
  key: '',
  type: 'string',
  field: '',
  value: '',
  score: 1,
  saving: false,
})

async function fetchPage(reset: boolean) {
  const cid = connId.value
  if (!cid) return
  const seq = ++reqSeq
  loading.value = true
  error.value = ''
  try {
    const res = await api.redisKeys(cid, db.value, pattern.value.trim() || '*', reset ? '0' : cursor.value, 200)
    if (seq !== reqSeq) return
    if (reset) {
      keys.value = res.keys || []
    } else {
      const seen = new Set(keys.value.map((k) => k.key))
      for (const k of res.keys || []) {
        if (!seen.has(k.key)) keys.value.push(k)
      }
    }
    cursor.value = res.cursor || '0'
    done.value = !!res.done || cursor.value === '0'
  } catch (e) {
    if (seq !== reqSeq) return
    error.value = errorMessage(e)
    if (reset) keys.value = []
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

function reload() {
  fetchPage(true)
}

function loadMore() {
  if (!done.value) fetchPage(false)
}

function isActiveKey(key: string): boolean {
  const t = store.activeTab.value
  return !!t && t.type === 'rediskey' && t.connId === connId.value && t.db === db.value && t.table === key
}

function openKey(key: string) {
  store.openRedisKeyTab(connId.value, db.value, key)
}

async function copyKey(key: string) {
  if (await copyText(key)) ElMessage.success('键名已复制')
}

async function removeKey(k: RedisKeyItem) {
  try {
    await ElMessageBox.confirm(`确定删除键「${k.key}」吗？此操作不可恢复。`, '删除键', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
    const res = await api.redisExec({ connectionId: connId.value, db: db.value, args: ['DEL', k.key], timeoutMs: 15000 })
    if (res.error) {
      ElMessage.error(res.error.message)
      return
    }
    if (res.reply?.type === 'error') {
      ElMessage.error(res.reply.text || '删除失败')
      return
    }
    const tabKey = `rediskey:${connId.value}:${db.value}:${k.key}`
    if (store.state.tabs.some((t) => t.key === tabKey)) store.closeTab(tabKey)
    ElMessage.success(`已删除键 ${k.key}`)
    store.bumpRedis()
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

function openNewDialog() {
  if (!canWrite.value) return
  dlg.key = ''
  dlg.type = 'string'
  dlg.field = ''
  dlg.value = ''
  dlg.score = 1
  dlg.visible = true
}

function buildNewKeyArgs(): string[] | string {
  const key = dlg.key.trim()
  if (!key) return '请输入键名'
  switch (dlg.type) {
    case 'string':
      return ['SET', key, dlg.value]
    case 'hash':
      if (!dlg.field.trim()) return '请输入字段名'
      return ['HSET', key, dlg.field.trim(), dlg.value]
    case 'list':
      return ['RPUSH', key, dlg.value]
    case 'set':
      return ['SADD', key, dlg.value]
    case 'zset':
      if (!dlg.value) return '请输入成员'
      if (!Number.isFinite(dlg.score)) return '分数必须是数字'
      return ['ZADD', key, String(dlg.score), dlg.value]
  }
  return '不支持的类型'
}

async function submitNewKey() {
  if (dlg.saving) return
  const args = buildNewKeyArgs()
  if (typeof args === 'string') {
    ElMessage.warning(args)
    return
  }
  dlg.saving = true
  try {
    const res = await api.redisExec({ connectionId: connId.value, db: db.value, args, timeoutMs: 15000 })
    if (res.error) {
      ElMessage.error(res.error.message)
      return
    }
    if (res.reply?.type === 'error') {
      ElMessage.error(res.reply.text || '创建失败')
      return
    }
    const key = args[1]
    dlg.visible = false
    ElMessage.success(`键 ${key} 已创建`)
    store.openRedisKeyTab(connId.value, db.value, key)
    store.bumpRedis()
  } catch (e) {
    ElMessage.error(errorMessage(e))
  } finally {
    dlg.saving = false
  }
}

watch(
  [() => store.state.activeConnId, () => store.state.activeDb, () => store.state.redisRev],
  ([cid]) => {
    if (!cid || store.connEngine(cid) !== 'redis') return
    reload()
  },
  { immediate: true },
)

watch(pattern, () => {
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => reload(), 350)
})

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
})
</script>

<style scoped>
.redis-pane {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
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
.pane-title::before {
  content: '';
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--redis);
  margin-right: 5px;
  vertical-align: 1px;
}
.count {
  font-size: 11px;
  color: var(--text-3);
  background: var(--panel-3);
  border-radius: 8px;
  padding: 0 6px;
  line-height: 16px;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 8px 6px;
  padding: 0 8px;
  height: 28px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  flex: none;
}
.search-box:focus-within {
  border-color: var(--redis-border);
  box-shadow: 0 0 0 2px var(--redis-soft);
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
  font-family: var(--font-mono);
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
.scan-meta {
  flex: none;
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 0 12px 5px;
  font-size: 11px;
  color: var(--text-3);
}
.scan-meta .mono {
  color: var(--text-2);
  font-family: var(--font-mono);
}
.scan-meta .err {
  color: var(--danger);
}
.key-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 6px 12px;
}
.tree-hint {
  padding: 6px 12px;
  font-size: 12px;
  color: var(--text-3);
}
.tree-hint.err {
  color: var(--danger);
  white-space: normal;
  word-break: break-all;
}
.key-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  /* 固定预留右侧操作区，悬停不挤压键名 / TTL */
  padding: 0 50px 0 6px;
  border-radius: 5px;
  cursor: pointer;
  font-size: 12.5px;
  color: var(--text);
}
.key-item:hover {
  background: var(--panel-3);
}
.key-item.active {
  background: var(--redis-soft);
  color: var(--redis);
  font-weight: 550;
}
.type-badge {
  width: 16px;
  height: 16px;
  border-radius: 4px;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 700;
  background: var(--panel-3);
  color: var(--text-2);
}
.tb-string {
  color: var(--t-string);
  background: var(--t-string-soft);
}
.tb-hash {
  color: var(--t-hash);
  background: var(--t-hash-soft);
}
.tb-list {
  color: var(--t-list);
  background: var(--t-list-soft);
}
.tb-set {
  color: var(--t-set);
  background: var(--t-set-soft);
}
.tb-zset {
  color: var(--t-zset);
  background: var(--t-zset-soft);
}
.tb-stream {
  color: var(--t-stream);
  background: var(--t-stream-soft);
}
.key-name {
  flex: 1;
  min-width: 0;
  font-family: var(--font-mono);
  font-size: 12px;
}
.ttl {
  flex: none;
  font-size: 10.5px;
  color: var(--text-3);
  background: var(--panel-3);
  border-radius: 4px;
  padding: 0 4px;
  line-height: 16px;
}
/* 操作按钮为绝对定位浮层：只切换透明度，不占布局、不隐藏 TTL，悬停不重排 */
.key-actions {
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
.key-item:hover .key-actions,
.key-item:focus-within .key-actions {
  opacity: 1;
  visibility: visible;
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
  padding: 22px 12px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}
.pane-empty p {
  margin: 0;
}
.more-row {
  display: flex;
  justify-content: center;
  padding: 8px 0 4px;
}
.dlg-hint {
  font-size: 11.5px;
  color: var(--text-3);
  padding-left: 76px;
  line-height: 1.5;
}
</style>
