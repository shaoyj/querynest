<script lang="ts">
type SuggestTable = { name: string; type?: string }
type SuggestCtx = { tables: () => SuggestTable[] }
// 每个编辑器 model 对应自己的表上下文，避免多标签页共享补全来源或重复注册 provider
const modelSuggestCtx = new WeakMap<object, SuggestCtx>()
let completionProviderReady = false

// 匹配等级：0 完全相等 / 1 最左前缀 / 2 分隔符后命中 / 3 子序列模糊
type TableMatch = { t: SuggestTable; tier: number; score: number }

function subsequenceScore(q: string, name: string): number {
  let qi = 0
  let first = -1
  let last = -1
  for (let i = 0; i < name.length && qi < q.length; i++) {
    if (name[i] === q[qi]) {
      if (first < 0) first = i
      last = i
      qi++
    }
  }
  if (qi < q.length) return -1
  // 首次命中越靠左、跨度越短、表名越短越靠前
  return first * 1000 + (last - first) * 10 + name.length
}

function matchTable(q: string, name: string): Omit<TableMatch, 't'> | null {
  if (name === q) return { tier: 0, score: 0 }
  if (name.startsWith(q)) return { tier: 1, score: 0 }
  const at = name.indexOf(q)
  if (at > 0 && /[^a-z0-9]/.test(name[at - 1])) return { tier: 2, score: at * 1000 + name.length }
  const score = subsequenceScore(q, name)
  return score >= 0 ? { tier: 3, score } : null
}

// 表名联想：最左匹配优先（完全相等 → 前缀 → 分隔符边界 → 子序列模糊），合并后取前 10 条
function matchTableNames(tables: SuggestTable[], input: string): SuggestTable[] {
  const q = input.trim().toLowerCase()
  if (!q) return []
  const matched: TableMatch[] = []
  for (const t of tables) {
    const r = matchTable(q, t.name.toLowerCase())
    if (r) matched.push({ t, ...r })
  }
  matched.sort(
    (a, b) =>
      a.tier - b.tier ||
      a.score - b.score ||
      a.t.name.localeCompare(b.t.name, undefined, { numeric: true, sensitivity: 'base' }),
  )
  return matched.slice(0, 10).map((x) => x.t)
}

// ---------- 智能执行：定位光标附近最近的一条以分号结尾的完整 SQL ----------

interface SqlSpan {
  start: number
  end: number
  text: string
}

// 按分号切分语句，跳过字符串、反引号标识符与注释，返回完整语句（含结尾分号）的字符区间。
function completeStatements(sql: string): SqlSpan[] {
  const spans: SqlSpan[] = []
  let start = 0
  let i = 0
  let quote = ''
  while (i < sql.length) {
    const ch = sql[i]
    if (quote) {
      if (ch === '\\' && quote !== '`') {
        i += 2
        continue
      }
      if (ch === quote) {
        if (quote === "'" && sql[i + 1] === "'") {
          i += 2
          continue
        }
        quote = ''
      }
      i++
      continue
    }
    if (ch === '-' && sql[i + 1] === '-') {
      const nl = sql.indexOf('\n', i + 2)
      i = nl < 0 ? sql.length : nl + 1
      continue
    }
    if (ch === '#') {
      const nl = sql.indexOf('\n', i + 1)
      i = nl < 0 ? sql.length : nl + 1
      continue
    }
    if (ch === '/' && sql[i + 1] === '*') {
      const end = sql.indexOf('*/', i + 2)
      i = end < 0 ? sql.length : end + 2
      continue
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      quote = ch
      i++
      continue
    }
    if (ch === ';') {
      const raw = sql.slice(start, i + 1)
      const text = raw.trim()
      if (text && text !== ';') {
        const s = start + (raw.length - raw.trimStart().length)
        spans.push({ start: s, end: s + text.length, text })
      }
      start = i + 1
    }
    i++
  }
  return spans
}

