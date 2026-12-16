<script setup lang="ts">
import { computed } from 'vue'
import VChart from 'vue-echarts'
import { barOption } from './options'
import type { ChartTheme } from './chartTheme'

const props = defineProps<{
  categories: string[]
  series: { name: string, data: number[] }[]
  theme: ChartTheme
  yFormatter?: (value: number) => string
}>()

const option = computed(() => barOption(props.categories, props.series, props.theme, props.yFormatter))
</script>

<template>
  <!-- autoresize disposes the ECharts instance and its resize observer on unmount. -->
  <VChart :key="theme" :option="option" autoresize :style="{ width: '100%', height: '260px' }" />
</template>
