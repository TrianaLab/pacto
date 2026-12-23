// Tokens only on the docs site (visual direction A, section 6.6): docs/stylesheets/extra.css takes the dashboard's rules
// (stylelint.config.mjs: the STRICT property list, no hex, no colour function, no raw custom property) and one more:
// every Material variable it sets is a var() of a shared token, or a color-mix of them. docs/stylesheets/tokens.css is
// generated from the dashboard tokens, so it is exempt exactly as the dashboard's tokens.css is. The ratchet
// (scripts/stylelint-ratchet.mjs) runs this over extra.css and lists its offenders under docs/stylesheets/extra.css.
import base from './stylelint.config.mjs';

export default {
  ...base,
  ignoreFiles: ['**/docs/stylesheets/tokens.css'],
  overrides: base.overrides.filter((o) => !o.customSyntax),
  rules: {
    ...base.rules,
    'declaration-property-value-allowed-list': { '/^--md-/': ['/^var\\(/', '/^color-mix\\(/'] },
  },
};
