# Pacto dashboard frontend

The Svelte app the dashboard serves: its stylesheet and Svelte components under `src/app/`, fed by the generated SDK. `make ui-build` builds it into `pkg/dashboard/ui` (always from a cold Vite
cache), and `make ci-ui` runs `npm run lint` and the Vitest suite.

## Checks

- **Unit.** `npx vitest run src` runs the components, the data layer and the architecture rules
  (`src/lib/architecture.test.ts`: one fetch seam, no raw HTML, window globals only in `hooks.ts`, lazy areas, no
  seed data, every UI operation mapped to an agent path).
- **Lint.** `npm run lint` runs svelte-check and the stylelint ratchet.
- **Functional.** `make test-browser-functional` runs the use-case gate, the control-effect crawler and the journeys
  (`e2e-functional/`); `FN_LEG=detectors` runs the detector suite (`e2e-functional/run.sh`) against the built WASM demo:
  the landmarks of every mapped route, the domain model, the vqa matrix, axe, taint and CSP.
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

The docs site's `docs/stylesheets/extra.css` is held the same way with `stylelint.docs.config.mjs` (the same rules,
plus every `--md-*` variable as a `var()`), listed under its repository path. Its tokens come from
`scripts/gen-docs-tokens.mjs`, which writes `docs/stylesheets/tokens.css` (`make docs-tokens`).
