import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './playwright',
  fullyParallel: false,
  workers: 1,
  timeout: 45_000,
  expect: { timeout: 15_000 },
  reporter: [['list']],
  use: {
    baseURL: 'http://127.0.0.1:8098',
    colorScheme: 'light',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  webServer: {
    command: '../build/dockup --fake-engine --port 8098 --data ../build/e2e/dockup.db',
    url: 'http://127.0.0.1:8098/api/health',
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: 'pipe',
    stderr: 'pipe',
  },
})
