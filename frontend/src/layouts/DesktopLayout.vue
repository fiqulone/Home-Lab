<script setup lang="ts">
import { ref, watch, onUnmounted, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { LockKeyhole, Wifi, RefreshCw } from '@lucide/vue'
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
const hostname = location.hostname
const revision = ref(0)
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
  <header class="desktop">
    <div class="navigation" @keydown.esc="dismiss" @keydown="move">
      <button ref="toggle" aria-label="Home Labs" aria-controls="menu" :aria-expanded="opened" @click="opened = !opened">
        <span class="hamburger"><i></i><i></i><i></i></span><span v-if="route.meta.title" class="module-name">{{ route.meta.title }}</span>
      </button>
      <nav v-show="opened" ref="menu" id="menu" aria-label="Navigasi utama">
        <div class="menu-title">Home Labs <small>{{ hostname }}</small></div>
        <template v-for="{path, meta} in links" :key="path">
          <small v-if="path==='/' || path==='/capsules'">{{ path==='/'?'Workspace':'System' }}</small>
          <RouterLink :to="path" @click="opened = false">
            <img :src="meta.icon" alt="">{{ meta.title }}
          </RouterLink>
        </template>
        <button class="lock" @click="signOut"><LockKeyhole/>Lock Dashboard</button>
      </nav>
    </div>
    <Clock desktop />
    <div class="actions">
      <span class="host">{{ hostname }}</span>
      <button :aria-label="route.path==='/'?'Muat ulang dashboard':'Muat ulang halaman'" title="Muat ulang" @click="revision++"><RefreshCw /></button>
      <RouterLink to="/links" aria-label="Network"><Wifi /></RouterLink>
      <button aria-label="Kunci dan keluar" title="Kunci dan keluar" @click="signOut"><LockKeyhole /></button>
    </div>
  </header>
  <main id="content" ref="content" :class="{module:route.path!=='/'}" tabindex="-1" :aria-label="String(route.meta.title ?? 'Home')"><slot :key="revision" /></main>
  <footer class="desktopDock">
    <nav aria-label="Desktop dock">
      <RouterLink v-for="{path, meta} in dock" :key="path" :to="path" :title="meta.title">
        <img :src="meta.icon" :alt="meta.title">
      </RouterLink>
    </nav>
  </footer>
</template>

<style scoped>
#app > .desktop { padding:0 24px; height:90px }
.desktop .navigation button { width:44px; justify-content:center }
.module-name { position:absolute; left:80px; font-size:12px; font-weight:500; color:#647558 }
#menu { width:min(254px,calc(100vw - 24px)); padding:10px; background:#fcfdf9; font-weight:700; font-size:12px; gap:0; max-height:calc(100dvh - 68px); z-index:10 }
#menu .menu-title { display:flex; justify-content:space-between; align-items:center; font-size:14px; border-bottom:1px solid var(--line); padding:8px 9px 15px }
#menu small { color:#728468; font-size:10px }
#menu > small { padding:10px 10px 7px }
#menu a { padding:7px 10px; min-height:37px }
#menu a:hover { background:#eff5e6 }
#menu img { width:21px; height:21px }
#menu a.router-link-exact-active { color:#a74b11 }
#menu a.router-link-exact-active::after { content:''; width:6px; height:6px; background:#ef8733; border-radius:50%; margin-left:auto }
#app #menu .lock { width:100%; padding:10px; margin-top:8px; justify-content:flex-start; border-top:1px solid var(--line); color:#526c3d; font-size:12px }
.desktop .hamburger { gap:5px }
.desktop .hamburger i { width:22px; background:#4b704c; border-radius:4px }
.desktop .hamburger i:nth-child(2) { width:16px; background:#db812e }
.desktop time { display:grid; top:23px; font-size:10px; color:#748768 }
.desktop :deep(time strong) { color:#253429; font-size:20px; line-height:1.15; letter-spacing:-.8px }
.desktop .actions,.host { background:#ffffffcf; border:1px solid #dbe6d2; border-radius:17px; color:#607657 }
.desktop .actions { position:relative; gap:0; padding:1px 3px; box-shadow:0 5px 14px #31492308 }
#app .desktop .actions :is(a,button) { justify-content:center; width:37px; height:38px; min-height:0; border:0; background:none; box-shadow:none; border-radius:12px }
#app .desktop .actions :is(a,button):hover { background:var(--lime) }
.desktop .actions svg { width:18px }
.host { position:absolute; right:calc(100% + 12px); display:flex; align-items:center; gap:7px; font-weight:700; font-size:11px; padding:9px 13px; color:#476b28 }
.host::before { content:""; width:7px; height:7px; border-radius:50%; background:#83a933 }
#app > .desktopDock { padding:10px 0 max(12px,env(safe-area-inset-bottom)); pointer-events:none; z-index:1 }
.desktopDock nav { pointer-events:auto; box-shadow:0 5px 22px #26382a12 }
.desktopDock a:nth-child(4) { margin-left:15px }
.desktopDock a:nth-child(4)::before { content:""; position:absolute; left:-12px; height:27px; border-left:1px solid var(--line) }
@media(max-width:680px) {
  #app > .desktop { min-height:70px; height:70px; padding:0 12px }
  .desktop .navigation button { width:38px }
  .desktop time { top:20px; font-size:9px }
  .desktop :deep(time strong) { font-size:16px }
  .host,.module-name { display:none }
  #app .desktop .actions :is(a,button) { width:27px; height:32px }
  .desktop .actions { border-radius:13px }
  .desktop .actions svg { width:16px }
  .desktopDock a:nth-child(4) { margin-left:10px }
  .desktopDock a:nth-child(4)::before { left:-8px }
  #app > .desktopDock { padding-bottom:max(8px,env(safe-area-inset-bottom)) }
}
@media(prefers-reduced-motion:no-preference) {
  .desktopDock img { transition:transform .26s cubic-bezier(.2,.9,.3,1.5) }
  .desktopDock a:is(:hover,:focus-visible) img { transform:translateY(-5px) scale(1.22) }
  .desktopDock a:active img { transform:scale(.95) }
  .desktop #menu { animation:unfold .18s ease-out; transform-origin:top left }
}
@keyframes unfold { from { opacity:0; transform:scale(.95) translateY(-5px) } }
</style>
