import type { ApexOptions } from 'apexcharts'

// This file ships in the "charts" chunk, a separate bundle from the plugin
// entry. It must not import module state (./state): the chunk has its own copy
// of every module, so the registry set by the entry is not visible here. The
// theme comes in as a prop instead.
export type ChartTheme = 'light' | 'dark'

// Same values as app/src/components/Chart/AreaChart.vue in Nginx UI.
export const SERIES_COLORS = ['#ff6385', '#36a3eb']
export const PALETTE = ['#36a3eb', '#ff6385', '#4bc0c0', '#ff9f40', '#9966ff', '#ffcd56', '#c9cbcf', '#2ecc71', '#e67e22', '#8e44ad']

export function fontColor(theme: ChartTheme): string | undefined {
  return theme === 'dark' ? '#b4b4b4' : undefined
}

/** Options shared by every chart, following the Nginx UI dashboard charts. */
export function baseOptions(theme: ChartTheme): ApexOptions {
  const dark = theme === 'dark'
  return {
    chart: {
      background: 'transparent',
      zoom: { enabled: false },
      animations: { enabled: false },
      toolbar: { show: false },
    },
    theme: { mode: dark ? 'dark' : 'light' },
    grid: { borderColor: dark ? '#303030' : '#f0f0f0' },
    dataLabels: { enabled: false },
    tooltip: { theme: dark ? 'dark' : 'light' },
    legend: {
      labels: { colors: fontColor(theme) },
      onItemClick: { toggleDataSeries: false },
      onItemHover: { highlightDataSeries: false },
    },
  }
}
