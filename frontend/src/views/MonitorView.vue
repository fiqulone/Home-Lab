<script setup lang="ts">
import LivePulse from '../components/LivePulse.vue'
import Drives from '../components/Drives.vue'
</script>

<template>
  <div class="monitor">
    <h1>Monitor</h1>
    <LivePulse />
    <Drives />
  </div>
</template>

<style scoped>
.monitor { max-width: 1280px; margin: auto; padding: 0 clamp(14px,4vw,48px) }
.monitor :deep(.pulse) { grid-template-columns: repeat(3,minmax(0,1fr)); background:transparent; box-shadow:none; border:0; padding:0 }
.monitor :deep(.pulse div) { display:flex; flex-direction:column; min-width:0; padding:12px; border-top:0 }
.monitor :deep(.pulse div+div) { border-left:1px solid var(--line) }
.monitor :deep(.pulse svg) { height:clamp(45px,8vw,110px); margin-top:12px }
.monitor :deep(.pulse strong) { font-size:clamp(23px,3.5vw,48px) }
.monitor :deep(.pulse small) { overflow-wrap:anywhere }
.monitor :deep(.drives > div) { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,220px),1fr)); gap:16px }
.monitor :deep(.drive) { background:var(--glass); border:1px solid var(--line); border-radius:16px; padding:18px }
@media(max-width:480px) {
  .monitor :deep(.pulse div) { padding:6px }
  .monitor :deep(.pulse) { gap:2px }
}
</style>