// 光标在完整语句内时取该条；否则取距离光标最近的完整语句（距离相同优先光标之前的语句）。
function nearestCompleteStatement(sql: string, caret: number): SqlSpan | null {
  let best: SqlSpan | null = null
  let bestDist = Infinity
  for (const s of completeStatements(sql)) {
    if (caret >= s.start && caret <= s.end) return s
    const dist = caret < s.start ? s.start - caret : caret - s.end
    if (dist < bestDist) {
      best = s
      bestDist = dist
    }
  }
  return best
}
</script>

<template>
  <div class="monaco-wrap">
    <div ref="el" class="monaco-host"></div>
    <div v-if="!ready" class="editor-loading">
      <span class="spinner"></span>
      正在加载 SQL 编辑器…
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import EditorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker'

const props = defineProps<{ modelValue: string; theme: 'light' | 'dark'; tables?: SuggestTable[] }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'run'): void
  (e: 'run-selection'): void
  (e: 'smart-run', sql: string): void
  (e: 'save'): void
}>()

type Monaco = typeof import('monaco-editor')
type Editor = import('monaco-editor').editor.IStandaloneCodeEditor

const el = ref<HTMLElement>()
const ready = ref(false)
let monaco: Monaco | null = null
let editor: Editor | null = null
let disposed = false

type EditorRange = { startLineNumber: number; startColumn: number; endLineNumber: number; endColumn: number }
let pendingDecorations: { clear(): void } | null = null
let pendingRange: EditorRange | null = null
let pendingText = ''
let pendingVersion = -1
let applyingSelection = false

function sameRange(a: EditorRange, b: EditorRange): boolean {
  return (
    a.startLineNumber === b.startLineNumber &&
    a.startColumn === b.startColumn &&
    a.endLineNumber === b.endLineNumber &&
    a.endColumn === b.endColumn
  )
}

function clearPending() {
  pendingDecorations?.clear()
  pendingDecorations = null
  pendingRange = null
  pendingText = ''
  pendingVersion = -1
}

// 第一次按下：选中并高亮光标处最近的一条完整 SQL；同一内容未变化时再按一次：执行该 SQL。
function smartExecute() {
  if (!editor) return
  const model = editor.getModel()
  if (!model) return
  if (pendingRange && pendingVersion === model.getVersionId()) {
    const sql = pendingText
    clearPending()
    emit('smart-run', sql)
    return
  }
  clearPending()
  const pos = editor.getPosition()
  if (!pos) return
  const found = nearestCompleteStatement(model.getValue(), model.getOffsetAt(pos))
  if (!found) {
    ElMessage.info('光标附近没有以分号结尾的完整 SQL')
    return
  }
  const start = model.getPositionAt(found.start)
  const end = model.getPositionAt(found.end)
  const range: EditorRange = {
    startLineNumber: start.lineNumber,
    startColumn: start.column,
    endLineNumber: end.lineNumber,
    endColumn: end.column,
  }
  pendingRange = range
  pendingText = found.text
  pendingVersion = model.getVersionId()
  applyingSelection = true
  editor.setSelection(range)
  applyingSelection = false
  editor.revealRangeInCenterIfOutsideViewport(range)
  editor.focus()
  pendingDecorations = editor.createDecorationsCollection([
    { range, options: { className: 'qn-pending-sql' } },
  ])
}

const KEYWORDS = [
  'SELECT', 'FROM', 'WHERE', 'INSERT INTO', 'UPDATE', 'DELETE FROM', 'CREATE TABLE', 'ALTER TABLE', 'DROP TABLE',
  'CREATE DATABASE', 'DROP DATABASE', 'CREATE INDEX', 'SHOW TABLES', 'SHOW CREATE TABLE', 'SHOW DATABASES',
  'DESCRIBE', 'ORDER BY', 'GROUP BY', 'HAVING', 'LIMIT', 'OFFSET', 'JOIN', 'LEFT JOIN', 'INNER JOIN', 'ON',
  'AS', 'AND', 'OR', 'NOT', 'NULL', 'IS NULL', 'IS NOT NULL', 'IN', 'BETWEEN', 'LIKE', 'COUNT(*)', 'DISTINCT',
  'UNION ALL', 'EXISTS', 'CASE WHEN', 'THEN', 'ELSE', 'END', 'ASC', 'DESC', 'SET', 'VALUES', 'EXPLAIN', 'USE',
  'WITH RECURSIVE', 'PRIMARY KEY', 'AUTO_INCREMENT', 'DEFAULT', 'COMMENT', 'ENGINE=InnoDB', 'CHARSET=utf8mb4',
  'VARCHAR(255)', 'BIGINT', 'DATETIME', 'CURRENT_TIMESTAMP', 'JSON', 'TEXT', 'IFNULL(', 'NOW()', 'TRUNCATE TABLE',
]

