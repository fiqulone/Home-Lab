<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import worker from 'pdfjs-dist/build/pdf.worker.min.mjs?url'

const props = defineProps<{ data: Blob }>()
const url = URL.createObjectURL(props.data)
const text = ref('')
const error = ref('')
const canvas = ref<HTMLCanvasElement>()
let dispose: (() => void) | undefined

onMounted(async () => {
  try {
    if (props.data.type.startsWith('text/plain')) text.value = await props.data.text()
    if (props.data.type !== 'application/pdf') return
    const pdf = await import('pdfjs-dist')
    pdf.GlobalWorkerOptions.workerSrc = worker
    const bytes = await props.data.arrayBuffer()
    if (!canvas.value) return
    const task = pdf.getDocument({ data: bytes, disableFontFace: true, useWasm: false, maxImageSize: 4000000 })
    dispose = () => task.destroy()
    const page = await (await task.promise).getPage(1)
    const box = page.getViewport({ scale: 1 })
    const view = page.getViewport({ scale: Math.min(2, 1200 / box.width, 1600 / box.height) })
    const el = canvas.value
    if (!el) return
    el.width = view.width
    el.height = view.height
    await page.render({ canvas: el, viewport: view }).promise
  } catch {
    error.value = 'Pratinjau tidak dapat ditampilkan.'
  }
})
onUnmounted(() => {
  dispose?.()
  URL.revokeObjectURL(url)
})
</script>

<template>
  <div class="preview">
    <p v-if="error" role="alert">{{ error }}</p>
    <pre v-else-if="data.type.startsWith('text/plain')">{{ text }}</pre>
    <template v-else-if="data.type === 'application/pdf'">
      <p>Halaman pertama</p>
      <canvas ref="canvas" />
    </template>
    <img v-else-if="['image/png','image/jpeg'].includes(data.type)" :src="url" alt="Pratinjau" @error="error='Gambar tidak valid.'" />
    <video v-else-if="data.type.startsWith('video/')" :src="url" controls @error="error='Video tidak didukung.'" />
    <audio v-else-if="data.type.startsWith('audio/') || data.type === 'application/ogg'" :src="url" controls @error="error='Audio tidak didukung.'" />
  </div>
</template>

<style scoped>
.preview { width: 100%; max-height: 60vh; overflow: auto }
canvas, img, audio, video { max-width: 100% }
pre { white-space: pre-wrap; overflow-wrap: anywhere }
</style>
