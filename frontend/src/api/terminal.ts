import { request } from './access'

export type Target = { name:string; revision:string; running:boolean; path:string }
export const targets = () => request<Target[]>('console/targets')
export const reserve = ({name,revision}:Target) => request<{id:string}>('console/sessions','POST',{name,revision})
export const release = (id:string) => request(`console/sessions/${id}`,'DELETE').catch(()=>undefined)
export const diagnostics = (id:string) => new WebSocket(`wss://${location.host}/lab/console/sessions/${id}/ws`)
