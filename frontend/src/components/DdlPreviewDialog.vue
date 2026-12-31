<template>
  <el-dialog v-model="visible" :title="dlg.title" width="760px" append-to-body :close-on-click-modal="false" @closed="onClosed">
    <div class="ddl-body">
      <div class="banner warning">
        <el-icon><Warning /></el-icon>
        <span>请确认以下 SQL 无误。<template v-if="hasDanger">包含删除或破坏性操作，执行后可能无法恢复。</template></span>
      </div>
      <pre class="sql-preview"><code>{{ sqlText }}</code></pre>
      <div v-if="error" class="banner danger">
        <el-icon><CircleClose /></el-icon>
        <span class="err-text">{{ error }}</span>
      </div>
    </div>
    <template #footer>
      <button class="btn" :disabled="running" @click="visible = false">取消</button>
      <button class="btn primary" :disabled="running" @click="confirm">
        {{ running ? '执行中…' : dlg.confirmText }}
      </button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Warning, CircleClose } from '@element-plus/icons-vue'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'

const dlg = computed(() => store.state.ddlDialog)
const visible = computed({
  get: () => store.state.ddlDialog.visible,
  set: (v: boolean) => (store.state.ddlDialog.visible = v),
})
const sqlText = computed(() => dlg.value.sql.join(';\n\n') + ';')
const hasDanger = computed(() => dlg.value.sql.some((s) => /\b(DROP|TRUNCATE|DELETE)\b/i.test(s)))
const running = ref(false)
const error = ref('')

async function confirm() {
  if (!dlg.value.onConfirm) return
  running.value = true
  error.value = ''
  try {
    await dlg.value.onConfirm()
    store.closeDdlPreview()
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    running.value = false
  }
}

function onClosed() {
  error.value = ''
  running.value = false
}
</script>

<style scoped>
.ddl-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.sql-preview {
  margin: 0;
  padding: 12px 14px;
  max-height: 46vh;
  overflow: auto;
  border-radius: var(--radius);
  background: var(--panel-3);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--text);
  white-space: pre-wrap;
  word-break: break-word;
}
.err-text {
  white-space: pre-wrap;
  word-break: break-word;
}
</style>
