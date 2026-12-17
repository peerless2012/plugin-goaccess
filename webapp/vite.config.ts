import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { nginxUiPlugin } from '@nginxui/plugin-sdk/vite'

// build.sh sets WEBAPP_OUT_DIR to write into the package staging directory
// under build/. A plain `vite build` still writes to webapp/dist.
const outDir = process.env.WEBAPP_OUT_DIR || 'dist'

export default defineConfig({
  plugins: [
    vue(),
    nginxUiPlugin({
      id: 'io.github.peerless2012.goaccess',
      entry: 'src/index.ts',
      outDir,
      // Built by vite.chunk.config.ts; listed in manifest.webapp.json.
      chunks: ['charts'],
      // Declares the echarts and vue-echarts ranges the charts chunk needs.
      sharedEcharts: true,
    }),
  ],
  build: {
    // Vite only empties an out directory outside webapp/ when told to.
    emptyOutDir: true,
  },
})
