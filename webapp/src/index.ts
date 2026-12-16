import { defineNginxUIPlugin, registerPlugin } from '@nginxui/plugin-sdk'
import { translations } from './i18n'
import { setRegistry } from './state'
import ReportPage from './ReportPage.vue'

export const PLUGIN_ID = 'io.github.peerless2012.goaccess'

registerPlugin(
  PLUGIN_ID,
  defineNginxUIPlugin({
    setup(registry) {
      // setup can run more than once; reset module state first.
      setRegistry(registry)

      // Lets the host translate the route label and the settings form.
      for (const [locale, messages] of Object.entries(translations)) {
        registry.registerTranslations(locale, messages)
      }

      // The sidebar entry takes its name from the plugin manifest.
      registry.registerRoute({
        path: 'goaccess',
        name: 'GoAccess Stats',
        component: ReportPage,
      })
    },

    teardown() {
      setRegistry(null)
    },
  }),
)
