# Pacto dashboard frontend

The Svelte app the dashboard serves: the approved mockup's stylesheet and markup, ported into Svelte components under
`src/app/` and fed by the generated SDK. `make ui-build` builds it into `pkg/dashboard/ui` (always from a cold Vite
cache), and `make ci-ui` runs `npm run lint` and the Vitest suite.

## Checks

- **Unit.** `npx vitest run src` runs the components, the data layer and the architecture rules
  (`src/lib/architecture.test.ts`: one fetch seam, no raw HTML, window globals only in `hooks.ts`, lazy areas, no
  seed data, every UI operation mapped to an agent path).
- **Lint.** `npm run lint` runs svelte-check and the stylelint ratchet.
- **Mockup suite.** `make test-browser-mockup` runs the approved mockup's detector suite (`e2e-mockup/`) against the
  built WASM demo: parity on every parity route, the domain model, the vqa matrix, axe, taint and CSP.
- **Functional.** `make test-browser-functional` runs the use-case gate, the control-effect crawler and the journeys
  (`e2e-functional/`).
- **Browser.** `make test-browser` runs `e2e/`: the CSP, WebKit, the vulnerability evidence, the offline export and
  the cardinality stress harness.

## The stylelint ratchet

`stylelint.config.mjs` requires every color, background, border color, outline color, fill, stroke, font family, size
and weight, line height, letter spacing, radius, shadow, z-index, gap, margin and padding to be a custom property, or
`0`, `inherit`, `currentColor`, `transparent` or `none`. Named colors and `!important` fail too.

The approved stylesheet and markup are the baseline: their offenders are listed per file and rule in
`stylelint-allowlist.json`, so the check passes today and every new offender fails. When you fix some, run
`npm run stylelint:write` to lower the list. The script never raises a count, and a count that goes down fails until
you lower it, so the list only shrinks.
