import { ref } from 'vue'
import { getPref, setPref } from '@/utils/prefs'

// 可自定义的全局快捷键：保存在界面偏好 querynest.shortcuts（JSON），保存后立即生效。
export type ShortcutActionId = 'new-query' | 'smart-run' | 'quick-sql' | 'toggle-theme' | 'close-tab'

export interface ShortcutAction {
  id: ShortcutActionId
  label: string
  desc: string
}

export const SHORTCUT_ACTIONS: ShortcutAction[] = [
  { id: 'new-query', label: '新建查询', desc: '新建 SQL 查询标签页；当前为 Redis 数据源时打开 Redis 控制台' },
  { id: 'smart-run', label: '智能执行光标处 SQL', desc: '第一次按下选中并高亮光标附近最近一条完整 SQL，再按一次执行' },
  { id: 'quick-sql', label: '打开常用语句', desc: '打开当前数据源的常用语句面板' },
  { id: 'toggle-theme', label: '切换浅色 / 深色主题', desc: '在浅色与深色主题之间切换' },
  { id: 'close-tab', label: '关闭当前标签页', desc: '关闭当前正在查看的标签页' },
]

export const SHORTCUT_PREF = 'querynest.shortcuts'
const DEFAULTS: Record<ShortcutActionId, string> = {
  'new-query': 'Mod+Alt+N',
  'smart-run': 'Mod+Alt+Enter',
  'quick-sql': 'Mod+Alt+Q',
  'toggle-theme': 'Mod+Alt+T',
  'close-tab': 'Mod+Alt+W',
}

export const shortcutDialogVisible = ref(false)
export function openShortcutDialog() {
  shortcutDialogVisible.value = true
}

export function defaultShortcuts(): Record<ShortcutActionId, string> {
  return { ...DEFAULTS }
}

export const shortcuts = ref<Record<ShortcutActionId, string>>(defaultShortcuts())

export function loadShortcuts() {
  const merged = defaultShortcuts()
  const raw = getPref(SHORTCUT_PREF)
  if (raw) {
    try {
      const parsed = JSON.parse(raw) as Record<string, unknown>
      for (const a of SHORTCUT_ACTIONS) {
        const v = parsed[a.id]
        if (v === '') merged[a.id] = ''
        else if (typeof v === 'string' && isValidCombo(v)) merged[a.id] = normalizeCombo(v)
      }
    } catch {
      /* 非法 JSON 时回退默认快捷键 */
    }
  }
  shortcuts.value = merged
}

export function saveShortcuts(map: Record<ShortcutActionId, string>) {
  const next = defaultShortcuts()
  for (const a of SHORTCUT_ACTIONS) next[a.id] = map[a.id] ? normalizeCombo(map[a.id]) : ''
  shortcuts.value = next
  setPref(SHORTCUT_PREF, JSON.stringify(next))
}

// 规范形式：修饰键按 Mod、Alt、Shift 顺序，主键单字符大写（Mod 在 macOS 表示 ⌘，其余平台表示 Ctrl）。
export function normalizeCombo(combo: string): string {
  const tokens = combo.split('+').map((t) => t.trim()).filter(Boolean)
  const key = tokens.pop() || ''
  const mods = new Set(tokens.map((t) => t.toLowerCase()))
  const out: string[] = []
  if (mods.has('mod') || mods.has('ctrl') || mods.has('cmd') || mods.has('meta')) out.push('Mod')
  if (mods.has('alt') || mods.has('option')) out.push('Alt')
  if (mods.has('shift')) out.push('Shift')
  out.push(key.length === 1 ? key.toUpperCase() : key)
  return out.join('+')
}

export function isValidCombo(combo: string): boolean {
  const parts = normalizeCombo(combo).split('+')
  const key = parts.pop() || ''
  if (!key || key === 'Escape') return false
  if (!parts.length && !/^F([1-9]|1[0-2])$/.test(key)) return false
  return parts.every((m) => m === 'Mod' || m === 'Alt' || m === 'Shift')
}

// 从键盘事件生成规范组合键；仅按下修饰键或无法识别的按键返回 null。
export function comboFromEvent(e: KeyboardEvent): string | null {
  const code = e.code
  let key = ''
  if (/^Key[A-Z]$/.test(code)) key = code.slice(3)
  else if (/^Digit[0-9]$/.test(code)) key = code.slice(5)
  else if (/^F([1-9]|1[0-2])$/.test(code)) key = code
  else if (['Enter', 'Space', 'Tab', 'Backspace', 'Delete', 'Escape', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
    key = e.key
  } else if (['Shift', 'Control', 'Alt', 'Meta', 'CapsLock'].includes(e.key)) {
    return null
  } else if (e.key.length === 1) {
    key = e.key.toUpperCase()
  } else {
    return null
  }
  const parts: string[] = []
  if (e.ctrlKey || e.metaKey) parts.push('Mod')
  if (e.altKey) parts.push('Alt')
  if (e.shiftKey) parts.push('Shift')
  parts.push(key)
  return parts.join('+')
}

export function comboMatches(e: KeyboardEvent, combo: string): boolean {
  if (!combo) return false
  const pressed = comboFromEvent(e)
  return !!pressed && pressed === combo
}

export function matchShortcut(e: KeyboardEvent): ShortcutActionId | null {
  for (const a of SHORTCUT_ACTIONS) {
    const combo = shortcuts.value[a.id]
    if (combo && comboMatches(e, combo)) return a.id
  }
  return null
}

export function shortcutConflict(
  map: Record<ShortcutActionId, string>,
  actionId: ShortcutActionId,
  combo: string,
): ShortcutAction | null {
  const target = normalizeCombo(combo)
  return (
    SHORTCUT_ACTIONS.find((a) => a.id !== actionId && !!map[a.id] && normalizeCombo(map[a.id]) === target) || null
  )
}

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/.test(navigator.userAgent)

export function formatCombo(combo: string): string {
  if (!combo) return '未设置'
  const parts = combo.split('+')
  const key = parts.pop() || ''
  if (isMac) {
    const symbols: Record<string, string> = { Mod: '⌘', Alt: '⌥', Shift: '⇧' }
    return parts.map((p) => symbols[p] || p).join('') + key
  }
  return [...parts, key].join('+')
}
