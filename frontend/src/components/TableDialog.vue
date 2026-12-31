<template>
  <el-dialog v-model="visible" title="新建数据表" width="860px" append-to-body :close-on-click-modal="false" @closed="reset">
    <div class="table-dialog">
      <div class="banner accent">
        <el-icon><InfoFilled /></el-icon>
        <span>在数据库 <b>{{ dlg.db }}</b> 中创建新表。提交前会先展示完整的 CREATE TABLE SQL 供确认。</span>
      </div>
      <div class="row">
        <div class="field grow">
          <label>表名 <span class="req">*</span></label>
          <el-input v-model="form.name" placeholder="例如 users" maxlength="64" spellcheck="false" />
        </div>
        <div class="field grow">
          <label>表备注</label>
          <el-input v-model="form.comment" placeholder="可选" maxlength="1024" />
        </div>
      </div>

      <div class="section">
        <div class="section-head">
          <span class="section-title">字段 <span class="count">{{ form.columns.length }}</span></span>
          <span class="spacer"></span>
          <button class="btn sm" @click="addField"><el-icon><Plus /></el-icon>添加字段</button>
        </div>
        <div class="mini-table">
          <div class="mt-head">
            <span class="c-name">字段名</span>
            <span class="c-type">类型</span>
            <span class="c-flag">NULL</span>
            <span class="c-flag">自增</span>
            <span class="c-def">默认值</span>
            <span class="c-comment">备注</span>
            <span class="c-op"></span>
          </div>
          <div v-for="(c, i) in form.columns" :key="i" class="mt-row">
            <span class="c-name mono ellipsis" :title="c.name">{{ c.name }}</span>
            <span class="c-type mono ellipsis" :title="c.type">{{ c.type }}</span>
            <span class="c-flag">{{ c.notNull ? 'NO' : 'YES' }}</span>
            <span class="c-flag">{{ c.autoIncrement ? '是' : '' }}</span>
            <span class="c-def mono ellipsis" :title="defaultLabel(c)">{{ defaultLabel(c) }}</span>
            <span class="c-comment ellipsis" :title="c.comment">{{ c.comment }}</span>
            <span class="c-op">
              <button class="icon-btn sm" title="编辑字段" @click="editField(i)"><el-icon><Edit /></el-icon></button>
              <button class="icon-btn sm" title="删除字段" @click="removeField(i)"><el-icon><Delete /></el-icon></button>
            </span>
          </div>
          <div v-if="!form.columns.length" class="mt-empty">还没有字段，点击「添加字段」开始定义表结构</div>
        </div>
      </div>

      <div class="section">
        <div class="section-head">
          <span class="section-title">索引 <span class="count">{{ form.indexes.length }}</span></span>
          <span class="spacer"></span>
          <button class="btn sm" :disabled="!form.columns.length" @click="indexDialog = true">
            <el-icon><Plus /></el-icon>添加索引
          </button>
        </div>
        <div class="mini-table">
          <div class="mt-head idx">
            <span class="c-name">索引名</span>
            <span class="c-kind">类型</span>
            <span class="c-cols">列</span>
            <span class="c-op"></span>
          </div>
          <div v-for="(ix, i) in form.indexes" :key="i" class="mt-row idx">
            <span class="c-name mono ellipsis">{{ ix.name }}</span>
            <span class="c-kind">{{ ix.primary ? '主键' : ix.unique ? '唯一' : '普通' }}</span>
            <span class="c-cols mono ellipsis">{{ ix.columns.map((c) => c.name + (c.length ? `(${c.length})` : '') + (c.desc ? ' DESC' : '')).join(', ') }}</span>
            <span class="c-op">
              <button class="icon-btn sm" title="删除索引" @click="form.indexes.splice(i, 1)"><el-icon><Delete /></el-icon></button>
            </span>
          </div>
          <div v-if="!form.indexes.length" class="mt-empty">未定义索引（可稍后在表结构中添加）</div>
        </div>
      </div>

      <div v-if="error" class="banner danger"><el-icon><CircleClose /></el-icon><span>{{ error }}</span></div>
    </div>

    <template #footer>
      <button class="btn" @click="visible = false">取消</button>
      <button class="btn primary" :disabled="submitting" @click="submit">
        {{ submitting ? '生成中…' : '预览并创建' }}
      </button>
    </template>

    <FieldDialog
      v-model="fieldDialog"
      :editing="fieldEditIndex >= 0"
      :original="fieldEditIndex >= 0 ? defToColumn(form.columns[fieldEditIndex]) : null"
      :existing-names="form.columns.map((c) => c.name)"
      :show-position="false"
      @submit="onFieldSubmit"
    />
    <IndexDialog
      v-model="indexDialog"
      :columns="form.columns.map(defToColumn)"
      :existing-indexes="form.indexes.map((i) => i.name)"
      @submit="onIndexSubmit"
    />
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { CircleClose, Delete, Edit, InfoFilled, Plus } from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import type { Column, ColumnDef, IndexDef } from '@/types'
import FieldDialog from './FieldDialog.vue'
import IndexDialog from './IndexDialog.vue'

