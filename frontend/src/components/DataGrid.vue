<template>
  <div ref="viewport" class="dg" tabindex="0" @scroll="onScroll" @keydown="onKeydown">
    <div class="dg-inner" :style="{ width: totalWidth + 'px' }">
      <div class="dg-head" :style="{ height: headerH + 'px' }">
        <div v-if="selectable" class="dg-hcell dg-sel" :style="{ width: SEL_W + 'px' }">
          <input
            type="checkbox"
            :checked="allChecked"
            :indeterminate.prop="someChecked"
            :disabled="!rows.length"
            title="全选当前页"
            @change="toggleAll(($event.target as HTMLInputElement).checked)"
          />
        </div>
        <div v-if="showIndex" class="dg-hcell dg-idx" :style="{ width: indexW + 'px' }">#</div>
        <div
          v-for="(col, ci) in columns"
          :key="col.key"
          class="dg-hcell"
          :class="[col.align ? 'align-' + col.align : '', { sortable, sorted: sortKey === col.key }]"
          :style="{ width: effWidths[ci] + 'px' }"
          :title="sortable ? `点击按 ${col.label} 排序` : col.label"
          @click="sortable && emit('header-click', ci)"
        >
          <span class="h-label">{{ col.label }}</span>
          <span v-if="sortable" class="sort-ind">{{ sortKey === col.key ? (sortDesc ? '▼' : '▲') : '' }}</span>
          <span
            v-if="resizable"
            class="dg-resizer"
            :class="{ active: dragCol === ci }"
            title="拖动调整列宽，双击恢复自适应"
            @mousedown.stop.prevent="startResize($event, ci)"
            @click.stop
            @dblclick.stop="resetWidth(col.key)"
          ></span>
        </div>
      </div>
      <div class="dg-body" :style="{ height: rows.length * rowHeight + 'px' }">
        <div class="dg-rows" :style="{ transform: `translateY(${start * rowHeight}px)` }">
          <div
            v-for="vr in visible"
            :key="vr.r"
            class="dg-row"
            :class="{ selected: isSelected(vr.r) }"
            :style="{ height: rowHeight + 'px' }"
          >
            <div v-if="selectable" class="dg-cell dg-sel" :style="{ width: SEL_W + 'px' }">
              <input
                type="checkbox"
                :checked="isSelected(vr.r)"
                @change="toggleRow(vr.r, ($event.target as HTMLInputElement).checked)"
              />
            </div>
            <div v-if="showIndex" class="dg-cell dg-idx" :style="{ width: indexW + 'px' }">
              {{ indexOffset + vr.r + 1 }}
            </div>
            <div
              v-for="(cell, ci) in vr.cells"
              :key="ci"
              class="dg-cell"
              :class="{
                'is-null': cell.isNull,
                'is-num': cell.numeric,
                'is-active': activeCell && activeCell.r === vr.r && activeCell.c === ci,
                'align-right': columns[ci].align === 'right',
                'align-center': columns[ci].align === 'center',
              }"
              :style="{ width: effWidths[ci] + 'px' }"
              :title="cell.title"
              @click="setActive(vr.r, ci)"
              @dblclick.stop="emit('cell-dblclick', vr.r, ci)"
            >
              <span class="cell-text">{{ cell.text }}</span>
              <span v-if="cell.isBinary" class="bin-size">{{ cell.size }} B</span>
            </div>
          </div>
        </div>
      </div>
    </div>
    <div v-if="!rows.length" class="dg-empty">
      <slot name="empty">没有数据</slot>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { cellDisplay, cellText, copyText } from '@/utils/format'

export interface GridColumn {
  key: string
  label: string
  index?: number
  width?: number
  align?: 'left' | 'right' | 'center'
  kind?: 'number' | 'string' | 'other'
}

const props = withDefaults(
  defineProps<{
    columns: GridColumn[]
    rows: unknown[][]
    rowHeight?: number
    headerHeight?: number
    selectable?: boolean
    showIndex?: boolean
    indexOffset?: number
    selected?: number[]
    activeCell?: { r: number; c: number } | null
    sortable?: boolean
    sortKey?: string
    sortDesc?: boolean
    resizable?: boolean
    storageKey?: string
  }>(),
  {
    rowHeight: 30, headerHeight: 32, selectable: false, showIndex: true, indexOffset: 0,
    selected: () => [], activeCell: null, sortable: false, sortKey: '', sortDesc: false,
    resizable: false, storageKey: '',
  },
)

