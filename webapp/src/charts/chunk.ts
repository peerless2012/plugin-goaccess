// Entry of the "charts" chunk (see vite.chunk.config.ts). It carries echarts
// (echarts/core with an on-demand use([...]) registration and the
// CanvasRenderer) and vue-echarts, which the plugin entry loads on demand with
// registry.loadChunk('charts'). Every export here is handed to the host.
//
// Register exactly the charts and components the three option builders in
// options.ts reference, nothing more, so the chunk stays small:
//   LineChart   -> AreaChart (type: 'line' with areaStyle)
//   BarChart    -> BarChart
//   PieChart    -> DonutChart
//   Grid/Tooltip/LegendComponent -> axes, tooltips, the donut legend
//   CanvasRenderer -> canvas output (not the SVG renderer)
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
// Aliased so they do not clash with the BarChart/PieChart component exports below.
import { BarChart as BarChartFeature, LineChart as LineChartFeature, PieChart as PieChartFeature } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'

use([
  CanvasRenderer,
  LineChartFeature,
  BarChartFeature,
  PieChartFeature,
  GridComponent,
  TooltipComponent,
  LegendComponent,
])

export { default as AreaChart } from './AreaChart.vue'
export { default as BarChart } from './BarChart.vue'
export { default as DonutChart } from './DonutChart.vue'
