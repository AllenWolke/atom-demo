import { defineConfig } from "@playwright/test"
import path from "node:path"

const url = "http://localhost:8787"
export default defineConfig({
  testDir: "./tests",
  timeout: 45000,
  expect: { timeout: 9000 },
  workers: 1,
  reporter: [["list"]],
  retries: 0,
  use: {
    baseURL: url,
    channel: process.env.PW_CHANNEL || "chrome",
    trace: "off",
    screenshot: "only-on-failure",
    viewport: { width: 1440, height: 900 },
    locale: "zh-CN",
  },
  webServer: {
    command: "go test -tags=nomsgpack -count=1 -v -run TestBrowserServer -timeout=25m ./internal/studio",
    cwd: path.resolve(__dirname, "../server"),
    env: { ATOM_BROWSER_TEST: "1" },
    url: url + "/readyz",
    reuseExistingServer: process.env.REUSE_FIXTURE === "1",
    timeout: 100000,
    gracefulShutdown: { signal: "SIGINT", timeout: 5000 },
  },
})
