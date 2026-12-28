import { defineConfig } from '@playwright/test'

// Own database, API and Vite server, so the tests never touch development data.
export default defineConfig({
  workers: 2, // one per file; tests within a file share tickets and run in order
  timeout: 30_000,
  use: { baseURL: 'http://localhost:5174', trace: 'retain-on-failure' },
  webServer: [
    {
      command: 'sh start-api.sh',
      url: 'http://localhost:3002/api/health',
      timeout: 120_000,
    },
    {
      cwd: '..',
      command: 'npx vite --port 5174 --strictPort',
      url: 'http://localhost:5174',
      env: { API_URL: 'http://localhost:3002' },
    },
  ],
})
