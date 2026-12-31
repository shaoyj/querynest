<template>
  <el-dialog
    :model-value="modelValue"
    :title="title"
    width="640px"
    append-to-body
    :close-on-click-modal="false"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
    @open="init"
  >
    <div class="row-dialog">
      <div v-if="mode === 'view'" class="view-list">
        <div v-for="f in viewRows" :key="f.name" class="view-row">
          <div class="view-label">
            <span class="fname">{{ f.name }}</span>
            <span class="ftype">{{ f.type }}</span>
          </div>
          <pre v-if="f.isJson" class="view-value json mono">{{ f.text }}</pre>
          <div v-else class="view-value" :class="{ null: f.isNull }">{{ f.text }}</div>
        </div>
      </div>
      <div v-else class="form-list">
        <div v-if="mode === 'edit' && !hasPrimaryKey" class="banner warning">
          <el-icon><Warning /></el-icon>
          <span>该表没有主键：保存时将按整行所有字段匹配原记录，并校验仅影响 1 行。</span>
        </div>
        <div class="form-grid">
          <div v-for="(st, i) in states" :key="st.spec.name" class="field-row" :class="{ skipped: st.spec.generated }">
            <div class="field-label">
              <div class="fl-top">
                <span class="fname mono">{{ st.spec.name }}</span>
                <span class="ftype">{{ st.spec.type }}</span>
              </div>
              <div class="fl-flags">
                <span v-if="primaryKey.includes(st.spec.name)" class="tag accent">主键</span>
                <span v-if="st.spec.autoIncrement" class="tag">自增</span>
                <span v-if="st.spec.generated" class="tag">生成列</span>
                <span v-if="st.spec.comment" class="fcomment ellipsis" :title="st.spec.comment">{{ st.spec.comment }}</span>
              </div>
            </div>
            <div class="field-control">
              <template v-if="st.spec.generated">
                <span class="ro-hint">由数据库自动计算，不可直接写入</span>
              </template>
              <template v-else-if="st.spec.kind === 'binary' && mode === 'edit'">
                <span class="ro-hint mono">{{ binaryHint(st) }}</span>
              </template>
              <template v-else>
                <div v-if="st.spec.kind === 'text' || st.spec.kind === 'json'" class="ctl-col">
                  <label v-if="st.spec.nullable" class="null-check" :title="st.mode === 'null' ? '点击取消 NULL' : '设为 NULL'">
                    <input type="checkbox" :checked="st.mode === 'null'" @change="toggleNull(st, ($event.target as HTMLInputElement).checked)" />
                    <span>NULL</span>
                  </label>
                  <textarea
                    v-model="st.value"
                    class="text-area mono"
                    rows="3"
                    :disabled="st.mode === 'null'"
                    :placeholder="placeholderFor(st)"
                    spellcheck="false"
                    @input="onInput(st)"
                  ></textarea>
                </div>
                <div v-else class="ctl-row">
                  <label v-if="st.spec.nullable" class="null-check" :title="st.mode === 'null' ? '点击取消 NULL' : '设为 NULL'">
                    <input type="checkbox" :checked="st.mode === 'null'" @change="toggleNull(st, ($event.target as HTMLInputElement).checked)" />
                    <span>NULL</span>
                  </label>
                  <input
                    v-model="st.value"
                    class="text-input"
                    :class="{ 'is-null': st.mode === 'null' }"
                    :disabled="st.mode === 'null'"
                    :placeholder="placeholderFor(st)"
                    spellcheck="false"
                    @input="onInput(st)"
                  />
                </div>
                <div v-if="st.mode === 'default'" class="use-default">
                  使用列默认值<span v-if="st.spec.default !== null">（{{ st.spec.default === '' ? "''" : st.spec.default }}）</span>
                  <button class="link-btn" @click="st.mode = 'value'">改为手动输入</button>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>
      <div v-if="error" class="banner danger">
        <el-icon><CircleClose /></el-icon><span class="err-text">{{ error }}</span>
      </div>
    </div>
    <template #footer>
      <template v-if="mode === 'view'">
        <button class="btn" @click="emit('update:modelValue', false)">关闭</button>
        <button class="btn primary" @click="copyRow">复制整行</button>
      </template>
      <template v-else>
        <span class="footer-hint">{{ mode === 'insert' ? '留空的字段将按列默认值 / NULL 处理' : '仅提交发生变化的字段' }}</span>
        <span class="spacer"></span>
        <button class="btn" :disabled="saving" @click="emit('update:modelValue', false)">取消</button>
        <button class="btn primary" :disabled="saving" @click="save">
          {{ saving ? '保存中…' : mode === 'insert' ? '新增记录' : '保存修改' }}
        </button>
      </template>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { CircleClose, Warning } from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import { copyText, isBinary, valueDetail } from '@/utils/format'
