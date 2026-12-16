import { defineAsyncComponent } from 'vue'
import { getRegistry } from '../state'

export const CHART_CHUNK = 'charts'

// Type only, nothing from the chunk is bundled into the entry.
type ChartsModule = typeof import('./chunk')

let pending: Promise<ChartsModule> | null = null

function loadCharts(): Promise<ChartsModule> {
  if (!pending) {
    const load = getRegistry().loadChunk
    if (!load) {
      return Promise.reject(new Error('This Nginx UI version does not support plugin chunks (3.1.0 or newer is required).'))
    }
    pending = load<ChartsModule>(CHART_CHUNK).catch((err) => {
      pending = null // let the next render try again
      throw err
    })
  }
  return pending
}

export const AreaChart = defineAsyncComponent(() => loadCharts().then(m => m.AreaChart))
export const BarChart = defineAsyncComponent(() => loadCharts().then(m => m.BarChart))
export const DonutChart = defineAsyncComponent(() => loadCharts().then(m => m.DonutChart))
