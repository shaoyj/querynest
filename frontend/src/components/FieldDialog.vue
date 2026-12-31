<template>
  <el-dialog
    :model-value="modelValue"
    :title="editing ? `编辑字段${original ? ' · ' + original.name : ''}` : '新增字段'"
    width="560px"
    append-to-body
    :close-on-click-modal="false"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
    @open="init"
  >
    <el-form label-width="88px" @submit.prevent>
      <div class="row">
        <el-form-item label="字段名" class="grow" required>
          <el-input v-model="form.name" placeholder="例如 nickname" maxlength="64" spellcheck="false" autofocus />
        </el-form-item>
        <el-form-item label="位置" class="pos" v-if="showPosition">
          <el-select v-model="form.position" style="width: 100%">
            <el-option label="末尾" value="" />
            <el-option label="第一列" value="__first__" />
            <el-option v-for="n in afterCandidates" :key="n" :label="`在 ${n} 之后`" :value="`after:${n}`" />
          </el-select>
        </el-form-item>
      </div>
      <el-form-item label="列类型" required>
        <el-autocomplete
          v-model="form.type"
          :fetch-suggestions="suggestTypes"
          placeholder="例如 varchar(255)、int unsigned、decimal(10,2)"
          style="width: 100%"
          spellcheck="false"
        />
      </el-form-item>
      <div class="row">
        <el-form-item label="允许 NULL" class="narrow">
          <el-switch v-model="form.allowNull" @change="onNullChange" />
        </el-form-item>
        <el-form-item label="自增" class="narrow">
          <el-switch v-model="form.autoIncrement" />
        </el-form-item>
      </div>
      <el-form-item label="默认值">
        <div class="default-box">
          <el-radio-group v-model="form.defaultMode" size="small">
            <el-radio-button value="none">无</el-radio-button>
            <el-radio-button value="null" :disabled="!form.allowNull">NULL</el-radio-button>
            <el-radio-button value="value">自定义</el-radio-button>
            <el-radio-button value="expr">表达式</el-radio-button>
          </el-radio-group>
          <el-input
            v-if="form.defaultMode === 'value'"
            v-model="form.defaultValue"
            placeholder="默认值，例如 0、空字符串或文本"
            class="default-input"
          />
          <el-autocomplete
            v-else-if="form.defaultMode === 'expr'"
            v-model="form.defaultValue"
            :fetch-suggestions="suggestExpr"
            placeholder="例如 CURRENT_TIMESTAMP"
            class="default-input"
          />
        </div>
        <div class="hint">「自定义」按字符串写入默认值；「表达式」仅支持 CURRENT_TIMESTAMP / NOW / UUID 等白名单函数。</div>
      </el-form-item>
      <el-form-item label="备注">
        <el-input v-model="form.comment" placeholder="字段说明（可选）" maxlength="1024" />
      </el-form-item>
      <div v-if="error" class="banner danger">
        <el-icon><CircleClose /></el-icon><span>{{ error }}</span>
      </div>
    </el-form>
    <template #footer>
      <button class="btn" @click="emit('update:modelValue', false)">取消</button>
      <button class="btn primary" @click="submit">{{ editing ? '保存字段' : '添加字段' }}</button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { CircleClose } from '@element-plus/icons-vue'
import type { Column, ColumnDef, DefaultMode } from '@/types'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    editing?: boolean
    original?: Column | null
    existingNames: string[]
    showPosition?: boolean
  }>(),
  { editing: false, original: null, showPosition: true },
)
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submit', def: ColumnDef, originalName?: string): void
}>()

const typeSuggestions = [
  'varchar(255)', 'varchar(64)', 'varchar(32)', 'char(36)', 'text', 'longtext', 'mediumtext',
  'int', 'int unsigned', 'bigint', 'bigint unsigned', 'tinyint', 'tinyint(1)', 'smallint',
  'decimal(10,2)', 'decimal(18,4)', 'double', 'float',
  'datetime', 'datetime(3)', 'timestamp', 'date', 'time', 'year',
  'json', 'blob', 'longblob', 'varbinary(255)', 'enum(\'a\',\'b\')', 'set(\'a\',\'b\')',
]
const exprSuggestions = ['CURRENT_TIMESTAMP', 'CURRENT_TIMESTAMP(3)', 'CURRENT_DATE', 'CURRENT_TIME', 'NOW()', 'UUID()']

