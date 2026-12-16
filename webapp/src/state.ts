import type { PluginRegistry } from '@nginxui/plugin-sdk'
import { format, tableFor } from './i18n'

let activeRegistry: PluginRegistry | null = null

export function setRegistry(reg: PluginRegistry | null) {
  activeRegistry = reg
}

export function getRegistry(): PluginRegistry {
  if (!activeRegistry) {
    throw new Error('GoAccess plugin registry is not initialized')
  }
  return activeRegistry
}

/** Translates an English source string with the host locale. */
export function t(text: string, params?: Record<string, string>): string {
  const table = tableFor(activeRegistry?.host.locale ?? 'en')
  return format(table?.[text] ?? text, params)
}
