// Browser tests. They start the Go API and the production frontend on their
// own ports, so they don't clash with servers you already have running. The
// API uses the database in the repo's .env, which must only contain synthetic
// data. Build the frontend first: npm.cmd run test:e2e does both.

import { defineConfig, devices } from "@playwright/test";

const apiPort = "8180";
const appOrigin = "http://127.0.0.1:3100";

export default defineConfig({
  testDir: "./e2e",
  // The test creates data as it goes, so run tests one at a time.
  workers: 1,
  retries: 0,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: appOrigin,
    // Keeps a trace of failed tests, including screenshots, for debugging.
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command: "go run ./cmd/api",
      cwd: "..",
      url: `http://127.0.0.1:${apiPort}/api/health`,
      env: { API_PORT: apiPort, FRONTEND_ORIGIN: appOrigin },
      // go run compiles the API first, which can be slow in CI.
      timeout: 180_000,
      reuseExistingServer: false,
    },
    {
      // Runs the build directly, so it can use its own port.
      command: "node node_modules/next/dist/bin/next start -H 127.0.0.1 -p 3100",
      url: `${appOrigin}/api/health`,
      env: {
        APP_ORIGIN: appOrigin,
        API_ORIGIN: `http://127.0.0.1:${apiPort}`,
        NEXT_TELEMETRY_DISABLED: "1",
      },
      timeout: 60_000,
      reuseExistingServer: false,
    },
  ],
});
