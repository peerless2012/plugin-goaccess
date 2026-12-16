<script setup lang="ts">
import type { ApexOptions } from 'apexcharts'
import { computed } from 'vue'
import VueApexCharts from 'vue3-apexcharts'
import { baseOptions, fontColor, SERIES_COLORS } from './chartTheme'
import type { ChartTheme } from './chartTheme'

const props = defineProps<{
  categories: string[]
  series: { name: string, data: number[] }[]
  theme: ChartTheme
  yFormatter?: (value: number) => string
}>()

const options = computed<ApexOptions>(() => {
  const base = baseOptions(props.theme)
  const font = fontColor(props.theme)
  return {
    ...base,
    chart: { ...base.chart, type: 'bar' },
    colors: SERIES_COLORS,
    plotOptions: { bar: { columnWidth: '60%', borderRadius: 2 } },
    xaxis: {
      categories: props.categories,
      labels: { style: { colors: font } },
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
  <VueApexCharts :key="theme" type="bar" height="260" :options="options" :series="series" />
</template>
