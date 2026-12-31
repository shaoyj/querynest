export class ApiError extends Error {
  code: string
  status: number
  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export function getToken(): string {
  const el = document.querySelector('meta[name="app-token"]')
  return el?.getAttribute('content') || ''
}

async function parseError(resp: Response): Promise<ApiError> {
  let code = 'HTTP_' + resp.status
  let message = `请求失败（HTTP ${resp.status}）`
  try {
    const j = await resp.json()
    if (j && j.error) {
      code = j.error.code || code
      message = j.error.message || message
    }
  } catch {
    /* 非 JSON 错误体 */
  }
  return new ApiError(resp.status, code, message)
}

export async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = { 'X-App-Token': getToken() }
  let payload: BodyInit | undefined
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  let resp: Response
  try {
    resp = await fetch(path, { method, headers, body: payload, signal })
  } catch (e) {
    if ((e as Error).name === 'AbortError') throw e
    throw new ApiError(0, 'NETWORK_ERROR', '无法连接本地服务，请确认 QueryNest 仍在运行')
  }
  if (!resp.ok) throw await parseError(resp)
  if (resp.status === 204) return undefined as T
  return (await resp.json()) as T
}

export async function requestBlob(path: string, body: unknown): Promise<{ blob: Blob; filename: string }> {
  let resp: Response
  try {
    resp = await fetch(path, {
      method: 'POST',
      headers: { 'X-App-Token': getToken(), 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR', '无法连接本地服务，请确认 QueryNest 仍在运行')
  }
  if (!resp.ok) throw await parseError(resp)
  const disp = resp.headers.get('Content-Disposition') || ''
  const m = /filename="([^"]+)"/.exec(disp)
  return { blob: await resp.blob(), filename: m ? m[1] : 'export.csv' }
}

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) return e.message
  if (e instanceof Error) return e.message
  return String(e)
}
