// Serves harness/ as a fake Nginx UI host for local testing.
import { defineConfig } from 'vite'

export default defineConfig({
  root: 'harness',
  server: { port: 5199, strictPort: true },
})
