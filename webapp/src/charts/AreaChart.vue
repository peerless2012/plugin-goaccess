<script setup lang="ts">
// Follows app/src/components/Chart/AreaChart.vue of Nginx UI.
import { computed } from 'vue'
import VChart from 'vue-echarts'
import { areaOption } from './options'
import type { ChartTheme } from './chartTheme'

const props = defineProps<{
  series: { name: string, data: [number, number][] }[]
  theme: ChartTheme
  yFormatter?: (value: number) => string
}>()

const option = computed(() => areaOption(props.series, props.theme, props.yFormatter))
</script>

<template>
  <!-- Use theme as key to rerender the chart when theme changes, like Nginx UI does.
       autoresize wires an internal ResizeObserver and disposes the ECharts
       instance plus that observer on unmount, so there is no manual cleanup. -->
  <VChart :key="theme" :option="option" autoresize :style="{ width: '100%', height: '260px' }" />
</template>