const dlg = computed(() => store.state.tableDialog)
const visible = computed({
  get: () => store.state.tableDialog.visible,
  set: (v: boolean) => (store.state.tableDialog.visible = v),
})

const form = reactive({ name: '', comment: '', columns: [] as ColumnDef[], indexes: [] as IndexDef[] })
const fieldDialog = ref(false)
const fieldEditIndex = ref(-1)
const indexDialog = ref(false)
const error = ref('')
const submitting = ref(false)

function blankColumn(): ColumnDef {
  return { name: 'id', type: 'int', notNull: true, defaultMode: 'none', defaultValue: '', autoIncrement: true, comment: '' }
}

function reset() {
  form.name = ''
  form.comment = ''
  form.columns = [blankColumn()]
  form.indexes = [{ name: 'PRIMARY', primary: true, columns: [{ name: 'id' }] }]
  error.value = ''
  fieldEditIndex.value = -1
}

watch(
  () => store.state.tableDialog.visible,
  (v) => {
    if (v) reset()
  },
)

function defaultLabel(c: ColumnDef): string {
  if (c.defaultMode === 'none') return '—'
  if (c.defaultMode === 'null') return 'NULL'
  if (c.defaultMode === 'expr') return c.defaultValue || ''
  return `'${c.defaultValue || ''}'`
}

function defToColumn(d: ColumnDef): Column {
  return {
    position: 0,
    name: d.name,
    type: d.type,
    dataType: '',
    nullable: !d.notNull,
    default: d.defaultMode === 'value' || d.defaultMode === 'expr' ? d.defaultValue || '' : null,
    extra: '',
    key: '',
    comment: d.comment || '',
    autoIncrement: !!d.autoIncrement,
    generated: false,
  }
}

function addField() {
  fieldEditIndex.value = -1
  fieldDialog.value = true
}
function editField(i: number) {
  fieldEditIndex.value = i
  fieldDialog.value = true
}
function onFieldSubmit(def: ColumnDef, originalName?: string) {
  if (originalName !== undefined && fieldEditIndex.value >= 0) {
    const old = form.columns[fieldEditIndex.value]
    form.columns.splice(fieldEditIndex.value, 1, def)
    if (old && old.name !== def.name) {
      for (const ix of form.indexes) {
        for (const c of ix.columns) if (c.name === old.name) c.name = def.name
      }
    }
    return
  }
  // 新增：若与已有索引主键重名等由索引逻辑处理
  form.columns.push(def)
}

function removeField(i: number) {
  const name = form.columns[i].name
  form.columns.splice(i, 1)
  for (const ix of form.indexes) {
    ix.columns = ix.columns.filter((c) => c.name !== name)
  }
  form.indexes = form.indexes.filter((ix) => ix.columns.length > 0)
}

