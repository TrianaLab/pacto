// The visual cohesion gate (#600 P22b). Every visual value is a token from
// src/styles/tokens.css, the one file that may hold literals. Existing offenders are
// listed per file in stylelint-allowlist.json: scripts/stylelint-ratchet.mjs fails on a
// new one and on a listed one that is gone, so the list only shrinks.
const STRICT = '/^(color|background-color|border(-(top|right|bottom|left|block|inline)(-(start|end))?)?-color|outline-color|fill|stroke|font-family|font-size|font-weight|line-height|letter-spacing|border(-.*)?-radius|box-shadow|z-index|(row-|column-)?gap|(margin|padding)(-.*)?)$/';
const KEYWORDS = ['0', 'inherit', 'currentColor', 'transparent', 'none'];

export default {
  plugins: ['stylelint-declaration-strict-value'],
  // src/app/ is the approved mockup ported verbatim: its stylesheet and the inline styles of its markup (an SVG fill, a
  // tile's position) are the design, not drift. The mockup's detector suite and the port's DOM tests judge it.
  ignoreFiles: ['src/styles/tokens.css', 'src/lib/generated/**', 'src/app/**'],
  overrides: [{ files: ['**/*.svelte'], customSyntax: 'postcss-html' }],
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
  },
};
