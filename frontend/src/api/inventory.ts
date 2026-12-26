import { onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { request } from './access'

export type Drive = {
  uuid: string
  kind: string
  filesystem: string
  capacity: number
  used: number | null
  total: number | null
  health: string
  status: string
  reason?: string
  mounted: boolean
  eligible: boolean
  browse?: boolean
  write?: boolean
  download?: boolean
}
type Kit = { id: string; name: string; url: string }
export type Entry = { name: string; directory: boolean; size: number; modified: string }
export const entries = (id: string, folder: string) =>
  request<{ items: Entry[]; truncated: boolean }>('shelves/' + encodeURIComponent(id) + '/entries', 'GET', undefined, folder)

function safe(kit: Kit) {
  try {
    const url = new URL(kit.url)
    return url.protocol === 'https:' && url.hostname.endsWith('.home.arpa') &&
      url.hostname !== 'homelabs.home.arpa' && !url.username && !url.password &&
      !url.port && !url.search && !url.hash
  } catch {
    return false
  }
}

export const online = async () => (await request<Kit[]>('bench/online-kits')).filter(safe)
export const devices = () => request<Drive[]>('shelves/devices')
export const volumes = () => request<Drive[]>('shelves/volumes')
export const register = (uuid: string) => request('shelves/volumes', 'POST', { uuid })
export const unregister = (uuid: string) => request('shelves/volumes/' + encodeURIComponent(uuid), 'DELETE')

export function inventory<T>(load: () => Promise<T[]>) {
  const items = shallowRef<T[]>([])
  const status = ref('Memuat…')
  let version = 0
  let timer: number
  async function refresh() {
    const current = ++version
    if (document.hidden) return
    try {
      const result = await load()
      if (version !== current) return
      items.value = result
      status.value = ''
    } catch {
      if (version !== current) return
      items.value = []
      status.value = 'Inventaris tidak tersedia.'
    }
  }
  onMounted(() => {
    refresh()
    timer = window.setInterval(refresh, 15000)
    document.addEventListener('visibilitychange', refresh)
  })
  onUnmounted(() => {
    version++
    clearInterval(timer)
    document.removeEventListener('visibilitychange', refresh)
  })
  return { items, status, refresh }
}
