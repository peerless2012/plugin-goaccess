const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB']

export function formatBytes(n: number): string {
  if (!n) return '0 B'
  let i = 0
  let v = n
  while (v >= 1024 && i < UNITS.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : 2)} ${UNITS[i]}`
}

export function formatNumber(n: number): string {
  return (n ?? 0).toLocaleString()
}

export function formatPercent(p: number): string {
  return `${(p ?? 0).toFixed(2)}%`
}

/**
 * Chart libraries may render labels as HTML. Labels come from log content
 * (browser and OS names are parsed from user agents), so keep only plain
 * characters before they reach a chart.
 */
export function chartLabel(s: string): string {
  return (s ?? '').replace(/[^\p{L}\p{N} ._\-/()+:,]/gu, '').slice(0, 60) || '-'
}

const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec']

/** Turns a host locale such as "zh_CN" into a BCP 47 tag, or undefined when the runtime rejects it. */
function localeTag(locale: string): string | undefined {
  const tag = locale.replace('_', '-')
  try {
    return Intl.DateTimeFormat.supportedLocalesOf(tag).length ? tag : undefined
  } catch {
    return undefined
  }
}

/** goaccess writes report dates as 03/Dec/2026. Returns the date in the language of the host, or the input when it does not parse. */
export function formatReportDate(s: string, locale: string): string {
  const m = /^(\d{1,2})\/([A-Za-z]{3})\/(\d{4})$/.exec(s ?? '')
  const month = m ? MONTHS.indexOf(m[2].toLowerCase()) : -1
  if (!m || month < 0) return s
  const date = new Date(Number(m[3]), month, Number(m[1]))
  return new Intl.DateTimeFormat(localeTag(locale), { dateStyle: 'medium' }).format(date)
}

/** A timestamp in the language of the host. */
export function formatStamp(stamp: string, locale: string): string {
  return new Date(stamp).toLocaleString(localeTag(locale))
}

/** goaccess writes days as YYYYMMDD. Returns a local-time timestamp. */
export function parseDay(s: string): number | null {
  const m = /^(\d{4})(\d{2})(\d{2})$/.exec(s)
  if (!m) return null
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])).getTime()
}
