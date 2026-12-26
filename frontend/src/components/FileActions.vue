<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { fileRequest } from '../api/access'
import type { Drive, Entry } from '../api/inventory'
import FilePreview from './FilePreview.vue'

const props = defineProps<{ path: string[]; item?: Entry; drive: Drive }>()
const emit = defineEmits<{ changed: [] }>()
const data = ref<Blob>()
const status = ref('')
const progress = ref(0)
const busy = ref(false)
const uploading = ref(false)
let controller: AbortController | undefined
const verbs: Record<string,string> = { upload: 'Unggah', mkdir: 'Buat folder', rename: 'Ganti nama', copy: 'Salin', move: 'Pindahkan', trash: 'Pindahkan ke sampah' }
onUnmounted(() => controller?.abort())

function upload(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) run('upload', file)
}

async function run(action: string, file?: File) {
  if (busy.value) return
  status.value = ''
  data.value = undefined
  if (file && (!file.size || file.size > 1048576)) {
    status.value = 'Ukuran unggahan harus 1 byte hingga 1 MiB.'
    return
  }
  const [id,...parts] = props.path
  const name = file?.name ?? props.item?.name ?? window.prompt('Nama folder baru')
  if (!name || name.includes('/')) return
  const path = [...parts,name].join('/')
  let target = ''
  if (action === 'rename') {
    const next = window.prompt('Nama baru',name)
    if (!next || next.includes('/')) return
    target = [...parts,next].join('/')
  }
  if (action === 'copy' || action === 'move') {
    target = window.prompt('Tujuan dari root volume, termasuk nama. Contoh: Foto/baru.jpg',path) ?? ''
    if (!target) return
  }
  const bytes = file?.size ?? props.item?.size
  if (verbs[action] && !window.confirm(`${verbs[action]} di ${id}?\n${path}${target ? ' → '+target : ''}\n${bytes != null ? bytes+' byte · ' : ''}Kuota 64 MiB termasuk sampah. Tanpa penimpaan.`)) return
  controller = new AbortController()
  busy.value = true
  uploading.value = !!file
  progress.value = 0
  try {
    const result = await fileRequest(id,action,path,target,file,n => progress.value=n,controller.signal)
    if (action === 'preview') data.value = result
    else if (action === 'download') {
      const link = document.createElement('a')
      link.href = URL.createObjectURL(result)
      link.download = 'download.bin'
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 30000)
    } else emit('changed')
  } catch (error) {
    status.value = error instanceof Error ? error.message : 'Operasi gagal.'
  } finally {
    busy.value = false
    uploading.value = false
  }
}
</script>

<template>
  <div class="file-actions">
    <fieldset :disabled="busy">
      <template v-if="item">
        <template v-if="!item.directory && drive.download">
          <button @click="run('preview')">Pratinjau</button>
          <button @click="run('download')">Unduh</button>
          <button v-if="drive.write" @click="run('copy')">Salin</button>
        </template>
        <template v-if="drive.write && drive.eligible">
          <button @click="run('rename')">Ganti nama</button>
          <button @click="run('move')">Pindahkan</button>
          <button @click="run('trash')">Ke sampah</button>
        </template>
      </template>
      <template v-else>
        <button @click="run('mkdir')">Buat folder</button>
        <label>Unggah (maks. 1 MiB) <input type="file" @change="upload" /></label>
      </template>
    </fieldset>
    <div v-if="uploading">
      <progress :value="progress" max="100" aria-label="Unggahan" /> {{ progress }}%
      <button v-if="progress < 100" @click="controller?.abort()">Batalkan</button>
    </div>
    <p v-else-if="busy" role="status">Memproses…</p>
    <p v-if="status" role="alert">{{ status }}</p>
    <FilePreview v-if="data" :data="data" />
  </div>
</template>

<style scoped>
.file-actions { width: 100%; min-width: 0 }
fieldset { border: 0; display: flex; align-items: center; flex-wrap: wrap; gap: 8px; padding: 0; margin: 0; min-width: 0 }
button { padding: 10px; background: var(--lime); border-radius: 12px }
label, input { max-width: 100%; min-width: 0 }
</style>
