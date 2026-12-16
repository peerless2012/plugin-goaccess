<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Alert, Button, Card, Col, Empty, Row, Select, Space, Spin, Table, Tabs } from 'antdv-next'
import { AreaChart, BarChart, DonutChart } from './charts/loader'
import type { DonutItem } from './charts/DonutChart.vue'
import SafeBox from './charts/SafeBox.vue'
import { chartLabel, formatBytes, formatNumber, formatPercent, formatReportDate, formatStamp, parseDay } from './format'
import { getRegistry, t } from './state'
import type { ApiError, GoaccessStatus, LogEntry, LogsResponse, PanelItem, StatusResponse, Summary } from './types'

const STORAGE_KEY = 'io.github.peerless2012.goaccess:last-log'

const logs = ref<LogEntry[]>([])
const selected = ref<string | undefined>(undefined)
const goaccess = ref<GoaccessStatus | null>(null)
const summary = ref<Summary | null>(null)
const generatedAt = ref('')
const loading = ref(false)
const error = ref('')
const activeTab = ref('requests')
let requestSeq = 0

const theme = computed(() => getRegistry().host.theme)
const ready = computed(() => goaccess.value?.found === true)
const options = computed(() => logs.value.map(l => ({ label: l.name, value: l.id })))

// ---------- data loading ----------

function parseApiError(data: unknown): ApiError | null {
  if (data && typeof data === 'object' && 'error' in data) return data as ApiError
  return null
}

function messageFor(err: unknown): string {
  const data = (err as { response?: { data?: unknown } })?.response?.data
  switch (parseApiError(data)?.error) {
    case 'invalid_log':
      return t('Unknown log.')
    case 'empty_log':
      return t('The log file is empty.')
    case 'goaccess_missing':
      return t('goaccess is not installed.')
    case 'timeout':
      return t('Report generation timed out. Raise the timeout in the plugin settings.')
    case 'goaccess_failed':
      return t('goaccess failed. Check that the log format setting matches the nginx log format.')
    default:
      return t('Could not load the report.')
  }
}

