<template>
  <el-dialog
    :model-value="modelValue"
    title="新建索引"
    width="600px"
    append-to-body
    :close-on-click-modal="false"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
    @open="init"
  >
    <el-form label-width="88px" @submit.prevent>
      <el-form-item label="索引类型">
        <el-radio-group v-model="form.kind" size="small">
          <el-radio-button value="index">普通索引</el-radio-button>
          <el-radio-button value="unique">唯一索引</el-radio-button>
          <el-radio-button value="primary">主键</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item label="索引名" required>
        <el-input
          v-model="form.name"
          :disabled="form.kind === 'primary'"
          :placeholder="form.kind === 'primary' ? 'PRIMARY' : '例如 idx_name_age'"
          maxlength="64"
          spellcheck="false"
        />
      </el-form-item>
      <el-form-item label="索引列" required>
        <div class="col-list">
          <div v-for="(c, i) in form.columns" :key="i" class="col-row">
            <el-select v-model="c.name" placeholder="选择列" filterable style="flex: 1; min-width: 0">
              <el-option v-for="col in columns" :key="col.name" :label="`${col.name}（${col.type}）`" :value="col.name" />
            </el-select>
            <el-input v-model="c.length" placeholder="前缀长度" class="len" />
            <label class="desc-check"><input v-model="c.desc" type="checkbox" />降序</label>
            <button class="icon-btn" title="移除该列" :disabled="form.columns.length <= 1" @click="form.columns.splice(i, 1)">
              <el-icon><Delete /></el-icon>
            </button>
          </div>
          <button class="btn sm" @click="form.columns.push({ name: '', length: '', desc: false })">
            <el-icon><Plus /></el-icon>添加列
          </button>
        </div>
        <div class="hint">前缀长度仅对字符串类型有效（可留空）；索引名与列顺序决定查询效率。</div>
      </el-form-item>
      <div v-if="error" class="banner danger"><el-icon><CircleClose /></el-icon><span>{{ error }}</span></div>
    </el-form>
    <template #footer>
      <button class="btn" @click="emit('update:modelValue', false)">取消</button>
      <button class="btn primary" @click="submit">添加索引</button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { CircleClose, Delete, Plus } from '@element-plus/icons-vue'
import type { Column, IndexDef } from '@/types'

const props = defineProps<{
  modelValue: boolean
  columns: Column[]
  existingIndexes: string[]
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submit', def: IndexDef): void
}>()

const form = reactive({
  kind: 'index' as 'index' | 'unique' | 'primary',
  name: '',
  columns: [{ name: '', length: '', desc: false }],
})
const error = ref('')

function init() {
  form.kind = 'index'
  form.name = ''
  form.columns = [{ name: props.columns[0]?.name || '', length: '', desc: false }]
  error.value = ''
}

function submit() {
  error.value = ''
  const name = form.kind === 'primary' ? 'PRIMARY' : form.name.trim()
  if (!name) {
    error.value = '请输入索引名'
    return
  }
  if (name.length > 64 || /[./\\]/.test(name)) {
    error.value = '索引名格式无效'
    return
  }
  if (props.existingIndexes.some((n) => n.toLowerCase() === name.toLowerCase())) {
    error.value = `索引 ${name} 已存在`
    return
  }
  const cols: { name: string; length?: number; desc?: boolean }[] = []
  const seen = new Set<string>()
  for (const c of form.columns) {
    if (!c.name) {
      error.value = '请为每个索引列选择字段'
      return
    }
    if (seen.has(c.name)) {
      error.value = `索引列 ${c.name} 重复`
      return
    }
    seen.add(c.name)
    const item: { name: string; length?: number; desc?: boolean } = { name: c.name }
    if (c.length.trim()) {
      const n = Number(c.length.trim())
      if (!Number.isInteger(n) || n <= 0) {
        error.value = `列 ${c.name} 的前缀长度必须为正整数`
        return
      }
      item.length = n
    }
    if (c.desc) item.desc = true
    cols.push(item)
  }
  emit('submit', { name, primary: form.kind === 'primary', unique: form.kind === 'unique', columns: cols })
  emit('update:modelValue', false)
}
</script>

<style scoped>
:deep(.el-form-item) {
  margin-bottom: 14px;
}
.col-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
}
.col-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.len {
  width: 86px;
  flex: none;
}
.desc-check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--text-2);
  white-space: nowrap;
  flex: none;
}
.desc-check input {
  accent-color: var(--accent);
}
.hint {
  font-size: 11.5px;
  color: var(--text-3);
  line-height: 1.5;
  margin-top: 4px;
}
</style>
