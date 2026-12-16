// Local stand-in for the Nginx UI host: installs window.NginxUI with the same
// shared libraries, loads the built plugin bundle and renders its route.
// Development only, never packaged.
import * as vue from 'vue'
import * as antdvNext from 'antdv-next'
import HostApexCharts from 'apexcharts'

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

const http = {
  async get(url: string) {
    if (url === '/status')
      return { data: { goaccess: { found: true, version: '1.9.4', supported: true } }, headers: {} }
    if (url === '/logs')
      return { data: { logs: [{ id: 'abc', name: 'default', path: '/var/log/nginx/access.log', size: 1, mtime: '', source: 'default' }] }, headers: {} }
    if (url === '/report') {
      const res = await fetch('/report.json')
      return { data: await res.json(), headers: { 'x-report-generated-at': new Date().toISOString() } }
    }
    throw new Error(`unexpected GET ${url}`)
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

// Nginx UI bundles its own ApexCharts 8 for the dashboard. Render one chart
// with a separate copy first, so the plugin runs beside it as on the host.
const hostChartEl = document.createElement('div')
hostChartEl.style.cssText = 'width:300px;height:120px;position:absolute;left:-9999px'
document.body.appendChild(hostChartEl)
void new HostApexCharts(hostChartEl, { chart: { type: 'area', height: 120 }, series: [{ name: 'host', data: [1, 3, 2] }] }).render()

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
