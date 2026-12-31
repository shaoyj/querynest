<template>
  <div class="tab-page kt">
    <!-- 键信息头 -->
    <div class="kt-head">
      <div class="kt-title-row">
        <span class="type-badge" :class="`tb-${detail?.type || 'none'}`" :title="redisTypeDesc(detail?.type)">{{ redisTypeShort(detail?.type) }}</span>
        <span class="kt-type-name">{{ redisTypeLabel(detail?.type) }}</span>
        <span class="kt-key mono" :title="key">{{ key }}</span>
        <button class="icon-btn sm" title="复制键名" @click="copyKeyName"><el-icon><DocumentCopy /></el-icon></button>
        <span class="spacer"></span>
        <span class="kt-meta">逻辑库 <b class="mono">db{{ db }}</b></span>
        <button class="btn sm" :disabled="loading" @click="reload"><el-icon><Refresh /></el-icon>刷新</button>
        <button v-if="canWrite && detail?.exists" class="btn sm danger" @click="deleteKey"><el-icon><Delete /></el-icon>删除键</button>
      </div>
      <div v-if="detail?.exists" class="kt-sub">
        <span class="kt-ttl" :class="{ expiring: detail.ttl >= 0 && detail.ttl < 300 }" :title="formatTTLFull(detail.ttl)">
          <el-icon><Timer /></el-icon>
          <span>TTL <b>{{ formatTTL(detail.ttl) }}</b></span>
          <span v-if="detail.ttl >= 0" class="ttl-sub">剩余 {{ detail.ttl }} 秒</span>
        </span>
        <span class="kt-count">共 <b>{{ totalCount }}</b> {{ unitLabel }}</span>
        <span v-if="detail.truncated" class="tag warning">内容较多，仅展示前 {{ shownCount }} 项</span>
        <span class="spacer"></span>
        <template v-if="canWrite">
          <button class="btn sm" @click="editTTL"><el-icon><Timer /></el-icon>设置过期</button>
          <button v-if="detail.ttl >= 0" class="btn sm" @click="persistKey"><el-icon><Remove /></el-icon>设为永久</button>
        </template>
        <span v-else class="dim readonly-hint">只读模式：仅可查看</span>
      </div>
    </div>

    <div class="kt-body">
      <div v-if="loading && !detail" class="kt-state">
        <span class="spinner"></span>正在读取键内容…
      </div>
      <div v-else-if="err" class="kt-state err">
        <div>{{ err }}</div>
        <button class="btn sm" @click="reload">重试</button>
      </div>
      <div v-else-if="!detail || !detail.exists" class="kt-state">
        <el-icon class="kt-state-ic"><Key /></el-icon>
        <div class="kt-state-title">键不存在或已过期</div>
        <div class="kt-state-desc">它可能已被删除、过期，或刚被其他客户端修改。</div>
        <button class="btn sm" @click="reload"><el-icon><Refresh /></el-icon>重新读取</button>
      </div>

      <!-- String -->
      <div v-else-if="detail.type === 'string'" class="kt-panel">
        <div class="panel-bar">
          <template v-if="editingString">
            <button class="btn primary sm" :disabled="saving" @click="saveString"><el-icon><Check /></el-icon>保存</button>
            <button class="btn sm" :disabled="saving" @click="editingString = false">取消</button>
            <span class="dim">保存将覆盖整个字符串{{ detail.ttl >= 0 ? '（保留原有过期时间）' : '' }}</span>
          </template>
          <template v-else>
            <button v-if="canWrite" class="btn sm" @click="startEditString"><el-icon><Edit /></el-icon>编辑值</button>
            <span class="dim">{{ detail.valueSize ?? 0 }} 字节</span>
            <span class="spacer"></span>
            <button class="btn sm" @click="copyValue(detail.value || '')"><el-icon><DocumentCopy /></el-icon>复制值</button>
          </template>
        </div>
        <textarea v-if="editingString" v-model="strDraft" class="kt-textarea mono" spellcheck="false" />
        <pre v-else class="kt-string mono">{{ detail.value || '' }}</pre>
        <div v-if="detail.truncated" class="kt-note">
          值超过 256KB，仅展示开头部分；直接编辑并保存会以编辑框内容覆盖完整原值，请谨慎操作。
        </div>
      </div>

      <!-- Hash -->
      <div v-else-if="detail.type === 'hash'" class="kt-panel">
        <div class="panel-bar">
          <input v-model="filter" class="kt-filter" placeholder="筛选字段或值" spellcheck="false" />
          <template v-if="canWrite">
            <input v-model="newField" class="kt-input mono" placeholder="字段名" spellcheck="false" @keydown.enter="addHashField" />
            <input v-model="newValue" class="kt-input grow mono" placeholder="值" spellcheck="false" @keydown.enter="addHashField" />
            <button class="btn sm primary" :disabled="saving" @click="addHashField"><el-icon><Plus /></el-icon>添加字段</button>
          </template>
        </div>
        <table class="kt-table">
          <thead>
            <tr>
              <th class="col-key">字段</th>
              <th>值</th>
              <th class="col-act">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in filteredHash" :key="row[0]">
              <template v-if="editField === row[0]">
                <td class="col-key"><input v-model="editKeyDraft" class="cell-input mono" spellcheck="false" /></td>
                <td><input v-model="editValDraft" class="cell-input mono" spellcheck="false" @keydown.enter="saveHashEdit(row[0])" /></td>
                <td class="col-act">
                  <button class="btn sm primary" :disabled="saving" @click="saveHashEdit(row[0])">保存</button>
                  <button class="btn sm" :disabled="saving" @click="cancelEdit">取消</button>
                </td>
              </template>
              <template v-else>
                <td class="col-key mono">{{ row[0] }}</td>
                <td class="mono cell-val">{{ row[1] }}</td>
                <td class="col-act">
                  <template v-if="canWrite">
                    <button class="icon-btn sm" title="编辑字段（HSET）" @click="startHashEdit(row)"><el-icon><Edit /></el-icon></button>
                    <button class="icon-btn sm" title="删除字段（HDEL）" @click="deleteHashField(row[0])"><el-icon><Delete /></el-icon></button>
                  </template>
                </td>
              </template>
            </tr>
            <tr v-if="!filteredHash.length">
              <td colspan="3" class="empty-cell">{{ (detail.pairs || []).length ? '没有匹配的字段' : '空哈希表' }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="detail.truncated" class="kt-note">
          哈希字段较多，仅加载前 {{ (detail.pairs || []).length }} 个（共 {{ detail.length }} 个）。
        </div>
      </div>

      <!-- List -->
      <div v-else-if="detail.type === 'list'" class="kt-panel">
        <div class="panel-bar">
          <template v-if="canWrite">
            <el-select v-model="listSide" size="small" style="width: 106px">
              <el-option label="右侧追加" value="RPUSH" />
              <el-option label="左侧插入" value="LPUSH" />
            </el-select>
            <input
              v-model="newValue"
              class="kt-input grow mono"
              :placeholder="`新元素（${listSide === 'RPUSH' ? 'RPUSH 尾部' : 'LPUSH 头部'}）`"
              spellcheck="false"
              @keydown.enter="addListValue"
            />
            <button class="btn sm primary" :disabled="saving" @click="addListValue"><el-icon><Plus /></el-icon>添加元素</button>
          </template>
          <span v-else class="dim">只读模式：仅可查看列表元素</span>
        </div>
        <table class="kt-table">
          <thead>
            <tr>
              <th class="col-idx">索引</th>
              <th>元素</th>
              <th class="col-act">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(v, i) in detail.list || []" :key="i">
              <td class="col-idx mono dim">{{ i }}</td>
              <template v-if="editIndex === i">
                <td><input v-model="editValDraft" class="cell-input mono" spellcheck="false" @keydown.enter="saveListEdit(i)" /></td>
                <td class="col-act">
                  <button class="btn sm primary" :disabled="saving" @click="saveListEdit(i)">保存</button>
                  <button class="btn sm" :disabled="saving" @click="cancelEdit">取消</button>
                </td>
              </template>
              <template v-else>
                <td class="mono cell-val">{{ v }}</td>
                <td class="col-act">
                  <template v-if="canWrite">
                    <button class="icon-btn sm" title="编辑元素（LSET）" @click="startListEdit(i, v)"><el-icon><Edit /></el-icon></button>
                    <button class="icon-btn sm" title="删除首个相同元素（LREM）" @click="deleteListValue(v)"><el-icon><Delete /></el-icon></button>
                  </template>
                </td>
              </template>
            </tr>
            <tr v-if="!(detail.list || []).length">
              <td colspan="3" class="empty-cell">空列表</td>
            </tr>
          </tbody>
        </table>
        <div v-if="detail.truncated" class="kt-note">
          列表较长，仅加载前 {{ (detail.list || []).length }} 个元素（共 {{ detail.length }} 个）。
        </div>
      </div>

      <!-- Set -->
      <div v-else-if="detail.type === 'set'" class="kt-panel">
        <div class="panel-bar">
          <template v-if="canWrite">
            <input v-model="newValue" class="kt-input grow mono" placeholder="新成员（SADD）" spellcheck="false" @keydown.enter="addSetMember" />
            <button class="btn sm primary" :disabled="saving" @click="addSetMember"><el-icon><Plus /></el-icon>添加成员</button>
          </template>
          <span v-else class="dim">只读模式：仅可查看集合成员</span>
          <span class="spacer"></span>
          <input v-model="filter" class="kt-filter" placeholder="筛选成员" spellcheck="false" />
        </div>
        <div class="member-list">
          <div v-for="m in filteredMembers" :key="m" class="member-row">
            <span class="mono ellipsis" :title="m">{{ m }}</span>
            <button v-if="canWrite" class="icon-btn sm" title="移除成员（SREM）" @click="removeSetMember(m)">
              <el-icon><Delete /></el-icon>
            </button>
          </div>
          <div v-if="!filteredMembers.length" class="empty-cell block">
            {{ (detail.members || []).length ? '没有匹配的成员' : '空集合' }}
          </div>
        </div>
        <div v-if="detail.truncated" class="kt-note">
          集合成员较多，仅加载前 {{ (detail.members || []).length }} 个（共 {{ detail.length }} 个）。
        </div>
      </div>

      <!-- ZSet -->
      <div v-else-if="detail.type === 'zset'" class="kt-panel">
        <div class="panel-bar">
          <template v-if="canWrite">
            <input v-model="newZMember" class="kt-input grow mono" placeholder="成员（ZADD）" spellcheck="false" />
            <input
              v-model="newZScore"
              class="kt-input score-input mono"
              placeholder="分数，如 1.5"
              spellcheck="false"
              @keydown.enter="addZMember"
            />
            <button class="btn sm primary" :disabled="saving" @click="addZMember"><el-icon><Plus /></el-icon>添加成员</button>
          </template>
          <span v-else class="dim">只读模式：仅可查看有序集合</span>
          <span class="spacer"></span>
          <input v-model="filter" class="kt-filter" placeholder="筛选成员" spellcheck="false" />
        </div>
        <table class="kt-table">
          <thead>
            <tr>
              <th class="col-idx">#</th>
              <th>成员</th>
              <th class="col-score">分数</th>
              <th class="col-act">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(z, i) in filteredZSet" :key="z.member">
              <td class="col-idx mono dim">{{ i + 1 }}</td>
              <template v-if="editZMember === z.member">
                <td class="mono">{{ z.member }}</td>
                <td class="col-score"><input v-model="editValDraft" class="cell-input mono" spellcheck="false" @keydown.enter="saveZScore(z.member)" /></td>
                <td class="col-act">
                  <button class="btn sm primary" :disabled="saving" @click="saveZScore(z.member)">保存</button>
                  <button class="btn sm" :disabled="saving" @click="cancelEdit">取消</button>
                </td>
              </template>
              <template v-else>
                <td class="mono cell-val">{{ z.member }}</td>
                <td class="col-score mono">{{ z.score }}</td>
                <td class="col-act">
                  <template v-if="canWrite">
                    <button class="icon-btn sm" title="修改分数（ZADD）" @click="startZEdit(z)"><el-icon><Edit /></el-icon></button>
                    <button class="icon-btn sm" title="移除成员（ZREM）" @click="removeZMember(z.member)"><el-icon><Delete /></el-icon></button>
                  </template>
                </td>
              </template>
            </tr>
            <tr v-if="!filteredZSet.length">
              <td colspan="4" class="empty-cell">{{ (detail.zset || []).length ? '没有匹配的成员' : '空有序集合' }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="detail.truncated" class="kt-note">
          成员较多，仅加载前 {{ (detail.zset || []).length }} 个（共 {{ detail.length }} 个）。
        </div>
      </div>

      <!-- Stream -->
      <div v-else-if="detail.type === 'stream'" class="kt-panel">
        <div class="panel-bar">
          <span class="dim">消息流条目只读展示，共 {{ detail.length ?? 0 }} 条，显示前 {{ (detail.stream || []).length }} 条</span>
        </div>
        <table class="kt-table">
          <thead>
            <tr>
              <th class="col-id-wide">条目 ID</th>
              <th>字段</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="e in detail.stream || []" :key="e.id">
              <td class="mono col-id-wide">{{ e.id }}</td>
              <td>
                <div v-for="(f, fi) in e.fields" :key="fi" class="field-chip">
                  <span class="fk mono">{{ f[0] }}</span>
                  <span class="fv mono">{{ f[1] }}</span>
                </div>
                <span v-if="!e.fields.length" class="dim">（无字段）</span>
              </td>
            </tr>
            <tr v-if="!(detail.stream || []).length">
              <td colspan="2" class="empty-cell">空消息流</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-else class="kt-state">
        <div class="kt-state-title">{{ redisTypeLabel(detail.type) }} 类型</div>
        <div class="kt-state-desc">暂不支持在界面中直接预览该类型，可在 Redis 控制台中使用命令查看。</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  Check, Delete, DocumentCopy, Edit, Key, Plus, Refresh, Remove, Timer,
} from '@element-plus/icons-vue'
import { api } from '@/api'
import { errorMessage } from '@/api/http'
import * as store from '@/stores/app'
import { copyText } from '@/utils/format'
import { formatTTL, formatTTLFull, redisTypeDesc, redisTypeLabel, redisTypeShort } from '@/utils/redis'
import type { RedisKeyDetail, Tab } from '@/types'

const props = defineProps<{ tab: Tab }>()
const connId = computed(() => props.tab.connId)
const db = computed(() => props.tab.db || '0')
const key = computed(() => props.tab.table || '')
const canWrite = computed(() => store.canWrite(connId.value))

const detail = ref<RedisKeyDetail | null>(null)
const loading = ref(false)
const err = ref('')
const saving = ref(false)
const filter = ref('')

const editingString = ref(false)
const strDraft = ref('')
const newField = ref('')
const newValue = ref('')
const editField = ref<string | null>(null)
const editKeyDraft = ref('')
const listSide = ref<'RPUSH' | 'LPUSH'>('RPUSH')
const editIndex = ref<number | null>(null)
const newZMember = ref('')
const newZScore = ref('')
const editZMember = ref<string | null>(null)
const editValDraft = ref('')

const totalCount = computed(() => {
  const d = detail.value
  if (!d) return 0
  if (d.type === 'string') return d.valueSize ?? (d.value || '').length
  return d.length ?? 0
})
const unitLabel = computed(() => {
  switch (detail.value?.type) {
    case 'string':
      return '字节'
    case 'hash':
      return '个字段'
    case 'list':
      return '个元素'
    case 'set':
      return '个成员'
    case 'zset':
      return '个成员'
    case 'stream':
      return '条消息'
  }
  return '项'
})
const shownCount = computed(() => {
  const d = detail.value
  if (!d) return 0
  if (d.pairs) return d.pairs.length
  if (d.list) return d.list.length
  if (d.members) return d.members.length
  if (d.zset) return d.zset.length
  if (d.stream) return d.stream.length
  return 0
})

const filteredHash = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const rows = detail.value?.pairs || []
  if (!q) return rows
  return rows.filter(([f, v]) => f.toLowerCase().includes(q) || v.toLowerCase().includes(q))
})
const filteredMembers = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const rows = detail.value?.members || []
  if (!q) return rows
  return rows.filter((m) => m.toLowerCase().includes(q))
})
const filteredZSet = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const rows = detail.value?.zset || []
  if (!q) return rows
  return rows.filter((z) => z.member.toLowerCase().includes(q))
})

