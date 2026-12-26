<script setup lang="ts">
import { onUnmounted, ref } from 'vue'

const props = defineProps<{desktop?:boolean}>()
const now = ref(new Date())
const timer = setInterval(() => now.value = new Date(), 1000)
const time = new Intl.DateTimeFormat('id-ID', { hour: '2-digit', minute: '2-digit' })
const date = new Intl.DateTimeFormat('id-ID', { weekday: 'long', day: 'numeric', month: 'long' })
const desktopDate = new Intl.DateTimeFormat('en-GB', { weekday:'short', day:'numeric', month:'long' })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <time><strong>{{ props.desktop ? time.format(now).replace('.',':') : time.format(now) }}</strong>{{ props.desktop ? desktopDate.format(now).replace(',','') : date.format(now) }}</time>
</template>
