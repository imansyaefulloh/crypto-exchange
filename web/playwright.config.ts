import { defineConfig } from '@playwright/test'

// These tests use the complete system. "make test-e2e" starts it first.
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  forbidOnly: true,
  reporter: 'list',
  projects: [
    { name: 'quiet market', testIgnore: '*.scenario.spec.ts' },
    // These move the prices for everybody, so they run alone and at the end.
    { name: 'scenarios', testMatch: '*.scenario.spec.ts', dependencies: ['quiet market'], workers: 1, timeout: 240_000 },
  ],
  use: {
    baseURL: 'http://localhost:3000',
    trace: 'retain-on-failure',
  },
})