function resetEdits() {
  editingString.value = false
  editField.value = null
  editIndex.value = null
  editZMember.value = null
  editValDraft.value = ''
  editKeyDraft.value = ''
}

async function reload() {
  if (!key.value) return
  loading.value = true
  err.value = ''
  try {
    detail.value = await api.redisKey(connId.value, db.value, key.value)
    resetEdits()
  } catch (e) {
    err.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

// runMany 依次执行多条命令，全部成功后刷新键详情并通知键浏览器刷新。
async function runMany(cmds: string[][], okMsg?: string): Promise<boolean> {
  if (saving.value) return false
  saving.value = true
  try {
    for (const args of cmds) {
      const res = await api.redisExec({ connectionId: connId.value, db: db.value, args, timeoutMs: 15000 })
      if (res.error) {
        ElMessage.error(res.error.message)
        return false
      }
      if (res.reply?.type === 'error') {
        ElMessage.error(res.reply.text || '执行失败')
        return false
      }
    }
    if (okMsg) ElMessage.success(okMsg)
    store.bumpRedis()
    await reload()
    return true
  } catch (e) {
    ElMessage.error(errorMessage(e))
    return false
  } finally {
    saving.value = false
  }
}

function run(args: string[], okMsg?: string) {
  return runMany([args], okMsg)
}

function cancelEdit() {
  resetEdits()
}

async function copyKeyName() {
  if (await copyText(key.value)) ElMessage.success('键名已复制')
}

async function copyValue(text: string) {
  if (await copyText(text)) ElMessage.success('已复制到剪贴板')
}

function confirmBox(message: string, title: string, okText = '确定') {
  return ElMessageBox.confirm(message, title, { confirmButtonText: okText, cancelButtonText: '取消', type: 'warning' })
}

async function deleteKey() {
  try {
    await confirmBox(`确定删除键「${key.value}」吗？此操作不可恢复。`, '删除键', '删除')
    const ok = await run(['DEL', key.value], '键已删除')
    if (ok) store.closeTab(props.tab.key)
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function editTTL() {
  try {
    const cur = detail.value && detail.value.ttl > 0 ? String(detail.value.ttl) : '3600'
    const { value } = await ElMessageBox.prompt(
      '请输入新的过期时间（秒）。例如：60 = 1 分钟，3600 = 1 小时，86400 = 1 天。',
      '设置过期时间',
      {
        confirmButtonText: '设置',
        cancelButtonText: '取消',
        inputValue: cur,
        inputValidator: (v: string) => (/^[1-9]\d{0,9}$/.test((v || '').trim()) ? true : '请输入正整数秒数'),
      },
    )
    await run(['EXPIRE', key.value, value.trim()], '过期时间已更新')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

async function persistKey() {
  await run(['PERSIST', key.value], '已设为永久')
}

// ---------- String ----------
function startEditString() {
  const d = detail.value
  strDraft.value = d?.value || ''
  if (d?.truncated) ElMessage.warning('原值超过 256KB，仅载入了开头部分，保存会覆盖完整原值')
  editingString.value = true
}

async function saveString() {
  const d = detail.value
  if (!d) return
  if (d.truncated) {
    try {
      await confirmBox('原值超过 256KB，编辑框只包含开头部分。继续保存会用编辑框内容覆盖完整原值，是否继续？', '覆盖超长字符串', '仍然保存')
    } catch {
      return
    }
  }
  const args = ['SET', key.value, strDraft.value]
  if (d.ttl >= 0) args.push('KEEPTTL')
  const ok = await run(args, '值已保存')
  if (ok) editingString.value = false
}

// ---------- Hash ----------
async function addHashField() {
  const f = newField.value.trim()
  if (!f) {
    ElMessage.warning('请输入字段名')
    return
  }
  const ok = await run(['HSET', key.value, f, newValue.value], '字段已添加')
  if (ok) {
    newField.value = ''
    newValue.value = ''
  }
}

function startHashEdit(row: [string, string]) {
  editField.value = row[0]
  editKeyDraft.value = row[0]
  editValDraft.value = row[1]
}

async function saveHashEdit(oldField: string) {
  const nf = editKeyDraft.value.trim()
  if (!nf) {
    ElMessage.warning('字段名不能为空')
    return
  }
  const cmds = nf === oldField
    ? [['HSET', key.value, oldField, editValDraft.value]]
    : [['HSET', key.value, nf, editValDraft.value], ['HDEL', key.value, oldField]]
  await runMany(cmds, '已保存')
}

async function deleteHashField(field: string) {
  try {
    await confirmBox(`确定删除字段「${field}」吗？`, '删除字段', '删除')
    await run(['HDEL', key.value, field], '字段已删除')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

// ---------- List ----------
async function addListValue() {
  if (!newValue.value) {
    ElMessage.warning('请输入元素内容')
    return
  }
  const ok = await run([listSide.value, key.value, newValue.value], '元素已添加')
  if (ok) newValue.value = ''
}

function startListEdit(i: number, v: string) {
  editIndex.value = i
  editValDraft.value = v
}

async function saveListEdit(i: number) {
  await run(['LSET', key.value, String(i), editValDraft.value], '已保存')
}

async function deleteListValue(v: string) {
  try {
    await confirmBox('将删除列表中第一个与「' + (v.length > 40 ? v.slice(0, 40) + '…' : v) + '」相同的元素（LREM），是否继续？', '删除元素', '删除')
    await run(['LREM', key.value, '1', v], '已删除 1 个匹配元素')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

// ---------- Set ----------
async function addSetMember() {
  if (!newValue.value) {
    ElMessage.warning('请输入成员内容')
    return
  }
  const ok = await run(['SADD', key.value, newValue.value], '成员已添加')
  if (ok) newValue.value = ''
}

async function removeSetMember(member: string) {
  try {
    await confirmBox(`确定移除成员「${member}」吗？`, '移除成员', '移除')
    await run(['SREM', key.value, member], '成员已移除')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

// ---------- ZSet ----------
function parseScore(raw: string, allowFloat = true): string | null {
  const s = raw.trim()
  if (s === '') return null
  if (!allowFloat && !/^-?\d+$/.test(s)) return null
  const n = Number(s)
  if (!Number.isFinite(n)) return null
  return String(n)
}

async function addZMember() {
  if (!newZMember.value) {
    ElMessage.warning('请输入成员')
    return
  }
  const score = parseScore(newZScore.value || '0')
  if (score === null) {
    ElMessage.warning('分数必须是数字，例如 1.5')
    return
  }
  const ok = await run(['ZADD', key.value, score, newZMember.value], '成员已添加')
  if (ok) {
    newZMember.value = ''
    newZScore.value = ''
  }
}

function startZEdit(z: { member: string; score: string }) {
  editZMember.value = z.member
  editValDraft.value = z.score
}

async function saveZScore(member: string) {
  const score = parseScore(editValDraft.value)
  if (score === null) {
    ElMessage.warning('分数必须是数字，例如 1.5')
    return
  }
  await run(['ZADD', key.value, score, member], '分数已更新')
}

async function removeZMember(member: string) {
  try {
    await confirmBox(`确定移除成员「${member}」吗？`, '移除成员', '移除')
    await run(['ZREM', key.value, member], '成员已移除')
  } catch (e) {
    if (e !== 'cancel' && e !== 'close') ElMessage.error(errorMessage(e))
  }
}

onMounted(reload)
</script>

<style scoped>
.tab-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--panel);
}
.kt-head {
  flex: none;
  padding: 10px 14px 8px;
  border-bottom: 1px solid var(--border);
  background: linear-gradient(180deg, var(--redis-soft), transparent 160%), var(--panel);
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.kt-title-row {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}
.type-badge {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 700;
  background: var(--panel-3);
  color: var(--text-2);
}
.tb-string {
  color: var(--t-string);
  background: var(--t-string-soft);
}
.tb-hash {
  color: var(--t-hash);
  background: var(--t-hash-soft);
}
.tb-list {
  color: var(--t-list);
  background: var(--t-list-soft);
}
.tb-set {
  color: var(--t-set);
  background: var(--t-set-soft);
}
.tb-zset {
  color: var(--t-zset);
  background: var(--t-zset-soft);
}
.tb-stream {
  color: var(--t-stream);
  background: var(--t-stream-soft);
}
.kt-type-name {
  flex: none;
  font-size: 11.5px;
  font-weight: 650;
  color: var(--text-2);
  letter-spacing: 0.3px;
  text-transform: uppercase;
}
.kt-key {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.kt-meta {
  flex: none;
  font-size: 11.5px;
  color: var(--text-3);
  white-space: nowrap;
}
.kt-meta b {
  color: var(--text-2);
  font-weight: 600;
}
.kt-sub {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 12px;
  color: var(--text-2);
}
.kt-ttl {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
}
.kt-ttl .el-icon {
  font-size: 13px;
  color: var(--text-3);
}
.kt-ttl.expiring {
  color: var(--warning);
}
.kt-ttl.expiring .el-icon {
  color: var(--warning);
}
.ttl-sub {
  color: var(--text-3);
  font-size: 11.5px;
}
.kt-count {
  font-size: 12px;
  color: var(--text-2);
}
.kt-count b {
  color: var(--text);
}
.readonly-hint {
  font-size: 11.5px;
}
.kt-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 14px 18px;
}
.kt-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 9px;
  min-height: 240px;
  color: var(--text-3);
  font-size: 12.5px;
  text-align: center;
}
.kt-state.err {
  color: var(--danger);
}
.kt-state-ic {
  font-size: 34px;
  opacity: 0.55;
}
.kt-state-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-2);
}
.kt-state-desc {
  max-width: 420px;
  line-height: 1.6;
  color: var(--text-3);
}
.kt-panel {
  display: flex;
  flex-direction: column;
  gap: 9px;
}
.panel-bar {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}
.panel-bar .dim {
  font-size: 12px;
}
.kt-input,
.kt-filter {
  height: 28px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
  font-size: 12.5px;
  outline: none;
  min-width: 0;
}
.kt-input:focus,
.kt-filter:focus {
  border-color: var(--redis-border);
  box-shadow: 0 0 0 2px var(--redis-soft);
}
.kt-input.grow {
  flex: 1;
}
.kt-filter {
  width: 180px;
  flex: none;
}
.score-input {
  width: 130px;
  flex: none;
}
.kt-string {
  margin: 0;
  padding: 12px 14px;
  min-height: 120px;
  max-height: 460px;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel-2);
  font-size: 12.5px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--text);
}
.kt-textarea {
  width: 100%;
  min-height: 200px;
  max-height: 480px;
  padding: 10px 12px;
  border: 1px solid var(--redis-border);
  border-radius: 8px;
  background: var(--panel);
  color: var(--text);
  font-size: 12.5px;
  line-height: 1.6;
  outline: none;
  resize: vertical;
  box-shadow: 0 0 0 2px var(--redis-soft);
}
.kt-note {
  font-size: 11.5px;
  color: var(--warning);
  line-height: 1.5;
}
.kt-table {
  width: 100%;
  border-collapse: separate;
  border-spacing: 0;
  border: 1px solid var(--border);
  border-radius: 8px;
  overflow: hidden;
  font-size: 12.5px;
  background: var(--panel);
}
.kt-table th {
  text-align: left;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text-3);
  background: var(--panel-2);
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
}
.kt-table td {
  padding: 5px 10px;
  border-bottom: 1px solid var(--border);
  vertical-align: middle;
  word-break: break-all;
}
.kt-table tr:last-child td {
  border-bottom: none;
}
.kt-table tbody tr:hover td {
  background: var(--panel-2);
}
.col-key {
  width: 26%;
  color: var(--text-2);
}
.col-idx {
  width: 62px;
  color: var(--text-3);
  text-align: right !important;
}
.col-score {
  width: 130px;
}
.col-id-wide {
  width: 180px;
  color: var(--text-2);
}
.col-act {
  width: 1%;
  white-space: nowrap;
  text-align: right !important;
}
.col-act .btn.sm {
  margin-left: 4px;
}
.cell-val {
  white-space: pre-wrap;
  word-break: break-word;
}
.cell-input {
  width: 100%;
  height: 26px;
  padding: 0 7px;
  border: 1px solid var(--redis-border);
  border-radius: 4px;
  background: var(--panel);
  color: var(--text);
  font-size: 12.5px;
  outline: none;
}
.empty-cell {
  text-align: center !important;
  color: var(--text-3);
  padding: 20px 10px !important;
  font-size: 12.5px;
}
.empty-cell.block {
  display: block;
  border: 1px dashed var(--border);
  border-radius: 8px;
}
.member-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.member-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px 5px 11px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--panel);
  font-size: 12.5px;
}
.member-row > span {
  flex: 1;
  min-width: 0;
}
.member-row:hover {
  border-color: var(--border-strong);
}
.field-chip {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 1px 0;
}
.field-chip .fk {
  color: var(--text-3);
  flex: none;
}
.field-chip .fk::after {
  content: ':';
}
.field-chip .fv {
  color: var(--text);
  word-break: break-all;
}
.spinner {
  width: 14px;
  height: 14px;
  border: 2px solid var(--border-strong);
  border-top-color: var(--redis);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
  display: inline-block;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
