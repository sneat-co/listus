import { defineConfig, devices } from '@playwright/test';
import { nxE2EPreset } from '@nx/playwright/preset';
import { workspaceRoot } from '@nx/devkit';

// For CI, you may want to set BASE_URL to the deployed application.
const baseURL = process.env['BASE_URL'] || 'http://localhost:4200';

/**
 * Read environment variables from file.
 * https://github.com/motdotla/dotenv
 */
// require('dotenv').config();

/**
 * See https://playwright.dev/docs/test-configuration.
 */
export default defineConfig({
  ...nxE2EPreset(__filename, { testDir: './src' }),
  // The dated-task lifecycle requires an integrated Listus and Calendarius stack.
  testIgnore:
    process.env['LISTUS_E2E_DATED_TASK'] === '1'
      ? []
      : ['**/dated-task-live.spec.ts'],
  /* Shared settings for all the projects below. See https://playwright.dev/docs/api/class-testoptions. */
  use: {
    baseURL,
    ignoreHTTPSErrors: true,
    /* Collect trace when retrying the failed test. See https://playwright.dev/docs/trace-viewer */
    trace: 'on-first-retry',
  },
  /* Serve the production build statically rather than the Vite dev server:
   * in a worktree, the dev server's prebundle cache resolves through the git
   * commondir into the canonical clone's .angular/cache, which causes
   * JIT-compiler errors and e2e timeouts. serve-static builds once and serves
   * the plain output, sidestepping that. */
  webServer:
    process.env['E2E_SKIP_WEBSERVER'] === '1'
      ? undefined
      : {
          command: 'pnpm exec nx run listus-app:serve-static',
          url: baseURL,
          reuseExistingServer: true,
          cwd: workspaceRoot,
          // Cold CI builds the app on first request; allow generous startup time.
          timeout: 180_000,
        },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },

    {
      name: 'firefox',
      use: { ...devices['Desktop Firefox'] },
    },

    {
      name: 'webkit',
      use: { ...devices['Desktop Safari'] },
    },

    // Uncomment for mobile browsers support
    /* {
      name: 'Mobile Chrome',
      use: { ...devices['Pixel 5'] },
    },
    {
      name: 'Mobile Safari',
      use: { ...devices['iPhone 12'] },
    }, */

    // Uncomment for branded browsers
    /* {
      name: 'Microsoft Edge',
      use: { ...devices['Desktop Edge'], channel: 'msedge' },
    },
    {
      name: 'Google Chrome',
      use: { ...devices['Desktop Chrome'], channel: 'chrome' },
    } */
  ],
});