async function loadReport(refresh: boolean) {
  if (!selected.value || !ready.value) return
  const seq = ++requestSeq
  loading.value = true
  error.value = ''
  try {
    const res = await getRegistry().http.get<Summary>('/report', {
      params: { log: selected.value, refresh: refresh ? 1 : 0 },
      timeout: 0,
    })
    if (seq !== requestSeq) return
    summary.value = res.data
    const stamp = res.headers['x-report-generated-at']
    generatedAt.value = typeof stamp === 'string' ? formatStamp(stamp, getRegistry().host.locale) : ''
  } catch (err) {
    if (seq !== requestSeq) return
    summary.value = null
    generatedAt.value = ''
    error.value = messageFor(err)
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

async function init() {
  const http = getRegistry().http
  try {
    const status = await http.get<StatusResponse>('/status')
    goaccess.value = status.data.goaccess
  } catch {
    goaccess.value = { found: false, supported: true }
  }
  if (!ready.value) return
  try {
    const res = await http.get<LogsResponse>('/logs')
    logs.value = res.data.logs ?? []
  } catch {
    error.value = t('Could not load the log list.')
    return
  }
  const last = localStorage.getItem(STORAGE_KEY)
  selected.value = logs.value.find(l => l.id === last)?.id ?? logs.value[0]?.id
}

watch(selected, (id) => {
  if (id) localStorage.setItem(STORAGE_KEY, id)
  void loadReport(false)
})

onMounted(() => void init())

// ---------- overview ----------

function items(name: string): PanelItem[] {
  return summary.value?.panels[name]?.items ?? []
}

const stats = computed(() => {
  const g = summary.value?.general
  if (!g) return []
  const rows: { label: string, value: string, wide?: boolean }[] = [
    { label: t('Total Requests'), value: formatNumber(g.total_requests) },
    { label: t('Valid Requests'), value: formatNumber(g.valid_requests) },
    { label: t('Failed Requests'), value: formatNumber(g.failed_requests) },
    { label: t('Unique Visitors'), value: formatNumber(g.unique_visitors) },
    { label: t('Requested Files'), value: formatNumber(g.unique_files) },
    { label: t('Static Files'), value: formatNumber(g.unique_static_files) },
    { label: t('Not Found'), value: formatNumber(g.unique_not_found) },
    { label: t('Referrers'), value: formatNumber(g.unique_referrers) },
    { label: t('Excluded Hits'), value: formatNumber(g.excluded_hits) },
    { label: t('Log Size'), value: formatBytes(g.log_size) },
    { label: t('Bandwidth'), value: formatBytes(g.bandwidth) },
    { label: t('Log Parsing Time'), value: `${g.generation_time}s` },
  ]
  // Longer text values take a wider cell.
  if (dateRange.value) rows.push({ label: t('Date Range'), value: dateRange.value, wide: true })
  if (generatedAt.value) rows.push({ label: t('Updated At'), value: generatedAt.value, wide: true })
  return rows
})

const dateRange = computed(() => {
  const g = summary.value?.general
  if (!g?.start_date) return ''
  const locale = getRegistry().host.locale
  const start = formatReportDate(g.start_date, locale)
  const end = formatReportDate(g.end_date, locale)
  return start === end ? start : `${start} – ${end}`
})

// ---------- charts ----------

const visitorsSeries = computed(() => {
  const rows = items('visitors')
    .map(i => ({ day: parseDay(i.data), hits: i.hits, visitors: i.visitors }))
    .filter((p): p is { day: number, hits: number, visitors: number } => p.day !== null)
  return [
    { name: t('Hits'), data: rows.map(r => [r.day, r.hits] as [number, number]) },
    { name: t('Visitors'), data: rows.map(r => [r.day, r.visitors] as [number, number]) },
  ]
})

const visitTimeChart = computed(() => {
  const rows = [...items('visit_time')].sort((a, b) => a.data.localeCompare(b.data, undefined, { numeric: true }))
  return {
    categories: rows.map(r => chartLabel(r.data)),
    series: [
      { name: t('Hits'), data: rows.map(r => r.hits) },
      { name: t('Visitors'), data: rows.map(r => r.visitors) },
    ],
  }
})

function yFormatter(v: number): string {
  return formatNumber(Math.round(v))
}

const STATUS_CLASSES: Record<string, string> = {
  '1': '1xx Informational',
  '2': '2xx Success',
  '3': '3xx Redirection',
  '4': '4xx Client Errors',
  '5': '5xx Server Errors',
}

function statusLabel(data: string): string {
  const key = STATUS_CLASSES[data.trim().charAt(0)]
  return key ? t(key) : chartLabel(data)
}

function donut(rows: PanelItem[], label: (d: string) => string, limit = 8): DonutItem[] {
  const out = rows.slice(0, limit).map(r => ({ label: label(r.data), value: r.hits }))
  const rest = rows.slice(limit).reduce((n, r) => n + r.hits, 0)
  if (rest > 0) out.push({ label: t('Others'), value: rest })
  return out
}

const statusChart = computed(() => donut(items('status_codes'), statusLabel))
const osChart = computed(() => donut(items('os'), chartLabel))
const browserChart = computed(() => donut(items('browsers'), chartLabel))

// ---------- tables ----------

const tabs = computed(() => [
  { key: 'requests', label: t('Requested Files (URLs)') },
  { key: 'static_requests', label: t('Static Requests') },
  { key: 'not_found', label: t('Not Found URLs (404s)') },
  { key: 'hosts', label: t('Visitor Hostnames and IPs') },
  { key: 'referring_sites', label: t('Referring Sites') },
  { key: 'referrers', label: t('Referrer URLs') },
])

const withMethod = computed(() => ['requests', 'static_requests', 'not_found'].includes(activeTab.value))

const columns = computed(() => {
  const cols: Record<string, unknown>[] = [
    { title: t('Data'), dataIndex: 'data', key: 'data', ellipsis: true },
    { title: t('Hits'), dataIndex: 'hits', key: 'hits', width: 150, align: 'right' },
    { title: t('Visitors'), dataIndex: 'visitors', key: 'visitors', width: 150, align: 'right' },
    { title: t('Bandwidth'), dataIndex: 'bytes', key: 'bytes', width: 120, align: 'right' },
  ]
  if (withMethod.value) {
    cols.splice(1, 0,
      { title: t('Method'), dataIndex: 'method', key: 'method', width: 90 },
      { title: t('Protocol'), dataIndex: 'protocol', key: 'protocol', width: 100 },
    )
  }
  return cols
})

const tableRows = computed(() =>
  items(activeTab.value).map((r, i) => ({
    key: i,
    data: r.data,
    method: r.method ?? '',
    protocol: r.protocol ?? '',
    hits: `${formatNumber(r.hits)} (${formatPercent(r.hits_percent)})`,
    visitors: `${formatNumber(r.visitors)} (${formatPercent(r.visitors_percent)})`,
    bytes: formatBytes(r.bytes),
  })),
)
</script>

<template>
  <div class="io-goaccess">
    <Card v-if="goaccess && !goaccess.found" :title="t('GoAccess Stats')">
      <Alert type="warning" show-icon :message="t('goaccess was not found on the server')">
        <template #description>
          <p>{{ t('Install goaccess on the server, then reload this page:') }}</p>
          <pre class="io-goaccess-code">Debian / Ubuntu:  apt install goaccess
CentOS / RHEL / Alibaba Cloud Linux:  yum install goaccess</pre>
        </template>
      </Alert>
    </Card>

    <template v-else-if="goaccess">
      <Card class="io-goaccess-card">
        <template #title>
          <span>{{ summary?.site || t('GoAccess Stats') }}</span>
        </template>
        <template #extra>
          <Space :wrap="false">
            <Select
              v-model:value="selected"
              class="io-goaccess-select"
              show-search
              option-filter-prop="label"
              :popup-match-select-width="false"
              :options="options"
              :disabled="loading || options.length === 0"
              :placeholder="t('Select a site')"
            />
            <Button
              type="primary"
              :loading="loading"
              :disabled="!selected"
              :title="t('Refresh')"
              :aria-label="t('Refresh')"
              @click="loadReport(true)"
            >
              <template #icon>
                <svg class="io-goaccess-icon" viewBox="0 0 24 24" width="1em" height="1em" fill="currentColor" aria-hidden="true">
                  <path d="M17.65 6.35A7.958 7.958 0 0 0 12 4c-4.42 0-7.99 3.58-7.99 8s3.57 8 7.99 8c3.73 0 6.84-2.55 7.73-6h-2.08A5.99 5.99 0 0 1 12 18c-3.31 0-6-2.69-6-6s2.69-6 6-6c1.66 0 3.14.69 4.22 1.78L13 11h7V4l-2.35 2.35z" />
                </svg>
              </template>
            </Button>
          </Space>
        </template>

        <Space direction="vertical" size="middle" class="io-goaccess-full">
          <Alert
            v-if="goaccess.version && !goaccess.supported"
            type="warning"
            show-icon
            :message="t('Your goaccess version ({version}) is older than 1.4 and may fail.', { version: goaccess.version })"
          />
          <Alert v-if="error" type="error" show-icon :message="error" />
          <Alert v-else-if="options.length === 0" type="info" show-icon :message="t('No access logs found.')" />

          <Spin :spinning="loading && !summary">
            <Row v-if="summary" :gutter="[16, 16]">
              <Col
                v-for="s in stats"
                :key="s.label"
                :xs="s.wide ? 24 : 12"
                :sm="s.wide ? 16 : 8"
                :md="s.wide ? 12 : 6"
                :xl="s.wide ? 8 : 4"
              >
                <div class="io-goaccess-stat-label">{{ s.label }}</div>
                <div class="io-goaccess-stat-value" :class="{ 'io-goaccess-stat-text': s.wide }">{{ s.value }}</div>
              </Col>
            </Row>
            <div v-else class="io-goaccess-placeholder" />
          </Spin>
        </Space>
      </Card>

      <template v-if="summary">
        <Row :gutter="[16, 16]" class="io-goaccess-row">
          <Col :xs="24" :lg="16">
            <Card :title="t('Unique Visitors per Day')" class="io-goaccess-card">
              <SafeBox :fallback="t('No data')">
                <AreaChart v-if="visitorsSeries[0].data.length" :theme="theme" :series="visitorsSeries" :y-formatter="yFormatter" />
                <Empty v-else :description="t('No data')" />
              </SafeBox>
            </Card>
          </Col>
          <Col :xs="24" :lg="8">
            <Card :title="t('Status Codes')" class="io-goaccess-card">
              <SafeBox :fallback="t('No data')">
                <DonutChart v-if="statusChart.length" :theme="theme" :items="statusChart" :total-label="t('Hits')" :formatter="formatNumber" />
                <Empty v-else :description="t('No data')" />
              </SafeBox>
            </Card>
          </Col>
        </Row>

        <Row :gutter="[16, 16]" class="io-goaccess-row">
          <Col :xs="24" :lg="12">
            <Card :title="t('Visit Time')" class="io-goaccess-card">
              <SafeBox :fallback="t('No data')">
                <BarChart v-if="visitTimeChart.categories.length" :theme="theme" :categories="visitTimeChart.categories" :series="visitTimeChart.series" :y-formatter="yFormatter" />
                <Empty v-else :description="t('No data')" />
              </SafeBox>
            </Card>
          </Col>
          <Col :xs="24" :md="12" :lg="6">
            <Card :title="t('Operating Systems')" class="io-goaccess-card">
              <SafeBox :fallback="t('No data')">
                <DonutChart v-if="osChart.length" :theme="theme" :items="osChart" :total-label="t('Hits')" :formatter="formatNumber" />
                <Empty v-else :description="t('No data')" />
              </SafeBox>
            </Card>
          </Col>
          <Col :xs="24" :md="12" :lg="6">
            <Card :title="t('Browsers')" class="io-goaccess-card">
              <SafeBox :fallback="t('No data')">
                <DonutChart v-if="browserChart.length" :theme="theme" :items="browserChart" :total-label="t('Hits')" :formatter="formatNumber" />
                <Empty v-else :description="t('No data')" />
              </SafeBox>
            </Card>
          </Col>
        </Row>

        <Card class="io-goaccess-card io-goaccess-row">
          <Tabs v-model:active-key="activeTab" :items="tabs" />
          <Table
            size="small"
            :columns="columns"
            :data-source="tableRows"
            :pagination="{ pageSize: 10, showSizeChanger: false, hideOnSinglePage: true }"
            :locale="{ emptyText: t('No data') }"
            :scroll="{ x: 720 }"
          />
        </Card>
      </template>
    </template>
  </div>
</template>

<style scoped>
.io-goaccess-full {
  display: flex;
  width: 100%;
}
.io-goaccess-row {
  margin-top: 16px;
}
.io-goaccess-card {
  height: 100%;
}
.io-goaccess-select {
  width: 320px;
  max-width: 100%;
}
.io-goaccess-icon {
  display: block;
  font-size: 16px;
}
.io-goaccess-muted {
  font-size: 12px;
  color: var(--ant-color-text-secondary);
}
@media (max-width: 575px) {
  .io-goaccess-select {
    width: 120px;
  }
}
.io-goaccess-stat-label {
  font-size: 13px;
  color: var(--ant-color-text-secondary);
}
.io-goaccess-stat-value {
  margin-top: 4px;
  font-size: 22px;
  line-height: 1.3;
  color: var(--ant-color-text);
  font-variant-numeric: tabular-nums;
}
.io-goaccess-stat-text {
  font-size: 18px;
}
.io-goaccess-code {
  margin: 8px 0 0;
  padding: 8px 12px;
  border-radius: var(--ant-border-radius);
  background: var(--ant-color-fill-quaternary);
  overflow-x: auto;
}
.io-goaccess-placeholder {
  min-height: 120px;
}
</style>