function registerThemes(m: Monaco) {
  m.editor.defineTheme('querynest-light', {
    base: 'vs',
    inherit: true,
    rules: [
      { token: 'keyword', foreground: '1f5bd6', fontStyle: 'bold' },
      { token: 'string', foreground: '0a7a4b' },
      { token: 'string.sql', foreground: '0a7a4b' },
      { token: 'number', foreground: 'b45309' },
      { token: 'comment', foreground: '8590a2', fontStyle: 'italic' },
      { token: 'operator', foreground: '57606d' },
      { token: 'predefined', foreground: '7c3aed' },
      { token: 'identifier', foreground: '1c2128' },
    ],
    colors: {
      'editor.background': '#ffffff',
      'editor.lineHighlightBackground': '#f4f7fc',
      'editorLineNumber.foreground': '#a0a8b5',
      'editorLineNumber.activeForeground': '#2f6feb',
      'editor.selectionBackground': '#cfe0fc',
      'editor.inactiveSelectionBackground': '#e3ecfc',
      'editorCursor.foreground': '#2f6feb',
      'editorIndentGuide.background1': '#edf0f4',
      'editorGutter.background': '#ffffff',
      'editorSuggestWidget.background': '#ffffff',
      'editorSuggestWidget.border': '#e2e6ec',
    },
  })
  m.editor.defineTheme('querynest-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      { token: 'keyword', foreground: '7aa2ff', fontStyle: 'bold' },
      { token: 'string', foreground: '6fcf97' },
      { token: 'string.sql', foreground: '6fcf97' },
      { token: 'number', foreground: 'f0a63a' },
      { token: 'comment', foreground: '6c7686', fontStyle: 'italic' },
      { token: 'operator', foreground: 'a3acba' },
      { token: 'predefined', foreground: 'c39bff' },
      { token: 'identifier', foreground: 'e7eaf0' },
    ],
    colors: {
      'editor.background': '#171a20',
      'editor.lineHighlightBackground': '#1e232c',
      'editorLineNumber.foreground': '#4f5868',
      'editorLineNumber.activeForeground': '#7aa2ff',
      'editor.selectionBackground': '#2a3d63',
      'editor.inactiveSelectionBackground': '#233250',
      'editorCursor.foreground': '#7aa2ff',
      'editorIndentGuide.background1': '#242a34',
      'editorGutter.background': '#171a20',
      'editorSuggestWidget.background': '#1e222a',
      'editorSuggestWidget.border': '#2a303b',
    },
  })
}