import type { CellInput, FieldSpec } from '@/types'

interface FieldState {
  spec: FieldSpec
  mode: 'default' | 'null' | 'value'
  value: string
  initialValue: string
  initialMode: 'default' | 'null' | 'value'
  initialNull: boolean
  binaryReadonly: boolean
  binaryText: string
}

const props = defineProps<{
  modelValue: boolean
  mode: 'insert' | 'edit' | 'view'
  connId: string
  db: string
  table: string
  fields: FieldSpec[]
  row?: Record<string, unknown> | null
  primaryKey: string[]
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved'): void
}>()

const states = ref<FieldState[]>([])
const saving = ref(false)
const error = ref('')
const hasPrimaryKey = computed(() => props.primaryKey.length > 0)

const title = computed(() => {
  if (props.mode === 'insert') return `新增记录 · ${props.table}`
  if (props.mode === 'edit') return `编辑记录 · ${props.table}`
  return `记录详情 · ${props.table}`
})

const viewRows = computed(() =>
  props.fields.map((f) => {
    const raw = props.row ? props.row[f.name] : undefined
    const d = valueDetail(raw as never)
    return { name: f.name, type: f.type, text: d.text, isNull: d.isNull, isJson: d.isJson }
  }),
)

function rawToState(f: FieldSpec, raw: unknown, existing: boolean): FieldState {
  // 生成列与（编辑态的）二进制列不可写入
  if (f.generated) {
    return { spec: f, mode: 'default', value: '', initialValue: '', initialMode: 'default', initialNull: false, binaryReadonly: true, binaryText: '' }
  }
  if (existing) {
    let nullish = false
    let text = ''
    let binaryReadonly = false
    let binaryText = ''
    if (f.kind === 'binary' && raw !== null && raw !== undefined) {
      binaryReadonly = true
      binaryText = isBinary(raw) ? `${raw.$binary}（${raw.$size} 字节）` : String(raw)
    } else if (raw === null || raw === undefined) {
      nullish = true
      text = ''
    } else if (typeof raw === 'object') {
      text = JSON.stringify(raw)
    } else {
      text = String(raw)
    }
    const mode: FieldState['mode'] = nullish && f.nullable ? 'null' : 'value'
    return {
      spec: f, mode, value: text, initialValue: text, initialMode: mode, initialNull: nullish, binaryReadonly, binaryText,
    }
  }
  // 新增
  if (f.autoIncrement) {
    return { spec: f, mode: 'default', value: '', initialValue: '', initialMode: 'default', initialNull: false, binaryReadonly: false, binaryText: '' }
  }
  if (f.nullable) {
    // 可空列默认 NULL（若列有默认值则由用户输入覆盖；与 MySQL 语义一致：不提供值 = NULL / 默认）
    const hasDefault = f.default !== null
    const mode: FieldState['mode'] = hasDefault ? 'default' : 'null'
    return { spec: f, mode, value: '', initialValue: '', initialMode: mode, initialNull: true, binaryReadonly: false, binaryText: '' }
  }
  if (f.default !== null) {
    return { spec: f, mode: 'default', value: '', initialValue: '', initialMode: 'default', initialNull: false, binaryReadonly: false, binaryText: '' }
  }
  return { spec: f, mode: 'value', value: '', initialValue: '', initialMode: 'value', initialNull: false, binaryReadonly: false, binaryText: '' }
}

function init() {
  error.value = ''
  saving.value = false
  const existing = props.mode === 'edit'
  states.value = props.fields.map((f) => rawToState(f, props.row ? props.row[f.name] : undefined, existing))
}

function binaryHint(st: FieldState): string {
  if (!st.binaryReadonly) return ''
  return st.binaryText ? `二进制内容（${st.binaryText}），请使用 SQL 工作台修改` : '二进制列请在 SQL 工作台修改'
}

function placeholderFor(st: FieldState): string {
  if (st.mode === 'null') return 'NULL'
  if (st.mode === 'default') {
    if (st.spec.autoIncrement) return '自动生成（留空使用默认值）'
    return '使用列默认值'
  }
  if (st.spec.kind === 'json') return '例如 {"key": "value"}'
  if (st.spec.kind === 'binary') return '输入文本（将按字符串写入二进制列）'
  return st.spec.type
}

function toggleNull(st: FieldState, checked: boolean) {
  if (checked) {
    st.mode = 'null'
  } else {
    st.mode = st.initialMode === 'default' && !st.initialNull ? 'default' : 'value'
  }
}

function onInput(st: FieldState) {
  if (st.mode !== 'value') st.mode = 'value'
}

