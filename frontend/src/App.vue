<script setup lang="ts">
import DesktopLayout from './layouts/DesktopLayout.vue'
import DeployConsole from './components/DeployConsole.vue'
import SystemUpdate from './components/SystemUpdate.vue'
import { watch, onUnmounted } from 'vue'
import { router } from './router'
import { account, refresh, forget } from './api/access'

watch(account, user => {
  if (!user) {
    document.title = 'Login · Home Labs'
    router.replace('/access')
  }
})

async function check() {
  if (!account.value) return
  try {
    await refresh()
  } catch {
    forget()
  }
}

const timer = window.setInterval(check, 30000)
window.addEventListener('focus', check)
window.addEventListener('pagehide', forget)
onUnmounted(() => {
  clearInterval(timer)
  window.removeEventListener('focus', check)
  window.removeEventListener('pagehide', forget)
})
</script>

<template>
  <RouterView v-if="$route.path === '/access'" />
  <DesktopLayout v-else-if="account" :key="account.username"><RouterView /></DesktopLayout>
  <DeployConsole v-if="account?.role==='administrator' && $route.path!=='/access'" :key="'deploy-'+account.username" />
  <SystemUpdate v-if="account?.role==='administrator' && $route.path!=='/access'" :key="'updates-'+account.username" />
</template>
