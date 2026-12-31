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
          :style="{ width: colWidths[ci] + 'px' }"
          :title="sortable ? `点击按 ${col.label} 排序` : col.label"
          @click="sortable && emit('header-click', ci)"
        >
          <span class="h-label">{{ col.label }}</span>
          <span v-if="sortable" class="sort-ind">{{ sortKey === col.key ? (sortDesc ? '▼' : '▲') : '' }}</span>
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
              :style="{ width: colWidths[ci] + 'px' }"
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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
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
  }>(),
  {
    rowHeight: 30, headerHeight: 32, selectable: false, showIndex: true, indexOffset: 0,
    selected: () => [], activeCell: null, sortable: false, sortKey: '', sortDesc: false,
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
const viewport = ref<HTMLElement>()
const scrollTop = ref(0)
const viewportH = ref(400)
const headerH = computed(() => props.headerHeight)
const indexW = 54

let ro: ResizeObserver | null = null
let rafId = 0

function charWidth(label: string): number {
  let w = 0
  for (const ch of label) w += ch.charCodeAt(0) > 255 ? 12 : 7
  return w
}

const colWidths = computed(() =>
  props.columns.map((c) => {
    if (c.width) return c.width
    const base = charWidth(c.label) + 34
    const min = c.kind === 'number' ? 96 : 110
    return Math.min(340, Math.max(min, base))
  }),
)

const totalWidth = computed(() => {
  let w = 0
  if (props.selectable) w += SEL_W
  if (props.showIndex) w += indexW
  for (const x of colWidths.value) w += x
  return w + 2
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
    scrollTop.value = viewport.value.scrollTop
  }
}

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
