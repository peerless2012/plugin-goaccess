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

/** goaccess writes days as YYYYMMDD. Returns a local-time timestamp. */
export function parseDay(s: string): number | null {
  const m = /^(\d{4})(\d{2})(\d{2})$/.exec(s)
  if (!m) return null
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])).getTime()
}
