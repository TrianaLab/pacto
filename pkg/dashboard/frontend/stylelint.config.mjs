// The visual cohesion gate (#600). The approved mockup's stylesheet (src/app/styles.css) and the inline styles of its
// ported markup are the baseline: their offenders are listed per file in stylelint-allowlist.json, taken from the approved
// stylesheet at the cutover (M12). scripts/stylelint-ratchet.mjs fails on a new one and on a listed one that is gone, so
// the list only shrinks and every new rule passes.
const STRICT = '/^(color|background-color|border(-(top|right|bottom|left|block|inline)(-(start|end))?)?-color|outline-color|fill|stroke|font-family|font-size|font-weight|line-height|letter-spacing|border(-.*)?-radius|box-shadow|z-index|(row-|column-)?gap|(margin|padding)(-.*)?)$/';
const KEYWORDS = ['0', 'inherit', 'currentColor', 'transparent', 'none'];

export default {
  plugins: ['stylelint-declaration-strict-value'],
  ignoreFiles: ['src/lib/generated/**'],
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
