<template>
  <div class="tab-page redis-tab">
    <!-- 顶部上下文条：Redis 专属暖色标识 + 连接与逻辑库信息 -->
    <div class="redis-head">
      <div class="redis-brand">
        <span class="redis-mark"><el-icon><Monitor /></el-icon></span>
        <span class="rb-title">Redis 控制台</span>
      </div>
      <span class="ctx-chip" :title="`连接到 ${ctxLabel}`">
        <span class="ctx-dot"></span>{{ ctxLabel }}
      </span>
      <span class="tag redis">{{ dbLabel }}</span>
      <span class="tag" :class="store.modeClass(mode)" :title="store.modeHint(mode, 'redis')">{{ store.modeLabel(mode) }}模式</span>
      <span class="spacer"></span>
      <span class="head-label">超时</span>
      <el-select v-model="timeoutSec" size="small" style="width: 80px" :disabled="running">
        <el-option v-for="n in TIMEOUTS" :key="n" :label="`${n} 秒`" :value="n" />
      </el-select>
      <button class="btn sm" title="内置常用语句：选择 Redis 命令模板并直接执行" @click="openQuick">
        <el-icon><Notebook /></el-icon>常用语句
      </button>
      <button class="btn sm" title="命令执行历史" @click="openHistory"><el-icon><Clock /></el-icon>历史</button>
      <button class="btn sm" :disabled="!exchanges.length" title="清空本次会话输出" @click="clearAll">
        <el-icon><Delete /></el-icon>清空
      </button>
    </div>

    <!-- 输出区：每次命令 = 提示行 + 结构化回复 -->
    <div ref="outEl" class="console-out">
      <div v-if="!exchanges.length" class="console-empty">
        <div class="ce-logo">R</div>
        <div class="ce-title">Redis 命令控制台</div>
        <div class="ce-desc">
          输入 Redis 命令并回车执行，结果会按命令与回复类型结构化展示：哈希/配置自动成表，SCAN / KEYS 的键可直接点击查看，INFO 按分区折叠成表。
        </div>
        <div class="ce-hints">
          <span><kbd>Enter</kbd> 执行</span>
          <span><kbd>↑</kbd> <kbd>↓</kbd> 历史命令</span>
          <span><kbd>Esc</kbd> 清空输入</span>
          <span><kbd>Ctrl/⌘ + L</kbd> 清屏</span>
        </div>
      </div>

      <div v-for="ex in exchanges" :key="ex.id" class="exchange" :class="{ 'has-error': !!ex.error || ex.reply?.type === 'error' }">
        <div class="ex-cmd">
          <span class="ex-prompt">{{ prompt }}</span>
          <span class="ex-line">{{ ex.command }}</span>
          <span class="ex-meta">
            <template v-if="ex.pending"><span class="spinner sm"></span>执行中…</template>
            <template v-else>{{ ex.elapsedMs }} ms · {{ ex.at }}</template>
          </span>
          <button v-if="!ex.pending" class="icon-btn sm ex-copy" title="复制命令与结果" @click="copyExchange(ex)">
            <el-icon><DocumentCopy /></el-icon>
          </button>
        </div>
        <div class="ex-out">
          <div v-if="ex.pending" class="ex-pending">…</div>
          <div v-else-if="ex.error" class="rr-error-plain">
            <span class="rr-err-prefix">(error)</span>{{ ex.error }}
          </div>
          <RedisReplyView v-else-if="ex.reply" :reply="ex.reply" :command="firstWord(ex.command)" @open-key="openKey" />
        </div>
      </div>
      <div ref="endEl"></div>
    </div>

    <!-- 底部输入区：提示符 + 快捷命令条 -->
    <div class="console-input-wrap">
      <div class="chips-row">
        <span class="chips-label">快捷命令</span>
        <div class="chips-scroll">
          <button
            v-for="c in CHIPS"
            :key="c.tpl"
            class="cmd-chip"
            :title="`填入模板：${c.tpl}`"
            @click="applyTemplate(c.tpl)"
          >
            {{ c.label }}
          </button>
        </div>
      </div>
      <div class="prompt-bar" :class="{ running }">
        <span class="prompt-text">{{ prompt }}</span>
        <input
          ref="inputEl"
          v-model="cmdText"
          class="prompt-input"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          placeholder="输入 Redis 命令，例如 GET user:1"
          @keydown="onKeydown"
        />
        <button v-if="running" class="btn sm danger" title="取消正在执行的命令" @click="cancel">
          <el-icon><CircleClose /></el-icon>停止
        </button>
        <button v-else class="btn primary sm" :disabled="!cmdText.trim()" @click="execute()">
          <el-icon><CaretRight /></el-icon>执行
        </button>
      </div>
      <div class="prompt-foot">
        支持引号与转义，如 <code>SET greet "hello world"</code>；权限由本地服务强制校验，只读模式仅允许读取类命令。
      </div>
    </div>

    <!-- 命令历史 -->
    <el-drawer v-model="historyOpen" title="Redis 命令历史" :size="460" append-to-body>
      <div class="drawer-body">
        <div class="drawer-tools">
          <span class="dim">最近 {{ history.length }} 条（最多保留 200 条）</span>
          <span class="spacer"></span>
          <button class="btn sm" :disabled="!history.length" @click="clearHistory"><el-icon><Delete /></el-icon>清空历史</button>
        </div>
        <div v-if="!history.length" class="drawer-empty">还没有命令执行记录</div>
        <div v-for="h in history" :key="h.id" class="hist-item" @click="loadHistory(h)">
          <div class="hist-head">
            <span class="tag" :class="h.success ? 'success' : 'danger'">{{ h.success ? '成功' : '失败' }}</span>
            <span class="dim">{{ formatTime(h.executedAt) }}</span>
            <span class="dim">· {{ formatDuration(h.elapsedMs) }}</span>
            <span class="spacer"></span>
            <span v-if="h.database" class="tag">db{{ h.database }}</span>
          </div>
          <pre class="hist-cmd"><code>{{ truncate(h.sql, 260) }}</code></pre>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onActivated, onMounted, reactive, ref } from 'vue'
