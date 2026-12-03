import { expect, type Page } from '@playwright/test';

/**
 * openMoreDetails opens Home's "More details" fold (#600 P14), where the bands of the
 * former Overview live, and waits for it to stay open. The fold keeps its state in the
 * URL (more=1), so Back and a reload find it as it was left.
 */
/**
 * openCoverage opens Home's "Coverage and match" fold (#600 P37b), where the answer line
 * and the match, completeness and sources figures of Home showing everything live.
 */
export async function openCoverage(page: Page): Promise<void> {
  const cov = page.getByTestId('overview-coverage');
  await expect(cov).toBeVisible({ timeout: 30_000 });
  if (!(await cov.evaluate((d) => (d as HTMLDetailsElement).open))) await cov.locator('summary').click();
}

export async function openMoreDetails(page: Page): Promise<void> {
  const more = page.getByTestId('overview-more');
  await expect(more).toBeVisible({ timeout: 30_000 });
  if (!(await more.evaluate((d) => (d as HTMLDetailsElement).open))) await more.locator('summary').click();
  await expect(page).toHaveURL(/[?&]more=1/);
}
