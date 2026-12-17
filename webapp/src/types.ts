export interface GoaccessStatus {
  found: boolean
  path?: string
  version?: string
  supported: boolean
}

export interface StatusResponse {
  goaccess: GoaccessStatus
}

export interface LogEntry {
  id: string
  name: string
  path: string
  size: number
  mtime: string
  source: string
}

export interface LogsResponse {
  logs: LogEntry[]
}

export interface ApiError {
  error: string
  message: string
}

export interface General {
  start_date: string
  end_date: string
  date_time: string
  total_requests: number
  valid_requests: number
  failed_requests: number
  generation_time: number
  unique_visitors: number
  unique_files: number
  excluded_hits: number
  unique_referrers: number
  unique_not_found: number
  unique_static_files: number
  log_size: number
  bandwidth: number
}

export interface PanelItem {
  data: string
  hits: number
  hits_percent: number
  visitors: number
  visitors_percent: number
  bytes: number
  method?: string
  protocol?: string
  children?: PanelItem[]
}

export interface Panel {
  total: number
  items: PanelItem[] | null
}

export interface StoredLog {
  id: string
  days: number
  bytes: number
  first?: string
  last?: string
}

export interface DataResponse {
  retention_days: number
  days: number
  bytes: number
  logs: StoredLog[]
}

export interface Summary {
  site: string
  general: General
  panels: Record<string, Panel | undefined>
}
