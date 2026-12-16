// Entry of the "charts" chunk (see vite.chunk.config.ts). It carries apexcharts
// and vue3-apexcharts, which the plugin entry loads on demand with
// registry.loadChunk('charts'). Every export here is handed to the host.
export { default as AreaChart } from './AreaChart.vue'
export { default as BarChart } from './BarChart.vue'
export { default as DonutChart } from './DonutChart.vue'
