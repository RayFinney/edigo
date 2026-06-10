import { defineConfig, devices } from "@playwright/test";

// Manual/QA harness for the visual-editor demo loop — NOT wired into CI.
// The full stack (CMS :8080, demo :3000, studio :3002) must be running and
// seeded; see e2e/README.md.
export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  retries: 0,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL: process.env.STUDIO_BASE_URL ?? "http://localhost:3002",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
