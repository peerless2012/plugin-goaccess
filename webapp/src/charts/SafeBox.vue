<script setup lang="ts">
import { onErrorCaptured, ref } from 'vue'

// Keeps a failing chart from breaking the rest of the page.
defineProps<{ fallback: string }>()

const failed = ref(false)

onErrorCaptured((err) => {
  failed.value = true
  console.error('[io.github.peerless2012.goaccess] chart failed:', err)
  return false
})
</script>

<template>
  <div v-if="failed" class="io-goaccess-safe-fallback">{{ fallback }}</div>
  <slot v-else />
</template>

<style scoped>
.io-goaccess-safe-fallback {
  padding: 48px 0;
  text-align: center;
  color: var(--ant-color-text-secondary, #8c8c8c);
}
</style>
