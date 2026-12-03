# Pacto dashboard frontend

The Svelte app the dashboard serves. `make ui-build` builds it into `pkg/dashboard/ui`
(always from a cold Vite cache), and `make ci-ui` runs `npm run lint` and the Vitest suite.

## Visual cohesion checks

`npm run lint` fails when a change breaks the shared look of the dashboard:

- **Tokens only.** Stylelint (`stylelint.config.mjs`) requires every color, background,
  border color, outline color, fill, stroke, font family, size and weight, line height,
  letter spacing, radius, shadow, z-index, gap, margin and padding to be a token from
  `src/styles/tokens.css`, or `0`, `inherit`, `currentColor`, `transparent` or `none`.
  Only `tokens.css` holds literal values. Named colors and `!important` fail too.
- **One component per control.** `src/lib/architecture.test.ts` (the
  `one component per control` describe) fails on a native `<select>` or `<datalist>`, a
  raw search input, an element styled `.btn` by hand, an inline style with a visual
  property, a `toLocaleString` or `toFixed` in a component, or an ad-hoc `<svg>`. Use the
  primitives in `src/lib/primitives/`: `Listbox` (single, or `multiple` with
  checkboxes, Everything, Only this, select all matching and removable chips),
  `SearchField`, `Button`, `IconButton`, `TimeRange` (presets or a custom from/to, in
  the URL form of `src/lib/timeRange.ts`) and `RangeSelector` (two handles over a
  volume strip that write the same custom range).
- **Budget.** `src/lib/cssBudget.test.ts` counts the unique colors, font families, sizes
  and weights, radii, shadows and z-indexes in the built bundle and prints every value
  written outside the tokens. Print the numbers for `views.yaml` with
  `CSS_BUDGET_PRINT=1 npx vitest run src/lib/cssBudget.test.ts`.
- **Layout gate.** `e2e/layoutGate.ts` `controlProblems` fails a control group whose box
  runs past its controls (`stretchedGroup`) and a field that keeps the browser's default
  look (`unthemedField`) on every layout matrix route.
- **Kit.** `npm run dev`, then open `#/__kit`: every primitive in every state. Production
  builds leave the page out. `e2e/kit.spec.ts` runs axe and the control rules on it and
  compares it with its pixel baseline; refresh the baseline with
  `npx playwright test e2e/kit.spec.ts --update-snapshots` after an intended change.

### The ratchet

Existing offenders are listed, so the checks pass today and every new offender fails:

- `stylelint-allowlist.json`: offenders per file and rule. When you fix some, run
  `npm run stylelint:write` to lower the list. The script never raises a count.
- `src/lib/cohesionAllowlist.ts`: offenders per rule and file for the architecture
  rules, the tolerated budget offenders (`CSS_BUDGET_OVER`) and the pages the layout
  gate rules still skip (`LAYOUT_COHESION_PENDING`).

A count that goes down fails until you lower it, so the lists only shrink. When you
redraw a page, delete its files and its page id from both lists.
