<script setup lang="ts">
import fallback from '../assets/icons/container.svg'

defineProps<{ id: string }>()
const logos = import.meta.glob<string>('../assets/logos/*.png', { eager:true, import:'default' })
</script>

<template>
  <img class="app-logo" :src="logos[`../assets/logos/${id}.png`] ?? fallback" alt="" draggable="false">
</template>

<style scoped>
.app-logo { display:block; flex:none; object-fit:contain; width:var(--logo,32px); height:var(--logo,32px) }
</style>