const emit = defineEmits<{
  (e: 'update:selected', v: number[]): void
  (e: 'update:activeCell', v: { r: number; c: number } | null): void
  (e: 'cell-dblclick', r: number, c: number): void
  (e: 'row-dblclick', r: number): void
  (e: 'copied', text: string): void
  (e: 'header-click', c: number): void
}>()

const SEL_W = 36
const indexW = 54
const MIN_COL_W = 56
const MAX_COL_W = 420
const MAX_RESIZE_W = 1200
const viewport = ref<HTMLElement>()
const scrollTop = ref(0)
const viewportH = ref(400)
const viewportW = ref(0)
const headerH = computed(() => props.headerHeight)
const dragCol = ref(-1)
// 用户手动拖动的列宽，按列 key 记录；未记录的列继续按内容自适应
const overrides = reactive<Record<string, number>>({})

let ro: ResizeObserver | null = null
let rafId = 0

function charWidth(label: string): number {
  let w = 0
  for (const ch of label) w += ch.charCodeAt(0) > 255 ? 12 : 7
  return w
}

function valueWidth(v: unknown): number {
  if (v === null || v === undefined) return 28
  if (typeof v === 'object') return 140
  const s = String(v)
  // 只估算前 64 个字符，超长文本按上限截断，避免大字段拖慢渲染
  return s.length > 64 ? charWidth(s.slice(0, 64)) + 14 : charWidth(s)
}

// 按表头与当前页数据估算自然列宽
const autoWidths = computed(() =>
  props.columns.map((c, ci) => {
    if (c.width) return c.width
    const head = charWidth(c.label) + 20 + (props.sortable ? 14 : 0)
    let body = 0
    const limit = Math.min(props.rows.length, 200)
    for (let r = 0; r < limit; r++) {
      const row = props.rows[r]
      if (!row) continue
      body = Math.max(body, valueWidth(valueAt(row, c, ci)))
    }
    const min = c.kind === 'number' ? 84 : 96
    return Math.min(MAX_COL_W, Math.max(min, head, body + 20))
  }),
)

// 容器有剩余宽度时，按自然宽度比例分摊给未手动调整的列，让表格铺满容器
const effWidths = computed(() => {
  const base = props.columns.map((c, ci) => overrides[c.key] ?? autoWidths.value[ci])
  const sum = base.reduce((a, b) => a + b, 0)
  const avail = viewportW.value - (props.selectable ? SEL_W : 0) - (props.showIndex ? indexW : 0)
  if (avail > sum && sum > 0) {
    const free = props.columns.map((c, i) => (c.width || overrides[c.key] !== undefined ? -1 : i)).filter((i) => i >= 0)
    if (free.length) {
      const extra = avail - sum
      const pool = free.reduce((a, i) => a + base[i], 0) || 1
      for (const i of free) base[i] += Math.floor((extra * base[i]) / pool)
      const rest = avail - base.reduce((a, b) => a + b, 0)
      if (rest > 0) base[free[free.length - 1]] += rest
    }
  }
  return base.map((w) => Math.round(w))
})

const totalWidth = computed(() => {
  let w = 0
  if (props.selectable) w += SEL_W
  if (props.showIndex) w += indexW
  for (const x of effWidths.value) w += x
  return Math.max(w, viewportW.value)
})

const buffer = 8
const start = computed(() => Math.max(0, Math.floor(scrollTop.value / props.rowHeight) - buffer))
const visibleCount = computed(() => Math.ceil(viewportH.value / props.rowHeight) + 1)
const end = computed(() => Math.min(props.rows.length, start.value + visibleCount.value + buffer * 2))

function valueAt(row: unknown[], col: GridColumn, ci: number): unknown {
  if (col.index !== undefined) return row[col.index]
  return row[ci]
}

