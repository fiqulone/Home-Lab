import { request } from './access'

export type Kit = {
  id: string
  name: string
  category: string
  sources: { url: string; license: string | null }[]
} & ({
  status: 'observed'
  registry: string
  image: string
  version: string
  digest: string
  architectures: string[]
} | { status: 'unresolved' })

export const catalog = () => request<Kit[]>('kits/catalog')

export type Draft = {
  name: string
  template: string
  image: string
  digest: string
  ports: { host:number; container:number }[]
  mounts: { volume:string; target:string }[]
  secrets: { env:string; ref:string }[]
  cpu: number
  memory: number
}

export type Conflict = { index:number; host:number; suggestion:number }
export const validateDraft = (draft: Draft) =>
  request<{valid:boolean; issues:string[]; conflicts?:Conflict[]; deployable:false}>(draft.ports.length ? 'build/port-suggestions' : 'build/validate','POST',draft)
