<template>
  <!-- INFO：按 section 分组展示为键值表 -->
  <div v-if="infoData" class="rr rr-info">
    <div v-for="sec in infoData.sections" :key="sec.section" class="rr-info-sec">
      <div v-if="sec.section" class="rr-info-title">{{ sec.section }}</div>
      <table class="rr-table">
        <tbody>
          <tr v-for="(row, i) in sec.rows" :key="i">
            <td class="rr-k">{{ row[0] }}</td>
            <td class="rr-v">{{ row[1] }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="infoData.capped" class="rr-note">输出较长，仅展示前 {{ infoData.shown }} 项</div>
  </div>

  <!-- HGETALL / HSCAN / ZSCAN / CONFIG GET：成对数据展示为表格 -->
  <div v-else-if="pairsData" class="rr rr-pairs">
    <div v-if="pairsData.cursor !== undefined" class="rr-scan-line">
      游标 <b>{{ pairsData.cursor }}</b> · {{ pairsData.rows.length }} 项
    </div>
    <table v-if="pairsData.rows.length" class="rr-table rr-table-full">
      <thead>
        <tr>
          <th>字段 / 成员</th>
          <th>值 / 分数</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, i) in pairsData.rows" :key="i">
          <td class="rr-k">{{ row[0] }}</td>
          <td class="rr-v">{{ row[1] }}</td>
        </tr>
      </tbody>
    </table>
    <div v-else class="rr-nil">(empty)</div>
  </div>

  <!-- KEYS / SCAN / SSCAN：键以可点击标签展示，点击直接打开键详情 -->
  <div v-else-if="keysData" class="rr rr-keys">
    <div v-if="keysData.cursor !== undefined" class="rr-scan-line">
      游标 <b>{{ keysData.cursor }}</b> · 本页 {{ keysData.keys.length }} 个键
      <span v-if="keysData.more" class="rr-more">（还有更多，可在左侧键空间继续浏览）</span>
    </div>
    <div v-if="keysData.keys.length" class="rr-keychips">
      <button
        v-for="k in keysData.keys"
        :key="k"
        class="rr-keychip"
        :title="`打开键 ${k}`"
        @click="emit('open-key', k)"
      >
        <span class="rr-keydot"></span>{{ k }}
      </button>
    </div>
    <div v-else class="rr-nil">(empty)</div>
  </div>

  <!-- 通用回复渲染（含嵌套数组递归） -->
  <div v-else class="rr">
    <div v-if="reply.type === 'array'" class="rr-arr">
      <div v-if="!items.length" class="rr-nil">(empty array)</div>
      <div v-for="(it, i) in items" :key="i" class="rr-arr-row">
        <span class="rr-idx">{{ i + 1 }})</span>
        <RedisReplyView :reply="it" class="rr-arr-val" />
      </div>
      <div v-if="reply.truncated" class="rr-note">数组过长，仅显示前 {{ items.length }} 项</div>
    </div>
    <div v-else-if="reply.type === 'bulk'" class="rr-bulk">
      <pre class="rr-pre">{{ reply.text }}</pre>
      <div v-if="reply.truncated" class="rr-note">
        值过长已截断（原始 {{ reply.size }} 字节，仅展示前 {{ reply.text?.length || 0 }} 个字符）
      </div>
    </div>
    <div v-else-if="reply.type === 'integer'" class="rr-int">(integer) {{ reply.int ?? 0 }}</div>
    <div v-else-if="reply.type === 'simple'" class="rr-simple">{{ reply.text }}</div>
    <div v-else-if="reply.type === 'error'" class="rr-error">
      <span class="rr-err-prefix">(error)</span>{{ reply.text }}
    </div>
    <div v-else class="rr-nil">(nil)</div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { RedisReply } from '@/types'

const props = defineProps<{ reply: RedisReply; command?: string }>()
const emit = defineEmits<{ (e: 'open-key', key: string): void }>()

const isTop = computed(() => !!props.command)
const cmd = computed(() => (props.command || '').toUpperCase())
const items = computed(() => props.reply.items || [])

function textOf(r: RedisReply): string {
  if (!r) return ''
  if (r.type === 'nil') return '(nil)'
  if (r.type === 'integer') return String(r.int ?? 0)
  return r.text ?? ''
}

