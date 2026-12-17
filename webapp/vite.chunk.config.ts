import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { nginxUiChunkPlugin } from '@nginxui/plugin-sdk/vite'

// Second build, run after the main one (see the build script): it writes
// chunks/charts.js next to main.js without emptying the out directory.
const outDir = process.env.WEBAPP_OUT_DIR || 'dist'

export default defineConfig({
  plugins: [
    vue(),
    nginxUiChunkPlugin({
      id: 'io.github.peerless2012.goaccess',
      name: 'charts',
      entry: 'src/charts/chunk.ts',
      outDir,
      // echarts and vue-echarts come from the host (Nginx UI 3.2.0 or newer).
      sharedEcharts: true,
    }),
  ],
})
