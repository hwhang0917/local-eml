import { defineConfig } from '@playwright/test'

// Layout tests: render the app in every locale across window widths and fail
// on labels that wrap badly. See e2e/check.ts for what counts as a problem.
export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [['list'], ['github']] : 'list',
  timeout: 120_000,
  use: {
    browserName: 'chromium',
    // Lets a machine with a preinstalled Chromium skip `playwright install`.
    launchOptions: process.env.PW_CHROMIUM_PATH ? { executablePath: process.env.PW_CHROMIUM_PATH } : {},
    trace: 'off',
  },
})