const visible = computed(() => {
  const out: {
    r: number
    cells: { text: string; title: string; isNull: boolean; isBinary: boolean; size?: number; numeric: boolean }[]
  }[] = []
  const act = props.activeCell
  for (let r = start.value; r < end.value; r++) {
    const row = props.rows[r]
    if (!row) continue
    const cells = props.columns.map((col, ci) => {
      const d = cellDisplay(valueAt(row, col, ci) as never)
      return { text: d.text, title: d.title, isNull: d.isNull, isBinary: d.isBinary, size: d.binarySize, numeric: d.numeric, _active: !!act && act.r === r && act.c === ci }
    })
    out.push({ r, cells })
  }
  return out
})

function onScroll() {
  if (rafId) return
  rafId = requestAnimationFrame(() => {
    rafId = 0
    if (viewport.value) scrollTop.value = viewport.value.scrollTop
  })
}

const selectedSet = computed(() => new Set(props.selected))
function isSelected(r: number) {
  return selectedSet.value.has(r)
}
const allChecked = computed(() => props.rows.length > 0 && props.selected.length === props.rows.length)
const someChecked = computed(() => props.selected.length > 0 && props.selected.length < props.rows.length)

function toggleRow(r: number, checked: boolean) {
  const next = new Set(props.selected)
  if (checked) next.add(r)
  else next.delete(r)
  emit('update:selected', Array.from(next).sort((a, b) => a - b))
}
function toggleAll(checked: boolean) {
  if (checked) emit('update:selected', props.rows.map((_, i) => i))
  else emit('update:selected', [])
}

function setActive(r: number, c: number) {
  emit('update:activeCell', { r, c })
}

function onKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'c') {
    const sel = window.getSelection()?.toString()
    if (sel) return
    const act = props.activeCell
    if (!act) return
    const row = props.rows[act.r]
    const col = props.columns[act.c]
    if (!row || !col) return
    e.preventDefault()
    const text = cellText(valueAt(row, col, act.c) as never)
    copyText(text).then((ok) => {
      if (ok) emit('copied', text)
    })
  }
}

function onResize() {
  if (viewport.value) {
    viewportH.value = viewport.value.clientHeight
    viewportW.value = viewport.value.clientWidth
    scrollTop.value = viewport.value.scrollTop
  }
}

function loadOverrides(key: string) {
  for (const k of Object.keys(overrides)) delete overrides[k]
  if (!key) return
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return
    const obj = JSON.parse(raw) as Record<string, unknown>
    for (const [k, v] of Object.entries(obj)) {
      if (typeof v === 'number' && Number.isFinite(v) && v > 0) overrides[k] = v
    }
  } catch {
    /* ignore broken persisted widths */
  }
}

function saveOverrides() {
  if (!props.storageKey) return
  try {
    if (Object.keys(overrides).length) localStorage.setItem(props.storageKey, JSON.stringify(overrides))
    else localStorage.removeItem(props.storageKey)
  } catch {
    /* ignore quota / privacy mode */
  }
}

