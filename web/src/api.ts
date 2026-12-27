export interface Session {
  token: string
  username: string
}

export interface User {
  id: number
  username: string
  created_at: string
  translation_count: number
}

export interface KeyInfo {
  configured: boolean
  model: string
  masked_key: string
}

export interface Overview {
  version: string
  users_count: number
  translations_count: number
  images_stored_bytes: number
  deepseek: KeyInfo
  users: User[]
}

export interface Probe {
  ok: boolean
  message: string
  status_code: number
  latency_ms: number
}

export function message(error: unknown) {
  return error instanceof Error ? error.message : '请求失败，请重试'
}

export function adminAPI(session?: Session, expired?: () => void) {
  async function request<T>(path: string, method = 'GET', data?: object): Promise<T> {
    const headers = new Headers()
    if (session) headers.set('Authorization', 'Bearer ' + session.token)
    if (data) headers.set('Content-Type', 'application/json')
    const response = await fetch('/api/admin/' + path, {
      method, headers, body: JSON.stringify(data),
    })
    if (response.status === 401) expired?.()
    const result = await response.json()
    if (!response.ok) throw new Error(result.error || result.message || '请求失败')
    return result
  }

  return {
    login: (username: string, password: string) => request<Session>('login', 'POST', { username, password }),
    overview: () => request<Overview>('overview'),
    revealKey: () => request<{ api_key: string }>('deepseek-key'),
    saveKey: (api_key: string) => request<KeyInfo>('deepseek-key', 'PUT', { api_key }),
    probe: () => request<Probe>('deepseek-test', 'POST'),
    create: (username: string, password: string) => request<User>('users', 'POST', { username, password }),
    reset: (id: number, password: string) => request('users/' + id + '/password', 'PUT', { password }),
    remove: (id: number) => request('users/' + id, 'DELETE'),
  }
}

export type AdminAPI = ReturnType<typeof adminAPI>
