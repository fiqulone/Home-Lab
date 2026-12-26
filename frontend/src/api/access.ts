import { ref } from 'vue'

type Account = { username: string; role: string; idleAt: string; expiresAt: string }
export type Pass = { id: string; current: boolean; createdAt: string; idleAt: string }
export type Journal = {
  totp: boolean
  recoveryCount: number
  events: { action: string; at: string; outcome: string }[]
}

export const account = ref<Account>()
export const secure = location.origin === 'https://homelabs.home.arpa:8443'
let csrf = ''
let generation = 0

export class RateLimitError extends Error {
  constructor(seconds: number) {
    super(Number.isSafeInteger(seconds) && seconds>0
      ? `Tunggu ${seconds} detik, lalu coba lagi.`
      : 'Terlalu banyak percobaan. Coba lagi nanti.')
  }
}

export function forget() {
  generation++
  csrf = ''
  account.value = undefined
}

export async function request<T>(path: string, method = 'GET', body?: object, folder?: string): Promise<T> {
  if (!secure) throw new Error('Gunakan alamat HTTPS privat Home Labs.')
  const version = generation
  const headers = new Headers()
  if (method === 'POST' && (path.startsWith('vaults/') || path === 'archive/runs' || path === 'archive/restore-runs' || path === 'build/runs' || path.endsWith('/redeploy') || path.endsWith('/actions'))) headers.set('Idempotency-Key',crypto.randomUUID())
  if (folder) headers.set('X-HL-Folder', encodeURIComponent(folder))
  if (body) headers.set('Content-Type', 'application/json')
  if (method !== 'GET' && csrf) headers.set('X-CSRF-Token', csrf)
  const response = await fetch('/lab/' + path, {
    method, headers, body: JSON.stringify(body), credentials: 'same-origin',
    cache: 'no-store', redirect: 'error', signal: AbortSignal.timeout(12000)
  })
  if (version !== generation) throw new Error('Sesi berubah.')
  if (!response.ok) {
    if (path.startsWith('access/setup') && response.status === 403) throw new Error('Check the setup or authenticator code and try again.')
    if (path.startsWith('access/setup') && response.status === 422) throw new Error('Check your username and password.')
    if (response.status === 401 && path !== 'access/reauth') forget()
    if (response.status === 429) throw new RateLimitError(Number(response.headers.get('Retry-After')))
    if (response.status === 401) throw new Error('Autentikasi gagal. Periksa data atau ulangi login.')
    throw new Error('Permintaan gagal. Periksa koneksi dan muat ulang.')
  }
  if (path.startsWith('vaults/') && path.endsWith('/export')) {
    const blob = await response.blob()
    if (version !== generation) throw new Error('Sesi berubah.')
    return blob as T
  }
  const payload = await response.json()
  if (version !== generation) throw new Error('Sesi berubah.')
  csrf = response.headers.get('X-CSRF-Token') ?? csrf
  return payload.data
}

export async function refresh() {
  account.value = await request<Account>('access/me')
}

export const setupStatus = () => request<{ required: boolean; open: boolean; direct?: boolean }>('access/setup')
export const startSetup = (username: string, localCode?: string) =>
  request<{ seed: string }>('access/setup/start', 'POST', { username, localCode })
export const confirmSetup = (password: string, code: string, skipTotp: boolean) =>
  request<{ codes: string[] }>('access/setup/confirm', 'POST', { password, code, skipTotp })
export const enrollTotp = (password: string) => request<{ seed: string }>('shield/totp/enroll', 'POST', { password })
export const activateTotp = (code: string) => request<{ codes: string[] }>('shield/totp/confirm', 'POST', { code })

export function fileRequest(id: string, action: string, path: string, target = '', file?: File,
  progress?: (value: number) => void, signal?: AbortSignal) {
  return new Promise<Blob>((resolve, reject) => {
    if (!secure || !account.value || signal?.aborted) return reject(new Error('Sesi tidak tersedia.'))
    const version = generation
    const read = action === 'preview' || action === 'download'
    const endpoint = read || file ? action : 'operations'
    const xhr = new XMLHttpRequest()
    xhr.open(read ? 'GET' : 'POST', `/lab/shelves/${encodeURIComponent(id)}/${endpoint}`)
    xhr.responseType = 'blob'
    xhr.timeout = 15000
    if (read || file) xhr.setRequestHeader('X-HL-Path', encodeURIComponent(path))
    if (!read) {
      xhr.setRequestHeader('Content-Type', file ? 'application/octet-stream' : 'application/json')
      xhr.setRequestHeader('X-CSRF-Token', csrf)
      xhr.setRequestHeader('X-HL-Confirm', 'yes')
      xhr.setRequestHeader('Idempotency-Key', crypto.randomUUID())
    }
    const abort = () => xhr.abort()
    signal?.addEventListener('abort', abort, { once: true })
    xhr.onloadend = () => signal?.removeEventListener('abort', abort)
    xhr.upload.onprogress = event => {
      if (event.lengthComputable) progress?.(Math.round(100 * event.loaded / event.total))
    }
    xhr.onload = () => {
      if (version !== generation) return reject(new Error('Sesi berubah.'))
      if (xhr.status === 401) forget()
      if (xhr.status === 200 && new URL(xhr.responseURL).origin === location.origin) return resolve(xhr.response)
      reject(new Error(xhr.status === 415 ? 'Format pratinjau tidak didukung.' :
        xhr.status === 403 ? 'Periksa izin dan verifikasi ulang di Security.' :
        'Operasi gagal. Periksa nama, ukuran, kuota dan izin.'))
    }
    xhr.onabort = xhr.onerror = xhr.ontimeout = () => reject(new Error('Transfer terputus. Muat ulang untuk memeriksa hasil.'))
    xhr.send(read ? null : file ?? JSON.stringify({ action, path, target }))
  })
}

export async function lock() {
  try {
    await request('access/logout', 'POST')
  } finally {
    forget()
  }
}

export const login = (username: string, password: string) => request<{mfaRequired:boolean}>('access/login', 'POST', { username, password })
export const verify = (code: string) => request('access/mfa/verify', 'POST', { code })
export const reauth = (password: string, code: string) => request('access/reauth', 'POST', { password, code })
export const passes = () => request<Pass[]>('passes')
export const journal = () => request<Journal>('journal/events')
export const revoke = (id?: string) => id
  ? request('passes/' + encodeURIComponent(id), 'DELETE')
  : request('passes/revoke-others', 'POST')
