<script setup lang="ts">
import LivePulse from '../components/LivePulse.vue'
import Drives from '../components/Drives.vue'
</script>

<template>
  <div class="monitor">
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
.monitor :deep(.drives) { border-top:1px solid var(--line); padding:12px 0 }
.monitor :deep(.inventory > div) { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:16px }
.monitor :deep(.drive) { border:0; flex-direction:column; text-align:center; padding:12px; gap:8px }
.monitor :deep(.drive div) { flex:auto; width:100% }
.monitor :deep(.pulse div svg) { order:1 }
.monitor :deep(.pulse div small) { order:2 }
@media(max-width:680px) {
  .monitor :deep(.inventory > div) { grid-template-columns:repeat(2,minmax(0,1fr)) }
  .monitor :deep(.drive) { padding:4px }
}
@media(max-width:480px) {
  .monitor :deep(.pulse div) { padding:6px }
  .monitor :deep(.pulse) { gap:2px }
}
</style>
