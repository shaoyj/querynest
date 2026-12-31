import type { BinaryValue, CellValue, Column, ColumnMeta, FieldKind, FieldSpec } from '@/types'

export function isBinary(v: unknown): v is BinaryValue {
  return typeof v === 'object' && v !== null && typeof (v as BinaryValue).$binary === 'string'
}

/** 单元格的纯文本表示（复制、CSV 导出用）。 */
export function cellText(v: CellValue): string {
  if (v === null || v === undefined) return ''
  if (isBinary(v)) return v.$binary + (v.$truncated ? '…' : '') + ` /* ${v.$size} bytes */`
  if (typeof v === 'object') return JSON.stringify(v)
  return String(v)
}

export interface CellDisplay {
  text: string
  title: string
  isNull: boolean
  isBinary: boolean
  binarySize?: number
  numeric: boolean
}

export function cellDisplay(v: CellValue): CellDisplay {
  if (v === null || v === undefined) {
    return { text: 'NULL', title: 'NULL', isNull: true, isBinary: false, numeric: false }
  }
  if (isBinary(v)) {
    const hex = v.$binary.length > 26 ? v.$binary.slice(0, 26) + '…' : v.$binary
    return {
      text: hex,
      title: `${v.$binary}${v.$truncated ? '…' : ''}\n共 ${v.$size} 字节`,
      isNull: false,
      isBinary: true,
      binarySize: v.$size,
      numeric: false,
    }
  }
  if (typeof v === 'object') {
    const s = JSON.stringify(v)
    return { text: s.replace(/\s+/g, ' '), title: s.slice(0, 4000), isNull: false, isBinary: false, numeric: false }
  }
  const s = String(v)
  const oneLine = s.replace(/\r?\n/g, ' ⏎ ').replace(/\t/g, ' ')
  return {
    text: oneLine,
    title: s.length > 4000 ? s.slice(0, 4000) + '…' : s,
    isNull: false,
    isBinary: false,
    numeric: typeof v === 'number',
  }
}

function csvEscape(s: string): string {
  if (/[",\r\n]/.test(s)) return '"' + s.replace(/"/g, '""') + '"'
  return s
}

export function toCSV(headers: string[], rows: CellValue[][]): string {
  const lines = [headers.map(csvEscape).join(',')]
  for (const r of rows) lines.push(r.map((v) => csvEscape(cellText(v))).join(','))
  return '\uFEFF' + lines.join('\r\n') + '\r\n'
}

export function toTSV(headers: string[], rows: CellValue[][]): string {
  const clean = (s: string) => s.replace(/\t/g, ' ').replace(/\r?\n/g, ' ')
  const lines = [headers.map(clean).join('\t')]
  for (const r of rows) lines.push(r.map((v) => clean(cellText(v))).join('\t'))
  return lines.join('\n')
}

export function downloadBlob(filename: string, blob: Blob) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 2000)
}

export function downloadText(filename: string, text: string, mime = 'text/plain;charset=utf-8') {
  downloadBlob(filename, new Blob([text], { type: mime }))
}

export function formatBytes(n: number): string {
  if (!n || n < 0) return '0 B'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`
}

export function formatDuration(ms: number): string {
  if (ms < 1) return '<1 ms'
  if (ms < 1000) return `${Math.round(ms)} ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(2)} s`
  const m = Math.floor(ms / 60000)
  const s = Math.round((ms % 60000) / 1000)
  return `${m} 分 ${s} 秒`
}

export function formatTime(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

export function quoteIdent(name: string): string {
  return '`' + name.replace(/`/g, '``') + '`'
}

export function truncate(s: string, n: number): string {
  const arr = Array.from(s)
  return arr.length > n ? arr.slice(0, n).join('') + '…' : s
}

export function kindOf(dataType: string): FieldKind {
  const t = dataType.toLowerCase()
  if (['tinyint', 'smallint', 'mediumint', 'int', 'integer', 'bigint', 'year'].includes(t)) return 'int'
  if (['char', 'varchar', 'enum', 'set'].includes(t)) return 'string'
  if (['tinytext', 'text', 'mediumtext', 'longtext'].includes(t)) return 'text'
  if (['date', 'datetime', 'timestamp', 'time'].includes(t)) return 'date'
  if (t === 'json') return 'json'
  if (t.includes('blob') || t.includes('binary') || t === 'bit' || t.includes('geometry') || t.includes('point') || t.includes('polygon') || t.includes('linestring')) return 'binary'
  return 'other'
}

export function fieldSpecFromColumn(c: Column): FieldSpec {
  return {
    name: c.name,
    type: c.type,
    dataType: c.dataType,
    nullable: c.nullable,
    default: c.default,
    autoIncrement: c.autoIncrement,
    generated: c.generated,
    comment: c.comment,
    kind: kindOf(c.dataType),
  }
}

export function rowToObject(columns: ColumnMeta[], row: CellValue[]): Record<string, unknown> {
  const obj: Record<string, unknown> = {}
  columns.forEach((c, i) => {
    obj[c.name] = row[i]
  })
  return obj
}

/** 把结果值转换为可读文本（详情展示用，NULL/二进制/JSON 特殊处理）。 */
export function valueDetail(v: CellValue): { text: string; isNull: boolean; isJson: boolean } {
  if (v === null || v === undefined) return { text: 'NULL', isNull: true, isJson: false }
  if (isBinary(v)) return { text: `${v.$binary}${v.$truncated ? '…' : ''}（共 ${v.$size} 字节）`, isNull: false, isJson: false }
  if (typeof v === 'object') return { text: JSON.stringify(v, null, 2), isNull: false, isJson: true }
  if (typeof v === 'string') {
    const trimmed = v.trim()
    if ((trimmed.startsWith('{') && trimmed.endsWith('}')) || (trimmed.startsWith('[') && trimmed.endsWith(']'))) {
      try {
        return { text: JSON.stringify(JSON.parse(v), null, 2), isNull: false, isJson: true }
      } catch {
        /* 普通字符串 */
      }
    }
    return { text: v, isNull: false, isJson: false }
  }
  return { text: String(v), isNull: false, isJson: false }
}

/** 复制文本到剪贴板：优先 Clipboard API，失败时回退到临时 textarea。 */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    /* 回退到 execCommand */
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    ta.remove()
    return ok
  } catch {
    return false
  }
}
