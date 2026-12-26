import { createRouter, createWebHistory } from 'vue-router'
import { refresh, forget } from '../api/access'

const icons = import.meta.glob('../assets/icons/*.svg', { eager: true, import: 'default' })

export const modules = [
  ['/kits', 'Applications', 'applications'],
  ['/shelves', 'File Manager', 'file-manager'],
  ['/capsules', 'Container', 'container'],
  ['/vaults', 'Database', 'database'],
  ['/archive', 'Backup', 'backup'],
  ['/vitals', 'Monitor', 'monitor'],
  ['/links', 'Network', 'network'],
  ['/console', 'Terminal', 'terminal'],
  ['/shield', 'Security', 'security'],
  ['/controls', 'Settings', 'settings']
].map(([path, title, icon]) => ({
  path,
  meta: { title, icon: icons[`../assets/icons/${icon}.svg`] as string },
  component: path === '/shield' ? () => import('../views/SecurityView.vue')
    : path === '/kits' ? () => import('../views/ApplicationsView.vue')
    : path === '/capsules' ? () => import('../views/ContainerView.vue')
    : path === '/vaults' ? () => import('../views/DatabaseView.vue')
    : path === '/archive' ? () => import('../views/BackupView.vue')
    : path === '/console' ? () => import('../views/TerminalView.vue')
    : path === '/links' ? () => import('../views/NetworkView.vue')
    : path === '/controls' ? () => import('../views/SettingsView.vue')
    : path === '/shelves' ? () => import('../views/FileManagerView.vue')
    : path === '/vitals' ? () => import('../views/MonitorView.vue') : () => import('../views/PendingView.vue')
}))

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('../views/HomeView.vue') },
    { path: '/access', meta: { title: 'Login' }, component: () => import('../views/LoginView.vue') },
    ...modules,
    { path: '/:pathMatch(.*)*', redirect: '/' }
  ]
})

router.beforeEach(async to => {
  if (to.path === '/access') return
  try {
    await refresh()
  } catch {
    forget()
    return '/access'
  }
})
