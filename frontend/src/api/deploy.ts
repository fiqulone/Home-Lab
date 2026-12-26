import { ref } from 'vue'
import { request } from './access'
import type { Draft } from './catalog'

export type Installed = { draft: Draft; revision: string; previous?: Draft; status: string; url?: string }
type Job = { id: string; state: string; progress: number; sequence: number }
export type Lifecycle = 'start' | 'stop' | 'restart' | 'remove' | 'purge'
type Action = 'install' | 'redeploy' | 'rollback' | Lifecycle
type Runtime = { state:string; started:string; restarts:number; cpu:string; memory:string; network:string; pids:string }
export type Container = Installed & { runtime?:Runtime }
export const containers = () => request<Container[]>('capsules')
export const inspect = (name:string) => request<Container>(`capsules/${encodeURIComponent(name)}`)
export const logs = (name:string) => request<{revision:string; logs:string[]|null}>(`capsules/${encodeURIComponent(name)}/logs`)
export const current = ref<Job>()
export const expanded = ref(false)
export const pending = ref(false)
export const installed = ref<Installed[]>([])
export const available = ref(false)
export const log = ref<string[]>([])
export const disconnected = ref(false)
export const active = (job?: Job) => job?.state === 'queued' || job?.state === 'running'
const stages: Record<number,string> = {
  0:'Worker dimulai',10:'Kebijakan dan direktori diperiksa',45:'Image diunduh, digest dan pemindaian lulus',
  65:'Container dibuat',80:'Container dimulai, pemeriksaan kesehatan berjalan',95:'Pemeriksaan kesehatan lulus',100:'Operasi berhasil'
}
let stream: EventSource | undefined
let generation = 0
let revision = 0

export function clearDeployment() {
  generation++
  revision++
  stream?.close()
  stream = undefined
  disconnected.value = false
  current.value = undefined
  installed.value = []
  log.value = []
  expanded.value = pending.value = available.value = false
}

function follow(job: Job) {
  stream?.close()
  disconnected.value = false
  current.value = job
  log.value = []
  const source = new EventSource(`/lab/runs/${job.id}/signals`)
  stream = source
  let cursor = 0
  function receive(event: MessageEvent) {
    if (source !== stream || current.value?.id !== job.id) return
    const e = JSON.parse(event.data)
    if (e.jobId !== job.id || e.id <= cursor) return
    cursor = e.id
    disconnected.value = false
    if (event.type==='reset') log.value = ['Riwayat sebelumnya tidak tersedia.']
    const { state, progress } = e.payload
    const text = state === 'running' || state === 'success' ? stages[progress] : state
    log.value.push(`${e.timestamp.slice(11,19)} UTC · ${text ?? state}`)
    if (log.value.length > 32) log.value.shift()
    if (cursor < job.sequence) return
    current.value = { id: job.id, sequence: cursor, state, progress }
    if (!active(current.value)) {
      source.close()
      void refreshInstalled()
    }
  }
  source.addEventListener('job.status',receive)
  source.addEventListener('reset',receive)
  source.onerror = () => {
    if (source !== stream) return
    disconnected.value = true
    if (source.readyState === EventSource.CLOSED) void refreshInstalled()
  }
}

export function reconnect() {
  if (current.value && disconnected.value) follow(current.value)
}

export async function refreshInstalled() {
  const key = ++revision
  try {
    const result = await request<{items:Installed[]; latest:Job|null; available:boolean}>('kits/installed')
    if (key !== revision) return
    installed.value = result.items
    available.value = result.available
    const job = result.latest
    if (job && (job.id !== current.value?.id || job.sequence > current.value.sequence)) follow(job)
  } catch {
    if (key === revision) available.value = false
  }
}

export async function launch(action:Action,draft:Draft,version?:string,confirm?:string) {
  if (pending.value || active(current.value)) throw new Error('Tunggu operasi aktif selesai.')
  const epoch = generation
  pending.value = true
  const path = action === 'install' ? 'build/runs' : action === 'redeploy' || action === 'rollback'
    ? `kits/${draft.name}/redeploy` : `capsules/${draft.name}/actions`
  try {
    const job = await request<Job>(path,'POST',{action,draft,revision:version,confirm})
    if (epoch !== generation) return
    revision++
    expanded.value = true
    follow(job)
  } finally {
    if (epoch === generation) pending.value = false
  }
}
