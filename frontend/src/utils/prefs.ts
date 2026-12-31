import { api } from '@/api'

// 界面偏好同时写入 localStorage（本页即时生效）与本机 SQLite（跨端口 / 重启保留）。
// 服务端仅接受 querynest. 前缀的键，值为 null 表示删除。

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
  void syncPref(key, value)
}

export function removePref(key: string) {
  try {
    localStorage.removeItem(key)
  } catch {
    /* ignore */
  }
  void syncPref(key, null)
}

// 串行同步，保证同一键连续写入时服务端最终值顺序与本地一致
let pending: Promise<void> = Promise.resolve()

function syncPref(key: string, value: string | null) {
  pending = pending
    .then(() => api.savePrefs({ [key]: value }).then(() => undefined))
    .catch(() => {
      /* 服务端暂不可用时仍保留本地写入，不打断操作 */
    })
}

// hydratePrefs 在应用挂载前把本机保存的界面偏好写回 localStorage，供各组件同步读取。
export async function hydratePrefs() {
  try {
    const res = await api.getSettings()
    for (const [k, v] of Object.entries(res.prefs || {})) {
      if (!k.startsWith('querynest.') || typeof v !== 'string') continue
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
