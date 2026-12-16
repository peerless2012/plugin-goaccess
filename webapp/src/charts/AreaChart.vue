<script setup lang="ts">
// Follows app/src/components/Chart/AreaChart.vue of Nginx UI.
import type { ApexOptions } from 'apexcharts'
import { computed } from 'vue'
import VueApexCharts from 'vue3-apexcharts'
import { baseOptions, fontColor, SERIES_COLORS } from './chartTheme'
import type { ChartTheme } from './chartTheme'

const props = defineProps<{
  series: { name: string, data: [number, number][] }[]
  theme: ChartTheme
  yFormatter?: (value: number) => string
}>()

const options = computed<ApexOptions>(() => {
  const base = baseOptions(props.theme)
  const font = fontColor(props.theme)
  return {
    ...base,
    chart: { ...base.chart, type: 'area' },
    colors: SERIES_COLORS,
    fill: { gradient: { shade: 'light' } },
    stroke: { curve: 'smooth', width: 0 },
    markers: { size: props.series[0]?.data.length === 1 ? 5 : 0 },
    xaxis: {
      type: 'datetime',
      labels: { datetimeUTC: false, style: { colors: font } },
    },
    yaxis: {
      min: 0,
      tickAmount: 4,
      labels: { style: { colors: font }, formatter: props.yFormatter },
    },
  }
})
</script>

<template>
  <!-- Use theme as key to rerender the chart when theme changes, like Nginx UI does. -->
  <VueApexCharts :key="theme" type="area" height="260" :options="options" :series="series" />
</template>
