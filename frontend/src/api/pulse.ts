import { onMounted, onUnmounted, ref } from 'vue'
import { account, request, secure } from './access'

type Usage = { used: number; total: number }
export type Sample = { at: string; cpu: number | null; ram: Usage | null; storage: Usage | null }

export function usePulse() {
  const samples = ref<Sample[]>([])
  const status = ref('Memuat data…')
  let source: EventSource | undefined
  let timeout: number

  function stop() {
    clearTimeout(timeout)
    source?.close()
    source = undefined
    samples.value = []
  }

  function connect() {
    stop()
    if (document.hidden || !secure || !account.value) return
    status.value = 'Memuat data…'
    const stream = new EventSource('/lab/signals')
    source = stream
    function expired() {
      if (source !== stream) return
      stop()
      status.value = 'Koneksi terputus'
      timeout = window.setTimeout(connect, 5000)
    }
    function watchdog() {
      clearTimeout(timeout)
      timeout = window.setTimeout(expired, 10000)
    }
    watchdog()
    stream.onopen = async () => {
      try {
        const history = await request<Sample[]>('vitals/history')
        if (source === stream) merge(history)
      } catch {
        expired()
      }
    }
    stream.addEventListener('metrics', event => {
      if (source !== stream) return
      try {
        merge([JSON.parse(event.data).payload])
        watchdog()
      } catch {
        expired()
      }
    })
    stream.onerror = expired
  }

  function merge(items: Sample[]) {
    const byTime = new Map([...samples.value, ...items].map(s => [Date.parse(s.at), s]))
    const end = Math.max(...byTime.keys())
    samples.value = [...byTime.entries()].filter(([at]) => at > end - 60000)
      .sort(([a], [b]) => a - b).slice(-60).map(([, sample]) => sample)
    status.value = samples.value.length ? '' : 'Data belum tersedia'
  }

  onMounted(() => {
    document.addEventListener('visibilitychange', connect)
    connect()
  })
  onUnmounted(() => {
    document.removeEventListener('visibilitychange', connect)
    stop()
  })
  return { samples, status }
}
