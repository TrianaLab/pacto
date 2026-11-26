import { expect, type Page } from '@playwright/test';

/**
 * openFold opens one fold of the service page (#600 P17), found by its test id, and
 * waits for it to be open. A fold already open (it holds a problem, or the URL asked
 * for it) is left as it is.
 */
export async function openFold(page: Page, testid: string): Promise<void> {
  const fold = page.getByTestId(testid);
  await expect(fold).toBeAttached({ timeout: 30_000 });
  if (!(await fold.evaluate((d) => (d as HTMLDetailsElement).open))) await fold.locator(':scope > summary').click();
  await expect(fold).toHaveJSProperty('open', true);
}
