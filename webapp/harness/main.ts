// Local stand-in for the Nginx UI host: installs window.NginxUI with the same
// shared libraries, loads the built plugin bundle and renders its route.
// Development only, never packaged.
import * as vue from 'vue'
import * as antdvNext from 'antdv-next'
import * as echartsCore from 'echarts/core'
import * as echartsCharts from 'echarts/charts'
import * as echartsComponents from 'echarts/components'
import * as echartsRenderers from 'echarts/renderers'
import * as vueEcharts from 'vue-echarts'

const params = new URLSearchParams(location.search)
const theme = params.get('theme') === 'dark' ? 'dark' : 'light'
const locale = params.get('locale') ?? 'zh_CN'
if (theme === 'dark') document.body.classList.add('dark')

const errorsEl = document.getElementById('errors')!
function report(prefix: string, err: unknown) {
  const text = err instanceof Error ? `${err.message}\n${err.stack ?? ''}` : String(err)
  errorsEl.textContent += `[${prefix}] ${text}\n`
  console.error(`[harness ${prefix}]`, text)
}
window.addEventListener('error', e => report('window', e.error ?? e.message))
window.addEventListener('unhandledrejection', e => report('promise', e.reason))

let routeComponent: unknown = null

// In-memory stand-in for the stored daily statistics: 90 synthetic days.
// Clearing only empties this array, so no real data is ever touched.
const pad = (n: number) => String(n).padStart(2, '0')
const dayKey = (d: Date) => `${d.getFullYear()}${pad(d.getMonth() + 1)}${pad(d.getDate())}`
const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const reportDate = (d: Date) => `${pad(d.getDate())}/${MON[d.getMonth()]}/${d.getFullYear()}`
function synthDays() {
  const out: { day: Date, hits: number, visitors: number }[] = []
  for (let i = 89; i >= 0; i--) {
    const day = new Date()
    day.setDate(day.getDate() - i)
    out.push({ day, hits: 800 + ((i * 137) % 400), visitors: 200 + ((i * 53) % 120) })
  }
  return out
}
let stored = synthDays()

function buildReport(base: any, days: number) {
  const rows = stored.slice(-days)
  const hits = rows.reduce((n, r) => n + r.hits, 0)
  const visitors = rows.reduce((n, r) => n + r.visitors, 0)
  const scale = base.general.valid_requests ? hits / base.general.valid_requests : 0
  const out = JSON.parse(JSON.stringify(base))
  out.general = {
    ...out.general,
    start_date: rows.length ? reportDate(rows[0].day) : '',
    end_date: rows.length ? reportDate(rows[rows.length - 1].day) : '',
    total_requests: hits, valid_requests: hits, unique_visitors: visitors,
  }
  out.panels.visitors = {
    total: rows.length,
    items: rows.map(r => ({ data: dayKey(r.day), hits: r.hits, hits_percent: 0, visitors: r.visitors, visitors_percent: 0, bytes: 0 })),
  }
  for (const name of ['requests', 'hosts', 'browsers', 'os', 'status_codes']) {
    for (const it of out.panels[name]?.items ?? []) {
      it.hits = Math.round(it.hits * scale)
      it.visitors = Math.round(it.visitors * scale)
    }
  }
  return out
}

const http = {
  async get(url: string, opts?: { params?: Record<string, unknown> }) {
    if (url === '/status')
      return { data: { goaccess: { found: true, version: '1.9.4', supported: true } }, headers: {} }
    if (url === '/logs')
      return { data: { logs: [{ id: 'abc', name: 'default', path: '/var/log/nginx/access.log', size: 1, mtime: '', source: 'default' }] }, headers: {} }
    if (url === '/report') {
      const res = await fetch('/report.json')
      const days = Number(opts?.params?.days ?? 7)
      return { data: buildReport(await res.json(), days), headers: { 'x-report-generated-at': new Date().toISOString() } }
    }
    if (url === '/data') {
      const logs = stored.length
        ? [{ id: 'abc', days: stored.length, bytes: stored.length * 40000, first: dayKey(stored[0].day), last: dayKey(stored[stored.length - 1].day) }]
        : []
      return { data: { retention_days: 90, days: stored.length, bytes: stored.length * 40000, logs }, headers: {} }
    }
    throw new Error(`unexpected GET ${url}`)
  },
  async post(url: string, _body: unknown, opts?: { params?: Record<string, unknown> }) {
    if (url === '/data/clear') {
      console.info('[harness] clear', opts?.params)
      const n = stored.length
      stored = []
      return { data: { removed_days: n }, headers: {} }
    }
    throw new Error(`unexpected POST ${url}`)
  },
}

// Chunk loading as the host does it: add the chunk script, which calls
// registerChunk while it runs.
const chunkWaiters = new Map<string, (exports: Record<string, unknown>) => void>()
function loadChunk(name: string): Promise<Record<string, unknown>> {
  return new Promise((resolve, reject) => {
    chunkWaiters.set(name, resolve)
    const el = document.createElement('script')
    el.src = `/plugin/chunks/${name}.js`
    el.onerror = () => reject(new Error(`failed to load chunk ${name}`))
    document.body.appendChild(el)
  })
}

;(window as any).NginxUI = {
  version: 'harness',
  registerChunk(_id: string, name: string, exports: Record<string, unknown>) {
    chunkWaiters.get(name)?.(exports)
  },
  shared: {
    vue,
    antdvNext,
    versions: { vue: vue.version, 'antdv-next': '1.8.5' },
    // Stand-in for the host's shared ECharts; the real object appears on
    // window.NginxUI.shared.echarts once loadEcharts() resolves.
    async loadEcharts() {
      const echarts = {
        core: echartsCore,
        charts: echartsCharts,
        components: echartsComponents,
        renderers: echartsRenderers,
        vueEcharts,
      }
      ;(window as any).NginxUI.shared.echarts = echarts
      return echarts
    },
  },
  registerPlugin(id: string, def: { setup: (r: unknown) => void }) {
    def.setup({
      registerRoute(route: { component: unknown }) { routeComponent = route.component },
      registerTranslations() {},
      registerSlot() {},
      registerSettingsPanel() {},
      http,
      loadChunk,
      manifest: { id },
      host: vue.readonly(vue.reactive({ theme, locale, nodeId: 0, username: 'admin' })),
    })
  },
}

const script = document.createElement('script')
script.src = '/plugin/main.js'
script.onload = () => {
  if (!routeComponent) {
    report('harness', 'bundle did not register a route')
    return
  }
  const app = vue.createApp({
    render: () => vue.h(antdvNext.ConfigProvider as any, {
      theme: { algorithm: theme === 'dark' ? antdvNext.theme.darkAlgorithm : antdvNext.theme.defaultAlgorithm },
    }, () => vue.h(routeComponent as any)),
  })
  app.config.errorHandler = (err, _vm, info) => report(`vue ${info}`, err)
  app.config.warnHandler = (msg, _vm, trace) => {
    errorsEl.textContent += `[vue warn] ${msg}${trace}\n`
  }
  app.mount('#app')
}
script.onerror = () => report('harness', 'failed to load /plugin/main.js')
document.body.appendChild(script)
