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

const props = defineProps<{ modelValue: string; theme: 'light' | 'dark' }>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'run'): void
  (e: 'run-selection'): void
}>()

type Monaco = typeof import('monaco-editor')
type Editor = import('monaco-editor').editor.IStandaloneCodeEditor

const el = ref<HTMLElement>()
const ready = ref(false)
let monaco: Monaco | null = null
let editor: Editor | null = null
let disposed = false
let providerRegistered = false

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
  if (providerRegistered) return
  providerRegistered = true
  m.languages.registerCompletionItemProvider('sql', {
    triggerCharacters: [' ', '.'],
    provideCompletionItems(model, position) {
      const word = model.getWordUntilPosition(position)
      const range = {
        startLineNumber: position.lineNumber,
        endLineNumber: position.lineNumber,
        startColumn: word.startColumn,
        endColumn: word.endColumn,
      }
      const suggestions = KEYWORDS.map((kw) => ({
        label: kw,
        kind: /\(/.test(kw) ? m.languages.CompletionItemKind.Function : m.languages.CompletionItemKind.Keyword,
        insertText: kw,
        range,
      }))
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
    suggest: { showKeywords: true, showSnippets: false },
  })
  editor.onDidChangeModelContent(() => {
    if (!editor) return
    const v = editor.getValue()
    if (v !== props.modelValue) emit('update:modelValue', v)
  })
  editor.addCommand(m.KeyMod.CtrlCmd | m.KeyCode.Enter, () => emit('run'))
  editor.addCommand(m.KeyMod.CtrlCmd | m.KeyMod.Shift | m.KeyCode.Enter, () => emit('run-selection'))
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

defineExpose({ getSelection, focus })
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
