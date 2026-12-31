// The visual cohesion gate (#600). The stylesheets (src/app/styles/*.css) and the inline styles of the components are the
// baseline: their offenders are listed per file in stylelint-allowlist.json, taken from the stylesheet at the cutover
// (M12). scripts/stylelint-ratchet.mjs fails on a new one and on a listed one that is gone, so
// the list only shrinks and every new rule passes.
//
// Tokens only (visual direction A, section 6.1): src/app/styles/tokens.css is the one file that may hold a raw value,
// exempt below by configuration; everywhere else a visual value is a var() of a token. The rules added with it (hex,
// colour functions, raw custom properties, print units) started at their measured counts and only fall from there.
const STRICT = '/^(color|background(-color|-image)?|border(-(top|right|bottom|left|block|inline)(-(start|end))?)?-(color|width)|border-width|outline(-(color|width|offset))?|text-decoration-color|caret-color|accent-color|column-rule-color|fill|stroke|stop-color|flood-color|font|font-family|font-size|font-weight|line-height|letter-spacing|border(-.*)?-radius|box-shadow|z-index|(row-|column-)?gap|(margin|padding)(-.*)?|(transition|animation)-(duration|timing-function))$/';
const KEYWORDS = ['0', 'inherit', 'currentColor', 'transparent', 'none'];
const COLOUR_FUNCTIONS = ['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color'];
const TOKEN_FILE = 'src/app/styles/tokens.css';

export default {
  plugins: ['stylelint-declaration-strict-value'],
  ignoreFiles: ['src/lib/generated/**'],
  overrides: [
    { files: ['**/*.svelte'], customSyntax: 'postcss-html' },
    {
      files: [TOKEN_FILE],
      rules: {
        'scale-unlimited/declaration-strict-value': null,
        'color-no-hex': null,
        'function-disallowed-list': null,
        'declaration-property-value-disallowed-list': null,
      },
    },
  ],
  rules: {
    'scale-unlimited/declaration-strict-value': [[STRICT], {
      ignoreFunctions: false,
      expandShorthand: true,
      recurseLonghand: true,
      // auto centres a box: layout, not a visual value.
      ignoreValues: { '': KEYWORDS, '/^margin/': [...KEYWORDS, 'auto'] },
    }],
    'color-named': 'never',
    'declaration-no-important': true,
    'color-no-hex': true,
    // color-mix() stays allowed, so a rule can still mix two tokens; a hex inside it is caught by color-no-hex
    'function-disallowed-list': COLOUR_FUNCTIONS,
    // a local custom property is a var() of a token, never a raw value: closes the `--x: #fff` then `var(--x)` bypass
    'declaration-property-value-disallowed-list': { '/^--/': ['/#[0-9a-fA-F]{3,8}\\b/', `/\\b(${COLOUR_FUNCTIONS.join('|')})\\(/`, '/\\d(px|rem|em)\\b/'] },
    'unit-disallowed-list': ['pt', 'pc', 'cm', 'mm', 'in', 'q'],
  },
};
