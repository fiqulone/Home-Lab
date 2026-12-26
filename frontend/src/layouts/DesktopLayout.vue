<script setup lang="ts">
import { ref, watch, onUnmounted, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { LockKeyhole, Wifi } from '@lucide/vue'
import Clock from '../components/Clock.vue'
import { modules } from '../router'
import home from '../assets/icons/home.svg'
import { lock } from '../api/access'

async function signOut() {
  try {
    await lock()
  } catch {
    window.alert('Logout belum dikonfirmasi server. Tutup browser dan periksa sesi dari perangkat lain.')
  }
}

const route = useRoute()
const opened = ref(false)
const toggle = ref<HTMLButtonElement>()
const content = ref<HTMLElement>()
const menu = ref<HTMLElement>()
const links = [{ path: '/', meta: { title: 'Home', icon: home } }, ...modules]
const dock = links.filter(link => ['/', '/kits', '/shelves', '/vitals', '/links', '/controls'].includes(link.path))

function closeOutside(event: Event) {
  if (event.target instanceof Element && !event.target.closest('.navigation')) opened.value = false
}

function dismiss() {
  opened.value = false
  toggle.value?.focus()
}

async function move(event: KeyboardEvent) {
  if (!['ArrowDown','ArrowUp','Home','End'].includes(event.key)) return
  event.preventDefault()
  opened.value = true
  await nextTick()
  const items = Array.from(menu.value?.querySelectorAll('a') ?? [])
  const index = items.findIndex(item=>item===document.activeElement)
  const last = items.length-1
  if (event.key==='Home') items[0]?.focus()
  else if (event.key==='End') items[last]?.focus()
  else if (event.key==='ArrowUp') items[index<=0 ? last : index-1]?.focus()
  else items[index===last ? 0 : index+1]?.focus()
}
watch(() => route.path, () => {
  opened.value = false
  content.value?.focus({preventScroll:true})
  window.scrollTo(0,0)
}, {flush:'post'})
watch(() => route.meta.title, title => {
  document.title = `${title ?? 'Home'} · Home Labs`
}, {immediate:true})
document.addEventListener('pointerdown', closeOutside)
document.addEventListener('focusin', closeOutside)
onUnmounted(() => {
  document.removeEventListener('pointerdown', closeOutside)
  document.removeEventListener('focusin', closeOutside)
})
</script>

<template>
  <a class="skip" href="#content" @click.prevent="content?.focus()">Lewati navigasi</a>
  <header>
    <div class="navigation" @keydown.esc="dismiss" @keydown="move">
      <button ref="toggle" aria-controls="menu" :aria-expanded="opened" @click="opened = !opened">
        <span class="hamburger"><i></i><i></i><i></i></span>Home Labs
      </button>
      <nav v-show="opened" ref="menu" id="menu" aria-label="Navigasi utama">
        <RouterLink v-for="{path, meta} in links" :key="path" :to="path" @click="opened = false">
          <img :src="meta.icon" alt="">{{ meta.title }}
        </RouterLink>
      </nav>
    </div>
    <Clock />
    <div class="actions">
      <RouterLink to="/links" aria-label="Network"><Wifi /></RouterLink>
      <button aria-label="Kunci dan keluar" title="Kunci dan keluar" @click="signOut"><LockKeyhole /></button>
    </div>
  </header>
  <main id="content" ref="content" tabindex="-1" :aria-label="String(route.meta.title ?? 'Home')"><slot /></main>
  <footer>
    <nav aria-label="Desktop dock">
      <RouterLink v-for="{path, meta} in dock" :key="path" :to="path" :title="meta.title">
        <img :src="meta.icon" :alt="meta.title">
      </RouterLink>
    </nav>
  </footer>
</template>
