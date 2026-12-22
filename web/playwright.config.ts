import { defineConfig } from '@playwright/test'

// These tests use the complete system. "make test-e2e" starts it first.
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  forbidOnly: true,
  reporter: 'list',
  use: {
    baseURL: 'http://localhost:3000',
    trace: 'retain-on-failure',
  },
})
