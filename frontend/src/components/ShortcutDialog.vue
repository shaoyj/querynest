<template>
  <el-dialog
    v-model="shortcutDialogVisible"
    title="快捷键"
    width="560px"
    append-to-body
    :close-on-click-modal="false"
    @open="onOpen"
    @closed="stopRecord"
  >
    <div class="sc-dialog">
      <p class="sc-tip">
        点击右侧按键区域后按下新的组合键（需包含 Ctrl/⌘ 或 Alt，F1–F12 可单独使用）；录制中按 Esc 取消，保存后立即生效。
      </p>
      <div class="sc-list">
        <div v-for="a in SHORTCUT_ACTIONS" :key="a.id" class="sc-row" :class="{ recording: recordingId === a.id }">
          <div class="sc-txt">
            <b>{{ a.label }}</b>
            <small>{{ a.desc }}</small>
          </div>
          <button
            type="button"
            class="sc-key"
            :class="{ recording: recordingId === a.id, empty: !draft[a.id] }"
            :title="recordingId === a.id ? '按下新的组合键，Esc 取消' : '点击重新录制'"
            @click="startRecord(a.id)"
          >
            {{ recordingId === a.id ? '请按下组合键…' : formatCombo(draft[a.id]) }}
          </button>
          <button type="button" class="icon-btn sc-reset" title="恢复默认快捷键" @click="resetOne(a.id)">
            <el-icon><RefreshLeft /></el-icon>
          </button>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="sc-footer">
        <button type="button" class="btn ghost sm" @click="resetAll">全部恢复默认</button>
        <span class="spacer"></span>
        <button type="button" class="btn sm" @click="shortcutDialogVisible = false">取消</button>
        <button type="button" class="btn primary sm" @click="save">保存并生效</button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue'
import { RefreshLeft } from '@element-plus/icons-vue'
import {
  SHORTCUT_ACTIONS, comboFromEvent, defaultShortcuts, formatCombo, isValidCombo, normalizeCombo,
  saveShortcuts, shortcutConflict, shortcutDialogVisible, shortcuts,
  type ShortcutActionId,
} from '@/utils/shortcuts'

const draft = reactive<Record<ShortcutActionId, string>>({ ...shortcuts.value })
const recordingId = ref<ShortcutActionId | null>(null)

function onOpen() {
  Object.assign(draft, shortcuts.value)
  stopRecord()
}

function startRecord(id: ShortcutActionId) {
  if (recordingId.value === id) return
  stopRecord()
  recordingId.value = id
  window.addEventListener('keydown', onRecordKey, true)
}

function stopRecord() {
  recordingId.value = null
  window.removeEventListener('keydown', onRecordKey, true)
}

function onRecordKey(e: KeyboardEvent) {
  if (!recordingId.value) return
  e.preventDefault()
  e.stopPropagation()
  if (e.key === 'Escape') {
    stopRecord()
    return
  }
  if (e.repeat) return
  const combo = comboFromEvent(e)
  if (!combo) return
  if (!isValidCombo(combo)) {
    ElMessage.warning('快捷键需包含 Ctrl/⌘ 或 Alt（F1–F12 功能键可单独使用）')
    return
  }
  const conflict = shortcutConflict(draft, recordingId.value, combo)
  if (conflict) {
    ElMessage.warning(`该快捷键已被「${conflict.label}」使用，请换一个组合键`)
    return
  }
  draft[recordingId.value] = normalizeCombo(combo)
  stopRecord()
}

function resetOne(id: ShortcutActionId) {
  stopRecord()
  draft[id] = defaultShortcuts()[id]
}

function resetAll() {
  stopRecord()
  Object.assign(draft, defaultShortcuts())
}

function save() {
  const seen = new Map<string, string>()
  for (const a of SHORTCUT_ACTIONS) {
    const combo = draft[a.id]
    if (!combo) continue
    if (!isValidCombo(combo)) {
      ElMessage.warning(`「${a.label}」的快捷键无效，请重新录制`)
      return
    }
    const norm = normalizeCombo(combo)
    if (seen.has(norm)) {
      ElMessage.warning(`「${a.label}」与「${seen.get(norm)}」的快捷键冲突`)
      return
    }
    seen.set(norm, a.label)
  }
  saveShortcuts({ ...draft })
  shortcutDialogVisible.value = false
  ElMessage.success('快捷键已保存并生效')
}

onBeforeUnmount(stopRecord)
</script>

<style scoped>
.sc-dialog {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.sc-tip {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-3);
}
.sc-list {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border);
  border-radius: 10px;
  overflow: hidden;
}
.sc-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  transition: background 0.14s;
}
.sc-row + .sc-row {
  border-top: 1px solid var(--border);
}
.sc-row.recording {
  background: var(--accent-soft);
}
.sc-txt {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sc-txt b {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}
.sc-txt small {
  font-size: 11px;
  line-height: 1.45;
  color: var(--text-3);
}
.sc-key {
  flex: none;
  min-width: 124px;
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--border-strong);
  border-radius: 7px;
  background: var(--panel-2);
  color: var(--text);
  font-family: var(--font-mono);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  transition: border-color 0.14s, box-shadow 0.14s, color 0.14s;
}
.sc-key:hover {
  border-color: var(--accent);
}
.sc-key.empty {
  color: var(--text-3);
  font-family: inherit;
}
.sc-key.recording {
  border-color: var(--accent);
  background: var(--panel);
  color: var(--accent);
  font-family: inherit;
  box-shadow: 0 0 0 3px var(--accent-soft);
}
.sc-reset {
  flex: none;
  color: var(--text-3);
}
.sc-reset:hover {
  color: var(--accent);
}
.sc-footer {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}
.sc-footer .spacer {
  flex: 1;
}
</style>
