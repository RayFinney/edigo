import { expect, test, type Page } from "@playwright/test";

// The run-7 acceptance bar: edit web/demo content live, click an element in
// the preview, change a field, see it update as you type, publish.
// Credentials via env only [V14].

const EMAIL = process.env.STUDIO_EMAIL ?? "";
const PASSWORD = process.env.STUDIO_PASSWORD ?? "";

test.beforeEach(() => {
  test.skip(EMAIL === "" || PASSWORD === "", "STUDIO_EMAIL / STUDIO_PASSWORD not set");
});

async function login(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(EMAIL);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Spaces" })).toBeVisible({ timeout: 15_000 });
}

async function openHomeInEditor(page: Page) {
  await page.getByText("Demo", { exact: true }).first().click();
  await page.getByRole("link", { name: "Content", exact: true }).click();
  await page.getByRole("link", { name: "Home", exact: true }).click();
  await page.getByRole("link", { name: "Visual editor" }).click();
  await expect(page.getByTestId("bridge-status")).toHaveText("preview connected", { timeout: 20_000 });
}

test("demo loop: type → live update, click-to-select, publish", async ({ page }) => {
  await login(page);
  await openHomeInEditor(page);

  const frame = page.frameLocator('iframe[title="preview"]');
  await expect(frame.locator("h1")).toBeVisible({ timeout: 10_000 });

  // expand the hero card and type into its first field (headline)
  const heroCard = page.locator("div", { has: page.getByText("hero", { exact: true }) }).locator("..").first();
  await page.getByText("hero", { exact: true }).first().click();
  const headline = page.locator('aside input[type="text"], aside input:not([type])').first();
  await expect(headline).toBeVisible();
  const marker = `E2E live edit ${Date.now() % 100000}`;
  await headline.fill(marker);

  // live push: the iframe h1 updates as you type (150ms debounce)
  await expect(frame.locator("h1")).toHaveText(marker, { timeout: 5_000 });

  // click-to-select: collapse the hero card, click the h1 inside the iframe,
  // the card re-expands (select → uid path expansion)
  await page.getByText("hero", { exact: true }).first().click(); // collapse
  await expect(headline).not.toBeVisible();
  await frame.locator("h1").click();
  await expect(page.locator('aside input[type="text"], aside input:not([type])').first()).toBeVisible({
    timeout: 5_000,
  });

  // autosave then publish
  await expect(page.getByTestId("save-button")).toHaveText("Saved", { timeout: 10_000 });
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(page.getByText("Published", { exact: true }).first()).toBeVisible({ timeout: 10_000 });
});

test("locking: second session sees the banner and can take over", async ({ page, browser }) => {
  await login(page);
  await openHomeInEditor(page);

  const second = await browser.newContext();
  const page2 = await second.newPage();
  await login(page2);
  await openHomeInEditor(page2);

  await expect(page2.getByTestId("lock-banner")).toBeVisible({ timeout: 10_000 });
  await page2.getByRole("button", { name: "Take over" }).click();
  await expect(page2.getByTestId("lock-banner")).not.toBeVisible({ timeout: 5_000 });

  // the first session loses the lock on its next heartbeat (≤10s)
  await expect(page.getByTestId("lock-banner")).toBeVisible({ timeout: 20_000 });
  await second.close();
});