// INFO 返回批量字符串：解析成 section + 键值行，避免一整段文本难以阅读。
const infoData = computed(() => {
  if (!(isTop.value && cmd.value === 'INFO' && props.reply.type === 'bulk')) return null
  const lines = (props.reply.text || '').split(/\r?\n/)
  const sections: { section: string; rows: [string, string][] }[] = []
  let cur: { section: string; rows: [string, string][] } | null = null
  let shown = 0
  let capped = false
  for (const raw of lines) {
    const line = raw.trim()
    if (!line) continue
    if (line.startsWith('#')) {
      cur = { section: line.replace(/^#+\s*/, ''), rows: [] }
      sections.push(cur)
      continue
    }
    const i = line.indexOf(':')
    if (i <= 0) continue
    if (!cur) {
      cur = { section: '', rows: [] }
      sections.push(cur)
    }
    if (shown >= 600) {
      capped = true
      break
    }
    cur.rows.push([line.slice(0, i), line.slice(i + 1)])
    shown++
  }
  return { sections: sections.filter((s) => s.rows.length > 0), shown, capped }
})

// HGETALL / CONFIG / HSCAN / ZSCAN：扁平 [k, v, k, v...] 展示为表格。
const pairsData = computed(() => {
  if (!(isTop.value && props.reply.type === 'array')) return null
  const c = cmd.value
  let flat: RedisReply[] | null = null
  let cursor: string | undefined
  if (c === 'HGETALL' || c === 'CONFIG') {
    flat = items.value
  } else if (c === 'HSCAN' || c === 'ZSCAN') {
    if (items.value.length < 2) return null
    cursor = textOf(items.value[0])
    const arr = items.value[1]
    flat = arr.type === 'array' ? arr.items || [] : []
  } else {
    return null
  }
  const rows: [string, string][] = []
  for (let i = 0; i + 1 < flat.length; i += 2) rows.push([textOf(flat[i]), textOf(flat[i + 1])])
  return { cursor, rows }
})

// KEYS / SCAN / SSCAN：键标签列表，点击后由父组件打开键详情标签页。
const keysData = computed(() => {
  if (!(isTop.value && props.reply.type === 'array')) return null
  const c = cmd.value
  if (c === 'KEYS') {
    return { cursor: undefined as string | undefined, more: false, keys: items.value.map(textOf) }
  }
  if (c === 'SCAN' || c === 'SSCAN') {
    if (items.value.length < 2) return null
    const cursor = textOf(items.value[0])
    const arr = items.value[1]
    const keys = arr.type === 'array' ? (arr.items || []).map(textOf) : []
    return { cursor, more: cursor !== '0', keys }
  }
  return null
})
</script>

<style scoped>
.rr {
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--text);
  min-width: 0;
}
.rr-simple {
  color: var(--text);
}
.rr-int {
  color: var(--warning);
  font-weight: 600;
}
.rr-nil {
  color: var(--text-3);
  font-style: italic;
}
.rr-error {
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
.rr-pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.55;
  max-height: 320px;
  overflow: auto;
  background: var(--panel-3);
  border: 1px solid var(--border);
  border-radius: 5px;
  padding: 6px 9px;
}
.rr-note {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--warning);
  font-family: var(--font-ui);
}
.rr-arr-row {
  display: flex;
  gap: 6px;
  align-items: flex-start;
}
.rr-idx {
  color: var(--text-3);
  flex: none;
  min-width: 24px;
  text-align: right;
  user-select: none;
}
.rr-arr-val {
  flex: 1;
  min-width: 0;
}
.rr-scan-line {
  font-family: var(--font-ui);
  font-size: 12px;
  color: var(--text-2);
  margin-bottom: 6px;
}
.rr-scan-line b {
  font-family: var(--font-mono);
  color: var(--text);
}
.rr-more {
  color: var(--text-3);
}
.rr-keychips {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.rr-keychip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 9px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: var(--panel);
  color: var(--text);
  font-family: var(--font-mono);
  font-size: 12px;
  cursor: pointer;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rr-keychip:hover {
  border-color: var(--redis-border);
  background: var(--redis-soft);
  color: var(--redis);
}
.rr-keydot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--redis);
  flex: none;
}
.rr-table {
  border-collapse: collapse;
  width: 100%;
  font-family: var(--font-mono);
  font-size: 12px;
}
.rr-table td,
.rr-table th {
  text-align: left;
  padding: 3px 8px;
  border-bottom: 1px solid var(--border);
  vertical-align: top;
  word-break: break-all;
}
.rr-table th {
  font-family: var(--font-ui);
  font-weight: 600;
  color: var(--text-3);
  font-size: 11.5px;
  background: var(--panel-2);
}
.rr-table tr:last-child td {
  border-bottom: none;
}
.rr-k {
  color: var(--text-2);
  white-space: nowrap;
  width: 1%;
}
.rr-v {
  color: var(--text);
}
.rr-info {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.rr-info-title {
  font-family: var(--font-ui);
  font-size: 11.5px;
  font-weight: 650;
  letter-spacing: 0.4px;
  text-transform: uppercase;
  color: var(--redis);
  margin-bottom: 2px;
}
.rr-info-sec {
  border: 1px solid var(--border);
  border-radius: 5px;
  overflow: hidden;
  background: var(--panel-2);
}
.rr-info-sec .rr-table td {
  border-bottom-color: var(--border);
}
.rr-info-title {
  padding: 4px 8px 3px;
  background: var(--panel-3);
  margin-bottom: 0;
}
.rr-table-full {
  table-layout: auto;
}
</style>