const exprRe = /^(CURRENT_TIMESTAMP|CURRENT_DATE|CURRENT_TIME|LOCALTIME|LOCALTIMESTAMP|NOW|UUID)(\(\d?\))?$/i

const form = reactive({
  name: '',
  type: '',
  allowNull: true,
  defaultMode: 'null' as DefaultMode,
  defaultValue: '',
  autoIncrement: false,
  comment: '',
  position: '',
})
const error = ref('')

const afterCandidates = computed(() => props.existingNames.filter((n) => !(props.editing && props.original && n === props.original.name)))

function init() {
  error.value = ''
  const c = props.original
  if (props.editing && c) {
    let mode: DefaultMode = 'none'
    if (c.default === null) mode = c.nullable ? 'null' : 'none'
    else if (exprRe.test(c.default.trim())) mode = 'expr'
    else mode = 'value'
    Object.assign(form, {
      name: c.name,
      type: c.type,
      allowNull: c.nullable,
      defaultMode: mode,
      defaultValue: c.default ?? '',
      autoIncrement: c.autoIncrement,
      comment: c.comment || '',
      position: '',
    })
  } else {
    Object.assign(form, { name: '', type: 'varchar(255)', allowNull: true, defaultMode: 'null', defaultValue: '', autoIncrement: false, comment: '', position: '' })
  }
}

function onNullChange(v: string | number | boolean) {
  if (!v && form.defaultMode === 'null') form.defaultMode = 'none'
  if (v && form.defaultMode === 'none') form.defaultMode = 'null'
}

function suggestTypes(query: string, cb: (items: { value: string }[]) => void) {
  const q = query.trim().toLowerCase()
  const list = q ? typeSuggestions.filter((t) => t.toLowerCase().includes(q)) : typeSuggestions
  cb(list.map((v) => ({ value: v })))
}
function suggestExpr(query: string, cb: (items: { value: string }[]) => void) {
  const q = query.trim().toLowerCase()
  const list = q ? exprSuggestions.filter((t) => t.toLowerCase().includes(q)) : exprSuggestions
  cb(list.map((v) => ({ value: v })))
}

function validate(): string {
  const name = form.name.trim()
  if (!name) return '字段名不能为空'
  if (name !== form.name) return '字段名首尾不能有空白'
  if (/[./\\]/.test(name)) return '字段名不能包含 . / \\ 字符'
  if (name.length > 64) return '字段名不能超过 64 个字符'
  if (props.existingNames.includes(name) && !(props.editing && props.original?.name === name)) return `字段名 ${name} 已存在`
  if (!form.type.trim()) return '列类型不能为空'
  if (!/^[A-Za-z][A-Za-z0-9_(),' \-]*$/.test(form.type.trim())) return '列类型格式无效'
  if ((form.defaultMode === 'value' || form.defaultMode === 'expr') && !form.defaultValue.trim() && form.defaultMode === 'expr') return '请填写默认值表达式'
  return ''
}

function submit() {
  error.value = validate()
  if (error.value) return
  let first = false
  let after = ''
  if (form.position === '__first__') first = true
  else if (form.position.startsWith('after:')) after = form.position.slice(6)
  const def: ColumnDef = {
    name: form.name.trim(),
    type: form.type.trim(),
    notNull: !form.allowNull,
    defaultMode: form.defaultMode,
    defaultValue: form.defaultMode === 'value' || form.defaultMode === 'expr' ? form.defaultValue : '',
    autoIncrement: form.autoIncrement,
    comment: form.comment,
    first,
    after,
  }
  emit('submit', def, props.editing ? props.original?.name : undefined)
  emit('update:modelValue', false)
}
</script>

<style scoped>
.row {
  display: flex;
  gap: 10px;
}
.row .grow {
  flex: 1;
  min-width: 0;
}
.row .pos {
  width: 190px;
  flex: none;
}
.row .narrow {
  flex: 1;
}
:deep(.el-form-item) {
  margin-bottom: 14px;
}
.default-box {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
}
.default-input {
  width: 100%;
}
.hint {
  font-size: 11.5px;
  color: var(--text-3);
  line-height: 1.5;
  margin-top: 4px;
}
</style>
