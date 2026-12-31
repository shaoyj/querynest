import { api } from '@/api'

// 界面偏好同时写入 localStorage（本页即时生效）与本机 SQLite（跨端口 / 重启保留）。
// 服务端仅接受 querynest. 前缀的键，值为 null 表示删除。
// 主题（querynest.theme）不在此同步：它已由 PUT /api/settings 持久化，localStorage 只做挂载前缓存。

export function getPref(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

export function setPref(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* ignore quota / privacy mode */
  }
  syncPref(key, value)
}

export function removePref(key: string) {
  try {
    localStorage.removeItem(key)
  } catch {
    /* ignore */
  }
  syncPref(key, null)
}

// 合并同一轮操作内的连续写入（如切库同时写 lastDb 与 dbUsage）：同一键只保留最新值，随微任务批量提交。
const queued: Record<string, string | null> = {}
let scheduled = false
let flushing = false

function syncPref(key: string, value: string | null) {
  queued[key] = value
  if (scheduled) return
  scheduled = true
  queueMicrotask(() => {
    scheduled = false
    void flushPrefs()
  })
}

async function flushPrefs() {
  if (flushing) return
  flushing = true
  try {
    while (Object.keys(queued).length) {
      const batch = { ...queued }
      for (const key of Object.keys(batch)) delete queued[key]
      try {
        await api.savePrefs(batch)
      } catch {
        /* 服务端暂不可用时仍保留本地写入，不打断操作；本批丢弃，后续写入再试 */
      }
    }
  } finally {
    flushing = false
  }
}

// hydratePrefs 在应用挂载前把本机保存的界面偏好写回 localStorage，供各组件同步读取。
// 只覆盖服务端已有的键；服务端没有记录的键保留本地值（兼容升级前同源 localStorage 中的偏好）。
export async function hydratePrefs() {
  try {
    const res = await api.getSettings()
    for (const [k, v] of Object.entries(res.prefs || {})) {
      if (!k.startsWith('querynest.')) continue
      try {
        localStorage.setItem(k, v)
      } catch {
        /* ignore quota */
      }
    }
  } catch {
    /* 离线或首屏请求失败时退回已有 localStorage */
  }
}
