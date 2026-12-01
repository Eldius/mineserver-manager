const TOKEN_KEY = 'mineserver.token'
const USER_KEY = 'mineserver.user'
const USER_CHANGED_EVENT = 'mineserver:user-changed'

export type Role = 'admin' | 'customer'

export interface User {
  id: string
  username: string
  name: string
  role: Role
  has_picture: boolean
  created_at: string
}

export interface Instance {
  id: string
  name: string
  path: string
  owner: string
  owner_name: string
  install_date: string
  running: boolean
  manageable: boolean
}

export interface LoginResponse {
  token: string
  expires_at: string
  user: User
}

export interface InstallRequest {
  name: string
  version: string
  memory_limit: string
  motd?: string
  level_name?: string
  seed?: string
  rcon_enabled?: boolean
  rcon_password?: string
}

export interface CreateUserRequest {
  username: string
  name?: string
  role: Role
  password: string
}

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY)
}

export function currentUser(): User | null {
  const raw = localStorage.getItem(USER_KEY)
  if (!raw) {
    return null
  }
  try {
    return JSON.parse(raw) as User
  } catch {
    return null
  }
}

export function setCurrentUser(user: User | null): void {
  if (user) {
    localStorage.setItem(USER_KEY, JSON.stringify(user))
  } else {
    localStorage.removeItem(USER_KEY)
  }
  window.dispatchEvent(new Event(USER_CHANGED_EVENT))
}

export function onUserChange(cb: () => void): () => void {
  window.addEventListener(USER_CHANGED_EVENT, cb)
  return () => window.removeEventListener(USER_CHANGED_EVENT, cb)
}

export function logout(): void {
  clearToken()
  setCurrentUser(null)
}

async function errorMessage(res: Response, fallback: string): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => ({}))
  const message =
    typeof body === 'object' && body !== null && 'error' in body
      ? String((body as { error: unknown }).error)
      : `${fallback} (status ${res.status})`
  return new ApiError(res.status, message)
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  if (init?.body && !(init.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }

  const res = await fetch(path, { ...init, headers })

  if (res.status === 401) {
    logout()
    window.location.hash = '#/login'
    throw new ApiError(401, 'session expired')
  }
  if (!res.ok) {
    throw await errorMessage(res, 'request failed')
  }
  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}

export async function login(username: string, password: string): Promise<User> {
  const res = await fetch('/api/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password }),
  })
  if (!res.ok) {
    throw await errorMessage(res, 'login failed')
  }
  const body = (await res.json()) as LoginResponse
  setToken(body.token)
  setCurrentUser(body.user)
  return body.user
}

// --- instances ---

export function listInstances(): Promise<{ instances: Instance[] }> {
  return apiFetch('/api/instances')
}

export function listVersions(): Promise<{ versions: string[] }> {
  return apiFetch('/api/versions')
}

export function installInstance(req: InstallRequest): Promise<{ name: string; path: string }> {
  return apiFetch('/api/instances', { method: 'POST', body: JSON.stringify(req) })
}

export function instanceAction(id: string, action: 'start' | 'stop' | 'restart' | 'backup'): Promise<unknown> {
  return apiFetch(`/api/instances/${id}/${action}`, { method: 'POST' })
}

export function getProperties(id: string): Promise<{ content: string }> {
  return apiFetch(`/api/instances/${id}/properties`)
}

export function updateProperties(id: string, content: string): Promise<{ status: string }> {
  return apiFetch(`/api/instances/${id}/properties`, { method: 'PUT', body: JSON.stringify({ content }) })
}

export interface LogChunk {
  // offset is passed back on the next poll to get only new lines
  offset: number
  lines: string[]
}

export function getLogs(id: string, lines = 200): Promise<LogChunk> {
  return apiFetch(`/api/instances/${id}/logs?lines=${lines}`)
}

export function tailLogs(id: string, offset: number): Promise<LogChunk> {
  return apiFetch(`/api/instances/${id}/logs?offset=${offset}`)
}

export interface BackupFile {
  file: string
  timestamp: string
  size: number
}

export function listBackups(id: string): Promise<{ backups: BackupFile[] }> {
  return apiFetch(`/api/instances/${id}/backups`)
}

// downloadBackup fetches a backup zip with the auth header (an <a> tag
// cannot send it) and triggers a browser download of the blob.
export async function downloadBackup(id: string, file: string): Promise<void> {
  const headers = new Headers()
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  const res = await fetch(`/api/instances/${id}/backups/${encodeURIComponent(file)}/download`, {
    headers,
  })
  if (res.status === 401) {
    logout()
    window.location.hash = '#/login'
    throw new ApiError(401, 'session expired')
  }
  if (!res.ok) {
    throw await errorMessage(res, 'download failed')
  }
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = file
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

// --- profile ---

export function getMe(): Promise<User> {
  return apiFetch('/api/me')
}

export function updateMe(name: string): Promise<User> {
  return apiFetch('/api/me', { method: 'PATCH', body: JSON.stringify({ name }) })
}

export function changePassword(currentPassword: string, newPassword: string): Promise<{ status: string }> {
  return apiFetch('/api/me/password', {
    method: 'PUT',
    body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
  })
}

export async function uploadPicture(file: File): Promise<User> {
  const form = new FormData()
  form.append('picture', file)
  const user = await apiFetch<User>('/api/me/picture', { method: 'PUT', body: form })
  bustPictureCache(user.id)
  return user
}

// --- user management (admin) ---

export function listUsers(): Promise<{ users: User[] }> {
  return apiFetch('/api/users')
}

export function createUser(req: CreateUserRequest): Promise<User> {
  return apiFetch('/api/users', { method: 'POST', body: JSON.stringify(req) })
}

export function deleteUser(id: string): Promise<void> {
  return apiFetch(`/api/users/${id}`, { method: 'DELETE' })
}

// --- profile pictures ---

const pictureCache = new Map<string, string>()

export function bustPictureCache(userId: string): void {
  const url = pictureCache.get(userId)
  if (url) {
    URL.revokeObjectURL(url)
    pictureCache.delete(userId)
  }
}

// pictureURL fetches a user's picture with the auth header (an <img> tag
// cannot send it) and returns an object URL, or null when there is none.
export async function pictureURL(userId: string): Promise<string | null> {
  const cached = pictureCache.get(userId)
  if (cached) {
    return cached
  }
  const headers = new Headers()
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  const res = await fetch(`/api/users/${userId}/picture`, { headers })
  if (!res.ok) {
    return null
  }
  const url = URL.createObjectURL(await res.blob())
  pictureCache.set(userId, url)
  return url
}