function buildInsertValues(): Record<string, CellInput> {
  const values: Record<string, CellInput> = {}
  for (const st of states.value) {
    if (st.spec.generated) continue
    if (st.mode === 'default') continue
    if (st.mode === 'null') {
      values[st.spec.name] = { set: true, null: true }
    } else {
      values[st.spec.name] = { set: true, value: st.value }
    }
  }
  return values
}

function buildChanges(): Record<string, CellInput> {
  const changes: Record<string, CellInput> = {}
  for (const st of states.value) {
    if (st.spec.generated || st.binaryReadonly) continue
    if (st.mode === 'null') {
      if (st.initialMode !== 'null') changes[st.spec.name] = { set: true, null: true }
      continue
    }
    if (st.mode === 'default') continue
    // 原来是 NULL，现在取消勾选：即使文本为空也提交空字符串
    if (st.initialMode === 'null') {
      changes[st.spec.name] = { set: true, value: st.value }
      continue
    }
    if (st.value !== st.initialValue) {
      changes[st.spec.name] = { set: true, value: st.value }
    }
  }
  return changes
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    if (props.mode === 'insert') {
      const values = buildInsertValues()
      if (!Object.keys(values).length) {
        error.value = '请至少填写一个字段'
        return
      }
      await api.insertRow(props.connId, props.db, props.table, values)
      ElMessage.success('记录已新增')
    } else {
      const changes = buildChanges()
      if (!Object.keys(changes).length) {
        ElMessage.info('没有修改任何字段')
        emit('update:modelValue', false)
        return
      }
      await api.updateRow(props.connId, props.db, props.table, props.row || {}, changes)
      ElMessage.success('记录已更新')
    }
    emit('saved')
    emit('update:modelValue', false)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}

async function copyRow() {
  if (!props.row) return
  const text = props.fields.map((f) => props.row?.[f.name]).map((v) => (v === null || v === undefined ? '' : typeof v === 'object' ? JSON.stringify(v) : String(v))).join('\t')
  if (await copyText(text)) ElMessage.success('已复制整行（制表符分隔）')
  else ElMessage.error('复制失败，请检查浏览器剪贴板权限')
}
</script>

<style scoped>
.row-dialog {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 62vh;
  overflow: auto;
}
.form-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.field-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
}
.field-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}
.fl-top {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}
.fname {
  font-weight: 600;
  font-size: 12.5px;
  color: var(--text);
}
.ftype {
  font-size: 11.5px;
  color: var(--text-3);
  font-family: var(--font-mono);
}
.fl-flags {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  flex: none;
  max-width: 60%;
}
.fcomment {
  font-size: 11.5px;
  color: var(--text-3);
}
.field-control {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.ctl-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.ctl-col {
  display: flex;
  flex-direction: column;
  gap: 5px;
  align-items: flex-start;
}
.null-check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
  color: var(--text-2);
  white-space: nowrap;
  flex: none;
  padding: 0 6px;
  height: 28px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  cursor: pointer;
  user-select: none;
}
.null-check input {
  accent-color: var(--accent);
  margin: 0;
}
.null-check:has(input:checked) {
  border-color: var(--accent-border);
  background: var(--accent-soft);
  color: var(--accent);
}
.text-input,
.text-area {
  width: 100%;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
  font-size: 13px;
  padding: 5px 9px;
  outline: none;
  font-family: var(--font-ui);
}
.text-input {
  height: 30px;
  flex: 1;
  min-width: 0;
}
.text-area {
  resize: vertical;
  min-height: 64px;
  line-height: 1.5;
}
.text-input:focus,
.text-area:focus {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.text-input.is-null {
  background: var(--panel-3);
  color: var(--text-3);
}
.text-input:disabled,
.text-area:disabled {
  background: var(--panel-3);
  color: var(--text-3);
  cursor: not-allowed;
}
.use-default {
  font-size: 11.5px;
  color: var(--text-3);
  display: flex;
  align-items: center;
  gap: 6px;
}
.link-btn {
  border: none;
  background: transparent;
  color: var(--accent);
  cursor: pointer;
  padding: 0;
  font-size: 11.5px;
}
.link-btn:hover {
  text-decoration: underline;
}
.ro-hint {
  font-size: 12px;
  color: var(--text-3);
  word-break: break-all;
}
.view-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.view-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
}
.view-label {
  display: flex;
  align-items: baseline;
  gap: 6px;
}
.view-value {
  font-size: 13px;
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--text);
}
.view-value.null {
  color: var(--grid-null);
  font-style: italic;
  font-size: 12px;
}
.view-value.json {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 5px;
  padding: 6px 8px;
  overflow: auto;
  max-height: 160px;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
}
.footer-hint {
  font-size: 11.5px;
  color: var(--text-3);
}
:deep(.el-dialog__footer) {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
