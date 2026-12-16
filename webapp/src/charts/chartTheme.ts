import type { ComposeOption } from 'echarts/core'
import type { BarSeriesOption, LineSeriesOption, PieSeriesOption } from 'echarts/charts'
import type { GridComponentOption, LegendComponentOption, TooltipComponentOption } from 'echarts/components'

// A minimal, tree-shakable ECharts option type: it names exactly the series and
// components these charts register in chunk.ts, so the compiler flags a missing
// use([...]) registration. Shared by every option builder in options.ts.
export type ECOption = ComposeOption<
  | LineSeriesOption
  | BarSeriesOption
  | PieSeriesOption
  | GridComponentOption
  | TooltipComponentOption
  | LegendComponentOption
>

// This file ships in the "charts" chunk, a separate bundle from the plugin
// entry. It must not import module state (./state): the chunk has its own copy
// of every module, so the registry set by the entry is not visible here. The
// theme comes in as a prop instead.
export type ChartTheme = 'light' | 'dark'

// Same values as app/src/components/Chart/AreaChart.vue in Nginx UI.
export const SERIES_COLORS = ['#ff6385', '#36a3eb']
export const PALETTE = ['#36a3eb', '#ff6385', '#4bc0c0', '#ff9f40', '#9966ff', '#ffcd56', '#c9cbcf', '#2ecc71', '#e67e22', '#8e44ad']

// Number of y-axis ticks the old charts used.
export const Y_TICK_COUNT = 4

export function fontColor(theme: ChartTheme): string {
  // Explicit on both themes: ECharts' default label color is not legible on the
  // light dashboard background.
  return theme === 'dark' ? '#b4b4b4' : '#595959'
}

/** Grid/split-line color, following the Nginx UI dashboard charts. */
export function splitLineColor(theme: ChartTheme): string {
  return theme === 'dark' ? '#303030' : '#f0f0f0'
}

/**
 * Options shared by every chart, following the Nginx UI dashboard charts:
 * transparent background, no animation, tooltip and text colors by theme.
 */
export function baseOptions(theme: ChartTheme): ECOption {
  const font = fontColor(theme)
  return {
    backgroundColor: 'transparent',
    animation: false,
    textStyle: font ? { color: font } : {},
    tooltip: {
      trigger: 'item',
      textStyle: font ? { color: font } : undefined,
    },
    legend: {
      textStyle: font ? { color: font } : undefined,
    },
  }
}
