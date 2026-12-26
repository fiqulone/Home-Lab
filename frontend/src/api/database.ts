import { request } from './access'

export const engines = {
  mariadb: 'MariaDB', mysql: 'MySQL', postgresql: 'PostgreSQL',
  mongodb: 'MongoDB', redis: 'Redis', sqlite: 'SQLite'
}
export type Connection = {
  id: string
  engine: keyof typeof engines
  registered: boolean
  online?: boolean
}
export const connections = () => request<Connection[]>('vaults/connections')
type Result = {
  database?: string
  workspaces?: {name:string;database:string;snapshot:boolean}[]
  user?: string
  password?: string
  rows?: Record<string,unknown>[]
  more?: boolean
}
export const operation = (id:string, action:string, body?:object) =>
  request<Result>(`vaults/${encodeURIComponent(id)}/${action}`,body ? 'POST' : 'GET',body)
export const downloadPage = (id:string,body:object) =>
  request<Blob>(`vaults/${encodeURIComponent(id)}/export`,'POST',body)
export const objects = (id:string) => request<{objects:string[];truncated:boolean}>(`vaults/${encodeURIComponent(id)}/objects`)
export const probe = (id:string) => request<Connection>('vaults/discover','POST',{ id })
export const register = (id:string) => request<Connection>('vaults/connections','POST',{ id })