function startResize(e: MouseEvent, ci: number) {
  const col = props.columns[ci]
  if (!col) return
  const startX = e.clientX
  const startW = effWidths.value[ci] ?? 100
  dragCol.value = ci
  const onMove = (ev: MouseEvent) => {
    const w = Math.max(MIN_COL_W, Math.min(MAX_RESIZE_W, startW + ev.clientX - startX))
    overrides[col.key] = Math.round(w)
  }
  const onUp = () => {
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    dragCol.value = -1
    saveOverrides()
    // 拖动结束松手落在表头上时，屏蔽紧随其后的 click，避免误触发排序
    const blockClick = (ev: MouseEvent) => {
      ev.stopPropagation()
      ev.preventDefault()
    }
    window.addEventListener('click', blockClick, true)
    setTimeout(() => window.removeEventListener('click', blockClick, true), 0)
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
}

function resetWidth(key: string) {
  if (overrides[key] === undefined) return
  delete overrides[key]
  saveOverrides()
}

watch(
  () => props.storageKey,
  (k) => loadOverrides(k || ''),
  { immediate: true },
)

watch(
  () => props.rows,
  () => {
    // 数据整体变化（分页/刷新）时回到顶部并清理活动单元格由父组件负责
    if (viewport.value) {
      viewport.value.scrollTop = 0
      scrollTop.value = 0
    }
  },
)

onMounted(() => {
  onResize()
  ro = new ResizeObserver(onResize)
  if (viewport.value) ro.observe(viewport.value)
})

onBeforeUnmount(() => {
  ro?.disconnect()
  if (rafId) cancelAnimationFrame(rafId)
})

function scrollToTop() {
  if (viewport.value) {
    viewport.value.scrollTop = 0
    scrollTop.value = 0
  }
}

defineExpose({ scrollToTop })
</script>

<style scoped>
.dg {
  position: relative;
  height: 100%;
  width: 100%;
  overflow: auto;
  background: var(--panel);
  outline: none;
  font-size: 12.5px;
  user-select: text;
}
.dg-inner {
  position: relative;
  min-width: 100%;
}
.dg-head {
  position: sticky;
  top: 0;
  z-index: 3;
  display: flex;
  background: var(--panel-2);
  border-bottom: 1px solid var(--border);
  color: var(--text-2);
  font-weight: 600;
  font-size: 12px;
}
.dg-hcell {
  position: relative;
  flex: none;
  display: flex;
  align-items: center;
  padding: 0 10px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  border-right: 1px solid var(--border);
  height: 100%;
}
.dg-hcell.sortable {
  cursor: pointer;
  user-select: none;
}
.dg-hcell.sortable:hover {
  color: var(--text);
  background: var(--panel-3);
}
.dg-hcell.sorted {
  color: var(--accent);
}
.h-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sort-ind {
  flex: none;
  font-size: 9px;
  margin-left: 4px;
  opacity: 0.9;
}
.dg-resizer {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  width: 7px;
  cursor: col-resize;
  z-index: 2;
}
.dg-resizer::after {
  content: '';
  position: absolute;
  top: 5px;
  bottom: 5px;
  right: 0;
  width: 2px;
  background: transparent;
  transition: background 0.12s;
}
.dg-resizer:hover::after,
.dg-resizer.active::after {
  background: var(--accent);
}
.dg-hcell.dg-sel,
.dg-hcell.dg-idx,
.dg-cell.dg-sel,
.dg-cell.dg-idx {
  justify-content: center;
  padding: 0;
  color: var(--text-3);
  font-weight: 400;
  background: var(--panel-2);
}
.dg-cell.dg-idx {
  font-variant-numeric: tabular-nums;
  font-size: 11.5px;
}
.dg-sel input {
  margin: 0;
  accent-color: var(--accent);
  cursor: pointer;
}
.dg-body {
  position: relative;
  width: 100%;
}
.dg-rows {
  position: absolute;
  left: 0;
  top: 0;
  width: 100%;
  will-change: transform;
}
.dg-row {
  display: flex;
  border-bottom: 1px solid var(--border);
  background: var(--panel);
}
.dg-row:nth-child(even) {
  background: var(--panel);
}
.dg-row:hover {
  background: var(--grid-row-hover);
}
.dg-row.selected {
  background: var(--grid-row-selected);
}
.dg-row.selected:hover {
  background: var(--grid-row-selected);
}
.dg-cell {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 10px;
  overflow: hidden;
  white-space: nowrap;
  border-right: 1px solid var(--border);
  height: 100%;
  line-height: 1.2;
  cursor: default;
}
.dg-cell .cell-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.dg-cell.is-null {
  color: var(--grid-null);
  font-style: italic;
  font-size: 11.5px;
}
.dg-cell.is-num {
  font-variant-numeric: tabular-nums;
}
.dg-cell.is-active {
  box-shadow: var(--grid-cell-active);
  background: var(--accent-soft);
}
.dg-cell:hover {
  background: var(--accent-soft);
}
.dg-cell.align-right,
.dg-hcell.align-right {
  justify-content: flex-end;
}
.dg-cell.align-center,
.dg-hcell.align-center {
  justify-content: center;
}
.bin-size {
  flex: none;
  font-size: 10px;
  padding: 0 4px;
  border-radius: 3px;
  background: var(--panel-3);
  color: var(--text-3);
  line-height: 15px;
}
.dg-empty {
  position: absolute;
  inset: 32px 0 0 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-3);
  pointer-events: none;
  font-size: 12.5px;
}
</style>
