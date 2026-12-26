import { request } from './access'

export type Repository = {
  id: string
  minimumDays: number
  registered: boolean
  checkedAt?: number
  lockedUntil?: number
  verifiedBytes?: number
}

export const repositories = () => request<Repository[]>('archive/repositories')
export type Hold = {volume:string;reason:string;at:number}
export type ArchiveJob = {
  id:string;operation:string;repository:string;state:string;started:number
  source:string;snapshot:string;ticket?:string
  evidence:{version?:string;sha256?:string;bytes?:number;lockedUntil?:number;localCopy?:boolean}
}
export type Plan = {
  repository:string;source:string;period:'daily'|'weekly';zone:string
  hour:number;days:number;rpoHours:number;rtoHours:number;paused:boolean
}
export type Schedule = Plan & {nextAt:number;lastBackup:number;overdue:boolean;lastStage:number;drillDue:boolean}
export const schedules = () => request<Schedule[]>('archive/schedules')
export const savePlan = (plan:Plan, update:boolean) => update
  ? request<Plan>(`archive/schedules/${encodeURIComponent(plan.repository)}`,'PATCH',plan)
  : request<Plan>('archive/schedules','POST',plan)
export const runBackup = (repository:string) => request<ArchiveJob>('archive/runs','POST',{repository})
export const inspectSnapshot = (id:string) => request<ArchiveJob>(`archive/snapshots/${encodeURIComponent(id)}`)
export const reviewSnapshot = (snapshot:string,local:boolean) => request<ArchiveJob>('archive/restore-runs','POST',{snapshot,phase:'review',local})
export const stageSnapshot = (snapshot:string,ticket:string,confirm:string,local:boolean) =>
  request<ArchiveJob>('archive/restore-runs','POST',{snapshot,phase:'stage',ticket,confirm,local})
export const archiveJobs = () => request<ArchiveJob[]>('archive/snapshots')
export const guards = () => request<Hold[]>('archive/guard')
export const changeGuard = (volume:string,action:string,confirm:string) =>
  request<Hold[]>('archive/guard','POST',{volume,action,confirm})

export function verifyRepository(repo: Repository) {
  return repo.registered
    ? request<Repository>(`archive/repositories/${encodeURIComponent(repo.id)}/verify`, 'POST', {})
    : request<Repository>('archive/repositories', 'POST', { id: repo.id })
}
