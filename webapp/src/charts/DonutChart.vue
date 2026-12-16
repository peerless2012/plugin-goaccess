<script setup lang="ts">
import type { ApexOptions } from 'apexcharts'
import { computed } from 'vue'
import VueApexCharts from 'vue3-apexcharts'
import { baseOptions, fontColor, PALETTE } from './chartTheme'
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

const series = computed(() => props.items.map(i => i.value))

const options = computed<ApexOptions>(() => {
  const base = baseOptions(props.theme)
  const font = fontColor(props.theme)
  const format = props.formatter ?? ((v: number) => String(v))
  return {
    ...base,
    chart: { ...base.chart, type: 'donut' },
    colors: PALETTE,
    labels: props.items.map(i => i.label),
    stroke: { width: 0 },
    legend: { ...base.legend, position: 'bottom' },
    tooltip: { ...base.tooltip, y: { formatter: format } },
    plotOptions: {
      pie: {
        donut: {
          size: '68%',
          labels: {
            show: true,
            name: { color: font },
            value: { color: font, formatter: v => format(Number(v)) },
            total: {
              show: true,
              label: props.totalLabel,
              color: font,
              formatter: w => format(w.globals.seriesTotals.reduce((a: number, b: number) => a + b, 0)),
            },
          },
        },
      },
    },
  }
})
</script>

<template>
  <VueApexCharts :key="theme" type="donut" height="280" :options="options" :series="series" />
</template>