function registerCompletions(m: Monaco) {
  if (completionProviderReady) return
  completionProviderReady = true
  m.languages.registerCompletionItemProvider('sql', {
    triggerCharacters: ['.', '`'],
    provideCompletionItems(model, position) {
      const word = model.getWordUntilPosition(position)
      const range = {
        startLineNumber: position.lineNumber,
        endLineNumber: position.lineNumber,
        startColumn: word.startColumn,
        endColumn: word.endColumn,
      }
      const suggestions: import('monaco-editor').languages.CompletionItem[] = KEYWORDS.map((kw) => ({
        label: kw,
        kind: /\(/.test(kw) ? m.languages.CompletionItemKind.Function : m.languages.CompletionItemKind.Keyword,
        insertText: kw,
        range,
      }))
      const ctx = modelSuggestCtx.get(model)
      if (ctx) {
        matchTableNames(ctx.tables(), word.word).forEach((t, i) => {
          suggestions.push({
            label: t.name,
            kind: m.languages.CompletionItemKind.Struct,
            insertText: t.name,
            detail: t.type === 'VIEW' ? '视图' : '表',
            sortText: `0${String(i).padStart(2, '0')}${t.name}`,
            range,
          })
        })
      }
      return { suggestions }
    },
  })
}

onMounted(async () => {
  ;(self as unknown as { MonacoEnvironment?: unknown }).MonacoEnvironment = {
    getWorker: () => new EditorWorker(),
  }
  const m = await import('monaco-editor')
  if (disposed || !el.value) return
  monaco = m
  registerThemes(m)
  registerCompletions(m)
  editor = m.editor.create(el.value, {
    value: props.modelValue,
    language: 'sql',
    theme: props.theme === 'dark' ? 'querynest-dark' : 'querynest-light',
    automaticLayout: true,
    fontSize: 13,
    lineHeight: 21,
    fontFamily: "'JetBrains Mono', 'SF Mono', Menlo, Consolas, monospace",
    minimap: { enabled: false },
    scrollBeyondLastLine: false,
    smoothScrolling: false,
    padding: { top: 8, bottom: 8 },
    lineNumbersMinChars: 3,
    glyphMargin: false,
    folding: false,
    renderLineHighlight: 'line',
    tabSize: 2,
    wordWrap: 'on',
    scrollbar: { verticalScrollbarSize: 10, horizontalScrollbarSize: 10, useShadows: false },
    overviewRulerLanes: 0,
    hideCursorInOverviewRuler: true,
    fixedOverflowWidgets: true,
    quickSuggestions: { other: true, comments: false, strings: false },
    quickSuggestionsDelay: 60,
    suggestOnTriggerCharacters: true,
    suggest: { showKeywords: true, showSnippets: false },
  })
  const model = editor.getModel()
  if (model) modelSuggestCtx.set(model, { tables: () => props.tables || [] })
  editor.onDidChangeModelContent(() => {
    if (!editor) return
    clearPending()
    const v = editor.getValue()
    if (v !== props.modelValue) emit('update:modelValue', v)
  })
  editor.onDidChangeCursorSelection(() => {
    if (applyingSelection || !pendingRange || !editor) return
    const sel = editor.getSelection()
    if (!sel || !sameRange(sel, pendingRange)) clearPending()
  })
  editor.addCommand(m.KeyMod.CtrlCmd | m.KeyCode.Enter, () => emit('run'))
  editor.addCommand(m.KeyMod.CtrlCmd | m.KeyMod.Shift | m.KeyCode.Enter, () => emit('run-selection'))
  editor.addCommand(m.KeyMod.CtrlCmd | m.KeyCode.KeyS, () => emit('save'))
  ready.value = true
  editor.focus()
})

watch(
  () => props.modelValue,
  (v) => {
    if (editor && editor.getValue() !== v) {
      editor.setValue(v)
    }
  },
)

watch(
  () => props.theme,
  (t) => {
    monaco?.editor.setTheme(t === 'dark' ? 'querynest-dark' : 'querynest-light')
  },
)

onBeforeUnmount(() => {
  disposed = true
  clearPending()
  editor?.dispose()
  editor = null
})

function getSelection(): string {
  if (!editor) return ''
  const sel = editor.getSelection()
  if (!sel || sel.isEmpty()) return ''
  return editor.getModel()?.getValueInRange(sel) || ''
}

function focus() {
  editor?.focus()
}

defineExpose({ getSelection, focus, smartExecute })
</script>

<style scoped>
.monaco-wrap {
  position: relative;
  width: 100%;
  height: 100%;
  min-height: 0;
}
.monaco-host {
  position: absolute;
  inset: 0;
}
.editor-loading {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-2);
  font-size: 12.5px;
  background: var(--panel);
}
.spinner {
  width: 14px;
  height: 14px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>

<style>
/* 智能执行第一次按下时对「待执行 SQL」的背景高亮（装饰节点由 Monaco 动态创建，需全局样式） */
.monaco-editor .qn-pending-sql {
  background: rgba(47, 111, 235, 0.16);
  border-radius: 2px;
  box-shadow: 0 0 0 1px rgba(47, 111, 235, 0.26);
}
html.dark .monaco-editor .qn-pending-sql {
  background: rgba(122, 167, 255, 0.22);
  box-shadow: 0 0 0 1px rgba(122, 167, 255, 0.38);
}
</style>