function onIndexSubmit(def: IndexDef) {
  if (def.primary) {
    const exists = form.indexes.some((i) => i.primary)
    if (exists) {
      ElMessage.warning('主键已定义，请先删除现有主键')
      return
    }
  }
  form.indexes.push(def)
}

function validate(): string {
  const name = form.name.trim()
  if (!name) return '请输入表名'
  if (/[./\\]/.test(name) || name.length > 64) return '表名格式无效（不能包含 . / \\，长度不超过 64）'
  if (!form.columns.length) return '至少需要定义一个字段'
  const seen = new Set<string>()
  for (const c of form.columns) {
    const k = c.name.toLowerCase()
    if (seen.has(k)) return `字段名重复：${c.name}`
    seen.add(k)
  }
  for (const ix of form.indexes) {
    for (const c of ix.columns) {
      if (!form.columns.some((fc) => fc.name === c.name)) return `索引 ${ix.name} 引用了不存在的字段 ${c.name}`
    }
  }
  return ''
}

async function submit() {
  error.value = validate()
  if (error.value) return
  const connId = store.state.activeConnId
  const db = dlg.value.db
  const req = {
    name: form.name.trim(),
    comment: form.comment,
    columns: form.columns.map((c) => ({
      ...c,
      first: false,
      after: '',
      defaultValue: c.defaultMode === 'value' || c.defaultMode === 'expr' ? c.defaultValue || '' : '',
    })),
    indexes: form.indexes,
  }
  submitting.value = true
  error.value = ''
  try {
    const preview = await api.createTable(connId, db, req, true)
    store.openDdlPreview(`创建数据表 · ${db}.${req.name}`, preview.sql, async () => {
      await api.createTable(connId, db, req, false)
      await store.refreshObjects(db, connId)
      visible.value = false
      store.openStructureTab(connId, db, req.name)
      ElMessage.success(`数据表 ${req.name} 已创建`)
    }, '创建表')
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.table-dialog {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.row {
  display: flex;
  gap: 10px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.field.grow {
  flex: 1;
  min-width: 0;
}
.field label {
  font-size: 12px;
  color: var(--text-2);
}
.req {
  color: var(--danger);
}
.section {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}
.section-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px 6px 12px;
  background: var(--panel-2);
  border-bottom: 1px solid var(--border);
}
.section-title {
  font-size: 12.5px;
  font-weight: 600;
}
.count {
  font-size: 11px;
  color: var(--text-3);
  background: var(--panel-3);
  border-radius: 8px;
  padding: 0 6px;
  line-height: 16px;
  margin-left: 4px;
}
.mini-table {
  max-height: 220px;
  overflow: auto;
  font-size: 12.5px;
}
.mt-head,
.mt-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px 0 12px;
  min-height: 30px;
  border-bottom: 1px solid var(--border);
}
.mt-head {
  position: sticky;
  top: 0;
  background: var(--panel);
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 600;
  z-index: 1;
  min-height: 28px;
}
.mt-row:last-child {
  border-bottom: none;
}
.mt-row:hover {
  background: var(--panel-2);
}
.mt-empty {
  padding: 14px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}
.c-name {
  flex: 1.1;
  min-width: 0;
}
.c-type {
  flex: 1.2;
  min-width: 0;
}
.c-flag {
  width: 40px;
  flex: none;
  text-align: center;
  color: var(--text-2);
}
.c-def {
  flex: 0.9;
  min-width: 0;
  color: var(--text-2);
}
.c-comment {
  flex: 0.9;
  min-width: 0;
  color: var(--text-3);
}
.c-op {
  width: 52px;
  flex: none;
  display: flex;
  justify-content: flex-end;
  gap: 2px;
}
.c-kind {
  width: 56px;
  flex: none;
}
.c-cols {
  flex: 1;
  min-width: 0;
  color: var(--text-2);
}
.icon-btn.sm {
  width: 22px;
  height: 22px;
}
.icon-btn.sm .el-icon {
  font-size: 13px;
}
</style>
