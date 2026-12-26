import { request } from './access'

export type Preferences = {alias:string; locale:string; timezone:string; revision:number}
export type Settings = {hostname:string; version:string; debug:boolean; devLab:boolean; preferences:Preferences}
export type Links = {name:string; revision:number; active:boolean; items:{name:string; up:boolean; addresses:string[]}[]}
export type Status = {origin:string; access:string; available:boolean; ports:number[]}
export const controls = (input?:Preferences) => request<Settings>('controls',input?'PATCH':'GET',input)
export const interfaces = (input?:Pick<Links,'name'|'revision'>) => request<Links>('links/interfaces',input?'PATCH':'GET',input)
export const networkStatus = () => request<Status>('links/status')
export type UpdateStatus = {
  current:string
  checkedAt:number
  status:'unconfigured'|'invalid'|'unknown'|'current'|'ahead'|'available'
  release?:{version:string;notes:string;manifestSHA256:string;expiresAt:number}
}
export const checkUpdates = () => request<UpdateStatus>('controls/updates')
