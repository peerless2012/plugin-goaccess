<script setup lang="ts">
import { computed } from 'vue'
import VChart from 'vue-echarts'
import { donutOption } from './options'
import type { ChartTheme } from './chartTheme'

export interface DonutItem {
  label: string
  value: number
}

const props = defineProps<{
  items: DonutItem[]
  totalLabel: string
  theme: ChartTheme
  formatter?: (value: number) => string
}>()

const option = computed(() => donutOption(props.items, props.totalLabel, props.theme, props.formatter))
</script>

<template>
  <!-- autoresize disposes the ECharts instance and its resize observer on unmount. -->
  <VChart :key="theme" :option="option" autoresize :style="{ width: '100%', height: '260px' }" />
</template>
