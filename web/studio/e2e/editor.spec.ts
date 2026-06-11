import { expect, test, type Page } from "@playwright/test";

// The run-7 acceptance bar: edit web/demo content live, click an element in
// the preview, change a field, see it update as you type, publish.
// Credentials via env only [V14].

const EMAIL = process.env.STUDIO_EMAIL ?? "";
const PASSWORD = process.env.STUDIO_PASSWORD ?? "";
// the locking test needs a DIFFERENT user (locks are per-user — two tabs of
// the same user share the lock by design)
const EMAIL2 = process.env.STUDIO_EMAIL2 ?? "";
const PASSWORD2 = process.env.STUDIO_PASSWORD2 ?? "";

test.beforeEach(() => {
  test.skip(EMAIL === "" || PASSWORD === "", "STUDIO_EMAIL / STUDIO_PASSWORD not set");
});

async function login(page: Page, email = EMAIL, password = PASSWORD) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Spaces" })).toBeVisible({ timeout: 15_000 });
}

async function openHomeInEditor(page: Page) {
  await page.getByText("Demo", { exact: true }).first().click();
  await page.getByRole("link", { name: "Content", exact: true }).click();
  // story clicks open the visual editor directly (editor-polish)
  await page.getByRole("link", { name: "Home", exact: true }).click();
  await expect(page.getByTestId("bridge-status")).toHaveText("preview connected", { timeout: 20_000 });
}

test("demo loop: type → live update, click-to-select, publish", async ({ page }) => {
  await login(page);
  await openHomeInEditor(page);

  const frame = page.frameLocator('iframe[title="preview"]');
  await expect(frame.locator("h1")).toBeVisible({ timeout: 10_000 });

  // open the Hero block from the right Blocks panel and type into its headline
  await page.getByTestId("block-row-hero").click();
  const headline = page.getByTestId("field-headline").locator("input");
  await expect(headline).toBeVisible();
  const marker = `E2E live edit ${Date.now() % 100000}`;
  await headline.fill(marker);

  // live push: the iframe h1 updates as you type (150ms debounce)
  await expect(frame.locator("h1")).toHaveText(marker, { timeout: 5_000 });

  // focus retention (editor-polish bug fix): the input survives the
  // autosave cycle (1.5s debounce + refetch) with value AND focus intact
  await page.waitForTimeout(2_500);
  await expect(page.getByTestId("save-button")).toHaveText("Saved", { timeout: 10_000 });
  await expect(headline).toBeFocused();
  await expect(headline).toHaveValue(marker);

  // field-level click-to-select (protocol v1.1): collapse back to the Blocks
  // list, click the h1 (annotated headline field) inside the iframe — the
  // Hero detail reopens AND the headline input receives focus
  await page.getByRole("button", { name: "Blocks" }).click(); // ← Blocks
  await expect(headline).not.toBeVisible();
  await frame.locator("h1").click();
  await expect(page.getByTestId("field-headline").locator("input")).toBeVisible({ timeout: 5_000 });
  await expect(page.getByTestId("field-headline").locator("input")).toBeFocused({ timeout: 5_000 });

  // autosave then publish
  await expect(page.getByTestId("save-button")).toHaveText("Saved", { timeout: 10_000 });
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(page.getByText("Published", { exact: true }).first()).toBeVisible({ timeout: 10_000 });
});

test("locking: second editor sees the banner and can take over", async ({ page, browser }) => {
  test.skip(EMAIL2 === "" || PASSWORD2 === "", "STUDIO_EMAIL2 / STUDIO_PASSWORD2 not set");
  await login(page);
  await openHomeInEditor(page);

  const second = await browser.newContext();
  const page2 = await second.newPage();
  await login(page2, EMAIL2, PASSWORD2);
  await openHomeInEditor(page2);

  await expect(page2.getByTestId("lock-banner")).toBeVisible({ timeout: 10_000 });
  await page2.getByRole("button", { name: "Take over" }).click();
  await expect(page2.getByTestId("lock-banner")).not.toBeVisible({ timeout: 5_000 });

  // the first session loses the lock on its next heartbeat (≤10s)
  await expect(page.getByTestId("lock-banner")).toBeVisible({ timeout: 20_000 });
  await second.close();
});
