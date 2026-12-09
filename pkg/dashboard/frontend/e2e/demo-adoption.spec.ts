import { test, expect } from '@playwright/test';
import { appReady } from './ready';

// Declarative adoption on the real built demo (examples/demo/source_adoption.go), with
// no fixture: payments-service's Argo CD Application declares the impact gate, which
// reads clear; loyalty-service's declares delivery: oci, so its source switch waits for
// a person with the objects it applies; and the second demo cluster runs profile
// observe, whose Overview opens with the First value card.

const T = 30_000;

test('the Delivery view lists the OCI switch that waits for a person, and its change shows the objects diff', async ({ page }) => {
  await appReady(page, '/#/delivery/environments');
  const block = page.getByTestId('adoption-block');
  await expect(block).toBeVisible({ timeout: T });
  await block.locator('summary').click();
  const fig = block.getByTestId('adoption-figure').filter({ hasText: 'Application test/loyalty-service' });
  await expect(fig.locator('[aria-current="step"]')).toHaveText('OCIOps');
  await expect(fig.getByTestId('adoption-gate')).toContainText('gate clear');
  await expect(fig.getByTestId('adoption-operation')).toContainText('a person approves the source switch');
  await expect(fig.getByTestId('adoption-revert')).toContainText('git source');

  await fig.getByTestId('adoption-operation').click();
  await expect(page).toHaveURL(/#\/delivery\/changes\/test\/loyalty-service-test-adopt-/, { timeout: T });
  const objects = page.getByTestId('objects-diff');
  await expect(objects).toBeVisible({ timeout: T });
  await expect(objects.getByTestId('objects-source')).toContainText('git https://git.example/loyalty/deploy.git');
  await expect(objects.getByTestId('objects-source')).toContainText('oci oci://ghcr.io/trianalab/loyalty-service-deploy');
  await expect(objects.getByTestId('objects-changed')).toContainText('ConfigMap test/loyalty-service');
  await expect(objects.getByTestId('objects-changed')).toContainText('data.LOG_LEVEL');
  await expect(objects).toContainText('2 unchanged');
});

test('the service page names the declared gate and its verdict', async ({ page }) => {
  await appReady(page, '/#/fleet/services/payments-service');
  await expect(page.getByTestId('adoption-line').first()).toContainText('Adoption: gate · gate clear', { timeout: T });
});

test('the observe cluster opens its Overview with the First value card and the declared gate', async ({ page }) => {
  await appReady(page, '/?cluster=observe#/fleet');
  const card = page.getByTestId('first-value');
  await expect(card).toBeVisible({ timeout: T });
  await expect(card.getByTestId('first-value-risk')).toHaveCount(3);
  await expect(card.getByTestId('first-value-next')).toContainText('Application prod/payments-service: gate clear');
});