import {
  CaretRight, CircleClose, Clock, Delete, DocumentCopy, Monitor, Notebook,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import RedisReplyView from './RedisReplyView.vue'
import { copyText, formatDuration, formatTime, truncate } from '@/utils/format'
import { isRedisWriteCommand, replyToText } from '@/utils/redis'
import type { HistoryItem, RedisReply, Tab } from '@/types'

const props = defineProps<{ tab: Tab }>()
const connId = computed(() => props.tab.connId)
const mode = computed(() => store.connMode(connId.value))

const TIMEOUTS = [10, 30, 60, 120, 300]
const CHIPS: { label: string; tpl: string }[] = [
  { label: 'GET', tpl: 'GET key' },
  { label: 'SET', tpl: 'SET key "value"' },
  { label: 'DEL', tpl: 'DEL key' },
  { label: 'TYPE', tpl: 'TYPE key' },
  { label: 'TTL', tpl: 'TTL key' },
  { label: 'KEYS', tpl: 'KEYS *' },
  { label: 'SCAN', tpl: 'SCAN 0 MATCH * COUNT 100' },
  { label: 'HGETALL', tpl: 'HGETALL key' },
  { label: 'HSET', tpl: 'HSET key field value' },
  { label: 'LRANGE', tpl: 'LRANGE key 0 -1' },
  { label: 'SMEMBERS', tpl: 'SMEMBERS key' },
  { label: 'ZRANGE', tpl: 'ZRANGE key 0 -1 WITHSCORES' },
  { label: 'INFO', tpl: 'INFO server' },
  { label: 'DBSIZE', tpl: 'DBSIZE' },
]

interface Exchange {
  id: number
  command: string
  reply?: RedisReply
  error?: string
  elapsedMs: number
  at: string
  pending: boolean
}

const exchanges = ref<Exchange[]>([])
const cmdText = ref('')
const running = ref(false)
const queryId = ref('')
const timeoutSec = ref(30)
const cmdHistory = ref<string[]>([])
const histIdx = ref(-1)
const historyOpen = ref(false)
const history = ref<HistoryItem[]>([])
const outEl = ref<HTMLElement>()
const endEl = ref<HTMLElement>()
const inputEl = ref<HTMLInputElement>()
let seq = 0

// dbSel 与 SQL 工作台一致：优先跟随当前激活连接/库，切到后台标签时用标签自身记录的库。
const dbSel = computed({
  get: () => {
    if (store.state.activeConnId === connId.value && store.state.activeDb) return store.state.activeDb
    return props.tab.db || '0'
  },
  set: (v: string) => {
    props.tab.db = v
    if (store.state.activeConnId === connId.value) store.setActiveDb(v)
  },
})

const conn = computed(() => store.state.connections.find((c) => c.id === connId.value) || null)
const dbLabel = computed(() => `db${dbSel.value || '0'}`)
const ctxLabel = computed(() => {
  const c = conn.value
  return c ? `${c.host}:${c.port}` : '未连接'
})
const prompt = computed(() => `${ctxLabel.value}[${dbSel.value || '0'}]>`)

function firstWord(line: string): string {
  const t = line.trim().split(/\s+/)
  return t[0] || ''
}

function nowLabel(): string {
  return new Date().toLocaleTimeString('zh-CN', { hour12: false })
}

async function scrollToEnd() {
  await nextTick()
  if (outEl.value) outEl.value.scrollTop = outEl.value.scrollHeight
}

function focusInput() {
  inputEl.value?.focus()
}

function pushHistory(text: string) {
  if (cmdHistory.value[cmdHistory.value.length - 1] === text) return
  cmdHistory.value.push(text)
  if (cmdHistory.value.length > 200) cmdHistory.value.shift()
}

async function execute(raw?: string) {
  if (running.value) return
  const text = (raw ?? cmdText.value).trim()
  if (!text) {
    ElMessage.info('请输入 Redis 命令')
    return
  }
  pushHistory(text)
  cmdText.value = ''
  histIdx.value = -1
  const qid = `r_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`
  running.value = true
  queryId.value = qid
  const started = Date.now()
  const ex = reactive<Exchange>({
    id: ++seq,
    command: text,
    pending: true,
    elapsedMs: 0,
    at: nowLabel(),
  })
  exchanges.value.push(ex)
  await scrollToEnd()
  try {
    const res = await api.redisExec({
      queryId: qid,
      connectionId: connId.value,
      db: dbSel.value || '',
      command: text,
      timeoutMs: timeoutSec.value * 1000,
    })
    ex.pending = false
    ex.elapsedMs = res.elapsedMs
    ex.command = res.command || text
    if (res.error) {
      ex.error = res.error.message
      if (res.error.code === 'QUERY_CANCELED') ElMessage.info('命令已取消')
    } else if (res.reply) {
      ex.reply = res.reply
      if (res.reply.type !== 'error' && isRedisWriteCommand(firstWord(ex.command))) store.bumpRedis()
    }
  } catch (e) {
    ex.pending = false
    ex.error = errorMessage(e)
    ex.elapsedMs = Date.now() - started
  } finally {
    running.value = false
    queryId.value = ''
    await scrollToEnd()
    focusInput()
  }
}

async function cancel() {
  if (!queryId.value) return
  try {
    await api.cancelQuery(queryId.value)
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function openQuick() {
  store.openQuickSql('', dbSel.value || '0')
}

function applyTemplate(tpl: string) {
  cmdText.value = tpl
  nextTick(() => {
    const el = inputEl.value
    if (!el) return
    el.focus()
    const start = tpl.indexOf(' ') + 1
    if (start <= 0) {
      el.setSelectionRange(tpl.length, tpl.length)
      return
    }
    let end = tpl.indexOf(' ', start)
    if (end < 0) end = tpl.length
    el.setSelectionRange(start, end)
  })
}

function navHistory(dir: number) {
  const h = cmdHistory.value
  if (!h.length) return
  if (dir > 0) {
    if (histIdx.value < h.length - 1) histIdx.value += 1
  } else if (histIdx.value >= 0) {
    histIdx.value -= 1
  }
  cmdText.value = histIdx.value >= 0 ? h[h.length - 1 - histIdx.value] : ''
  nextTick(() => {
    const el = inputEl.value
    if (el) {
      el.focus()
      el.setSelectionRange(el.value.length, el.value.length)
    }
  })
}

function onKeydown(e: KeyboardEvent) {
  if (e.isComposing) return
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    execute()
    return
  }
  if (e.key === 'ArrowUp') {
    e.preventDefault()
    navHistory(1)
    return
  }
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    navHistory(-1)
    return
  }
  if (e.key === 'Escape') {
    cmdText.value = ''
    return
  }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'l') {
    e.preventDefault()
    clearAll()
  }
}

