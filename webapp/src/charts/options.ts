// Pure ECharts option builders for the three chart components. They take props
// only (no Vue, no module state) so they are easy to reason about and test, and
// carry all the visual intent the old chart options used to hold. Colors,
// fonts, axis steps and units follow the Nginx UI dashboard charts.
import {
  baseOptions,
  fontColor,
  PALETTE,
  SERIES_COLORS,
  splitLineColor,
  Y_TICK_COUNT,
} from './chartTheme'
import type { ChartTheme, ECOption } from './chartTheme'

export interface AreaSeries {
  name: string
  data: [number, number][]
}

export interface BarSeries {
  name: string
  data: number[]
}

export interface DonutDatum {
  label: string
  value: number
}

type Formatter = (value: number) => string

/** Area chart: datetime x-axis in local time, min 0, ~4 y ticks, smooth filled areas. */
export function areaOption(
  series: AreaSeries[],
  theme: ChartTheme,
  yFormatter?: Formatter,
): ECOption {
  const base = baseOptions(theme)
  const font = fontColor(theme)
  const line = splitLineColor(theme)
  // Mirror the old markers.size logic: show a symbol only when a series is a
  // single point, so a one-point range is still visible.
  const singlePoint = series[0]?.data.length === 1
  const multi = series.length > 1
  return {
    ...base,
    color: SERIES_COLORS,
    tooltip: {
      ...(base.tooltip as object),
      trigger: 'axis',
      valueFormatter: yFormatter
        ? (v) => yFormatter(Number(v))
        : undefined,
    },
    // With more than one series a top legend shows; reserve room for it.
    legend: multi
      ? { ...(base.legend as object), bottom: 0 }
      : { show: false },
    grid: { left: 8, right: 8, top: 16, bottom: multi ? 28 : 0, containLabel: true },
    xAxis: {
      type: 'time',
      axisLabel: { color: font, hideOverlap: true },
      axisLine: { lineStyle: { color: line } },
      splitLine: { show: false },
    },
    yAxis: {
      type: 'value',
      min: 0,
      splitNumber: Y_TICK_COUNT,
      axisLabel: {
        color: font,
        formatter: yFormatter ? (v: number) => yFormatter(v) : undefined,
      },
      splitLine: { lineStyle: { color: line } },
    },
    series: series.map((s) => ({
      name: s.name,
      type: 'line',
      smooth: true,
      showSymbol: singlePoint,
      symbolSize: singlePoint ? 5 : 0,
      areaStyle: { opacity: 0.25 },
      lineStyle: { width: 0 },
      data: s.data,
    })),
  }
}

/** Bar chart: category x-axis, min 0, ~4 y ticks, ~60% bar width, small radius. */
export function barOption(
  categories: string[],
  series: BarSeries[],
  theme: ChartTheme,
  yFormatter?: Formatter,
): ECOption {
  const base = baseOptions(theme)
  const font = fontColor(theme)
  const line = splitLineColor(theme)
  const multi = series.length > 1
  return {
    ...base,
    color: SERIES_COLORS,
    tooltip: {
      ...(base.tooltip as object),
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      valueFormatter: yFormatter
        ? (v) => yFormatter(Number(v))
        : undefined,
    },
    legend: multi
      ? { ...(base.legend as object), bottom: 0 }
      : { show: false },
    grid: { left: 16, right: 24, top: 16, bottom: multi ? 28 : 0, containLabel: true },
    xAxis: {
      type: 'category',
      data: categories,
      // Keep a half-band gap at both ends so the first/last bars are not clipped.
      boundaryGap: true,
      axisLabel: { color: font, hideOverlap: true },
      axisLine: { lineStyle: { color: line } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      min: 0,
      splitNumber: Y_TICK_COUNT,
      axisLabel: {
        color: font,
        formatter: yFormatter ? (v: number) => yFormatter(v) : undefined,
      },
      splitLine: { lineStyle: { color: line } },
    },
    series: series.map((s) => ({
      name: s.name,
      type: 'bar',
      // Let ECharts share each category band between the series. A fixed
      // barWidth per series would exceed the band when there are two, pushing
      // the first/last bars past the grid edge. Cap the width and leave a gap
      // between category groups instead.
      barMaxWidth: 18,
      barCategoryGap: '30%',
      // Round only the top corners, like the old ApexCharts bars.
      itemStyle: { borderRadius: [4, 4, 0, 0] },
      data: s.data,
    })),
  }
}

/** Donut chart: pie with a hole (~68% of the old donut), center total label, bottom legend. */
export function donutOption(
  items: DonutDatum[],
  totalLabel: string,
  theme: ChartTheme,
  formatter?: Formatter,
): ECOption {
  const base = baseOptions(theme)
  const font = fontColor(theme)
  const format = formatter ?? ((v: number) => String(v))
  const total = items.reduce((a, b) => a + b.value, 0)
  return {
    ...base,
    color: PALETTE,
    tooltip: {
      ...(base.tooltip as object),
      trigger: 'item',
      valueFormatter: (v) => format(Number(v)),
    },
    legend: {
      ...(base.legend as object),
      type: 'scroll',
      bottom: 0,
      textStyle: font ? { color: font } : undefined,
    },
    // Lift the ring a little so the bottom legend has room; keep the old hole.
    series: [
      {
        type: 'pie',
        radius: ['58%', '78%'],
        center: ['50%', '40%'],
        avoidLabelOverlap: true,
        label: {
          show: true,
          position: 'center',
          formatter: `${totalLabel}\n${format(total)}`,
          color: font,
        },
        emphasis: {
          label: { show: true },
        },
        labelLine: { show: false },
        data: items.map((i) => ({ name: i.label, value: i.value })),
      },
    ],
  }
}
