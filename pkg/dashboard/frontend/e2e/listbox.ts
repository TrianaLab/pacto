import type { Locator } from '@playwright/test';

// Drives the themed Listbox primitive (#600 P22b) the way a reader does, in place of the
// native select's selectOption. The trigger is pinned by its id first: once the list is
// open, a label locator can also match the list's own search field.

async function pinned(trigger: Locator): Promise<Locator> {
  const id = await trigger.getAttribute('id');
  if (!id) throw new Error('a Listbox trigger always has an id');
  return trigger.page().locator(`[id="${id}"]`);
}

/** pickOption opens the listbox and picks the option with this value (or the nth one). */
export async function pickOption(trigger: Locator, choice: string | { index: number }): Promise<void> {
  const t = await pinned(trigger);
  if ((await t.getAttribute('aria-expanded')) !== 'true') await t.click();
  const box = t.locator('xpath=ancestor::*[@data-listbox][1]');
  const option = typeof choice === 'string' ? box.locator(`[role="option"][data-value="${choice}"]`) : box.getByRole('option').nth(choice.index);
  await option.click();
}

/** listboxOptions opens the listbox, reads its options and closes it again. */
export async function listboxOptions(trigger: Locator): Promise<{ value: string; label: string }[]> {
  const t = await pinned(trigger);
  if (await t.isDisabled()) return [];
  if ((await t.getAttribute('aria-expanded')) !== 'true') await t.click();
  const box = t.locator('xpath=ancestor::*[@data-listbox][1]');
  const out = await box.getByRole('option').evaluateAll((os) => os.map((o) => ({ value: (o as HTMLElement).dataset.value ?? '', label: ((o.querySelector('bdi') ?? o).textContent ?? '').trim() })));
  await t.press('Escape').catch(() => undefined);
  if ((await t.getAttribute('aria-expanded')) === 'true') await t.click();
  return out;
}

/** listboxValue is the value the listbox holds, '' for none. */
export async function listboxValue(trigger: Locator): Promise<string> {
  const t = await pinned(trigger);
  return (await t.locator('xpath=ancestor::*[@data-listbox][1]').getAttribute('data-value')) ?? '';
}

/** pickByLabelStart waits for an option whose label starts with `start ` (a revision
 *  picker's "1.0.0 · <short digest>" loads after the page) and picks it. */
export async function pickByLabelStart(trigger: Locator, start: string, timeout = 20_000): Promise<void> {
  const { expect } = await import('@playwright/test');
  const read = async () => (await listboxOptions(trigger)).find((o) => o.label.startsWith(`${start} `))?.value ?? '';
  await expect.poll(read, { message: `no option starting ${start}`, timeout }).not.toBe('');
  await pickOption(trigger, await read());
}