async function clearAll() {
  if (!exchanges.value.length) return
  if (running.value) {
    ElMessage.warning('有命令正在执行，请先停止或等待完成')
    return
  }
  exchanges.value = []
  focusInput()
}

async function copyExchange(ex: Exchange) {
  const result = ex.error ? `(error) ${ex.error}` : replyToText(ex.reply)
  const text = `${prompt.value} ${ex.command}\n${result}`
  if (await copyText(text)) ElMessage.success('已复制命令与结果')
}

function openKey(key: string) {
  store.openRedisKeyTab(connId.value, dbSel.value || '0', key)
}

async function openHistory() {
  historyOpen.value = true
  try {
    const res = await api.history(connId.value)
    history.value = res.history || []
  } catch (e) {
    ElMessage.error(errorMessage(e))
  }
}

function loadHistory(h: HistoryItem) {
  cmdText.value = h.sql
  historyOpen.value = false
  nextTick(() => {
    focusInput()
    const el = inputEl.value
    if (el) el.setSelectionRange(el.value.length, el.value.length)
  })
}

async function clearHistory() {
  try {
    await ElMessageBox.confirm('确定清空该数据源的全部命令历史吗？', '清空历史', {
      confirmButtonText: '清空',
      cancelButtonText: '取消',
      type: 'warning',
    })
    await api.clearHistory()
    history.value = []
    ElMessage.success('历史已清空')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

onMounted(() => {
  focusInput()
  scrollToEnd()
})
onActivated(() => {
  focusInput()
  scrollToEnd()
})
</script>

<style scoped>
.tab-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--panel);
}
.redis-tab {
  position: relative;
}
.redis-head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--border);
  background: linear-gradient(180deg, var(--redis-soft), transparent 140%), var(--panel);
  flex-wrap: wrap;
}
.redis-brand {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}
.redis-mark {
  width: 22px;
  height: 22px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: linear-gradient(135deg, #e0483c, #a51f15);
  color: #fff;
  font-size: 13px;
  box-shadow: 0 1px 4px rgba(210, 53, 42, 0.35);
}
.rb-title {
  font-weight: 650;
  font-size: 13px;
  letter-spacing: 0.1px;
}
.ctx-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 22px;
  padding: 0 8px;
  border-radius: 11px;
  background: var(--panel-3);
  color: var(--text-2);
  font-family: var(--font-mono);
  font-size: 11.5px;
  white-space: nowrap;
}
.ctx-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--redis);
  flex: none;
}
.head-label {
  font-size: 11.5px;
  color: var(--text-3);
  margin-left: 4px;
  white-space: nowrap;
}
.console-out {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 14px 16px;
  background: var(--panel);
}
.console-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  height: 100%;
  min-height: 220px;
  color: var(--text-3);
  text-align: center;
  padding: 24px;
}
.ce-logo {
  width: 46px;
  height: 46px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 800;
  font-size: 22px;
  color: #fff;
  background: linear-gradient(135deg, #e0483c, #a51f15);
  box-shadow: 0 6px 16px rgba(210, 53, 42, 0.25);
}
.ce-title {
  font-size: 15px;
  font-weight: 650;
  color: var(--text-2);
}
.ce-desc {
  max-width: 520px;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--text-3);
}
.ce-hints {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
  margin-top: 4px;
  font-size: 12px;
  color: var(--text-2);
}
kbd {
  display: inline-block;
  min-width: 18px;
  padding: 1px 5px;
  margin-right: 3px;
  border: 1px solid var(--border-strong);
  border-bottom-width: 2px;
  border-radius: 4px;
  background: var(--panel-2);
  font-family: var(--font-mono);
  font-size: 11px;
  color: var(--text-2);
  text-align: center;
}
.exchange {
  padding: 8px 2px 10px;
  border-bottom: 1px dashed var(--border);
}
.exchange:last-of-type {
  border-bottom: none;
}
.ex-cmd {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.6;
}
.ex-prompt {
  color: var(--redis);
  font-weight: 600;
  flex: none;
  user-select: none;
}
.ex-line {
  color: var(--text);
  font-weight: 600;
  word-break: break-all;
  white-space: pre-wrap;
  min-width: 0;
}
.ex-meta {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  font-family: var(--font-ui);
  font-size: 11px;
  color: var(--text-3);
  white-space: nowrap;
  padding-left: 8px;
}
.ex-copy {
  opacity: 0;
  flex: none;
  align-self: center;
}
.exchange:hover .ex-copy {
  opacity: 0.8;
}
.ex-out {
  margin: 4px 0 0 0;
  padding-left: 2px;
}
.ex-pending {
  color: var(--text-3);
  font-family: var(--font-mono);
}
.rr-error-plain {
  font-family: var(--font-mono);
  font-size: 12.5px;
  color: var(--danger);
  background: var(--danger-soft);
  border-radius: 5px;
  padding: 4px 8px;
  white-space: pre-wrap;
  word-break: break-word;
}
.rr-err-prefix {
  font-weight: 700;
  margin-right: 6px;
}
.spinner {
  width: 13px;
  height: 13px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--redis);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  display: inline-block;
}
.spinner.sm {
  width: 10px;
  height: 10px;
  border-width: 1.5px;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.console-input-wrap {
  flex: none;
  border-top: 1px solid var(--border);
  background: var(--panel-2);
  padding: 7px 12px 8px;
}
.chips-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 7px;
}
.chips-label {
  flex: none;
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.4px;
  color: var(--text-3);
  text-transform: uppercase;
}
.chips-scroll {
  display: flex;
  gap: 5px;
  overflow-x: auto;
  padding-bottom: 1px;
  scrollbar-width: none;
}
.chips-scroll::-webkit-scrollbar {
  display: none;
}
.cmd-chip {
  flex: none;
  height: 22px;
  padding: 0 8px;
  border-radius: 11px;
  border: 1px solid var(--border);
  background: var(--panel);
  color: var(--text-2);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
  transition: border-color 0.12s, color 0.12s, background 0.12s;
}
.cmd-chip:hover {
  border-color: var(--redis-border);
  background: var(--redis-soft);
  color: var(--redis);
}
.prompt-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding: 0 8px 0 11px;
  border: 1px solid var(--border-strong);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: var(--shadow-sm);
  transition: border-color 0.12s, box-shadow 0.12s;
}
.prompt-bar:focus-within {
  border-color: var(--redis-border);
  box-shadow: 0 0 0 2px var(--redis-soft);
}
.prompt-bar.running {
  border-color: var(--redis-border);
}
.prompt-text {
  flex: none;
  font-family: var(--font-mono);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--redis);
  user-select: none;
  white-space: nowrap;
}
.prompt-input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-family: var(--font-mono);
  font-size: 13px;
  caret-color: var(--redis);
}
.prompt-input::placeholder {
  color: var(--text-3);
  font-family: var(--font-ui);
  font-size: 12.5px;
}
.prompt-foot {
  margin-top: 6px;
  font-size: 11px;
  color: var(--text-3);
}
.prompt-foot code {
  font-family: var(--font-mono);
  background: var(--panel-3);
  padding: 0 4px;
  border-radius: 3px;
  color: var(--text-2);
}
/* 历史抽屉 */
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
  border-color: var(--redis-border);
  background: var(--redis-soft);
}
.hist-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
}
.hist-cmd {
  margin: 6px 0 0;
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-2);
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
