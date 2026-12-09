import { chromium, type FullConfig } from '@playwright/test';
import { dexLogin } from '../e2e-live/richFleet';

// The live kind dashboard signs a person in through Dex (PW_LOGIN names the user), as e2e-live does; the session it
// leaves is every journey's storage state, so a journey acts as that person.
export default async function login(config: FullConfig): Promise<void> {
  const { baseURL, storageState } = config.projects[0].use;
  const browser = await chromium.launch();
  const page = await browser.newPage({ baseURL, ignoreHTTPSErrors: true }); // Dex serves the demo's self-signed certificate
  await dexLogin(page, process.env.PW_LOGIN as string);
  await page.context().storageState({ path: storageState as string });
  await browser.close();
}
