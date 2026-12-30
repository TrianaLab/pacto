// The pin pacto ci init writes on a development build: internal/ci
// PublishedTag, moved to each release's cli tag, and publishedTagHasAction,
// true once that release holds action.yml. apply-release-plan.mjs applies
// it; internal/ci TestActionPinIsPublished runs it over caller.go.
const SEMVER = String.raw`\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?`;

export function rewriteCallerPin(source, tag) {
  return source
    .replace(new RegExp(`(PublishedTag\\s*= )"v${SEMVER}"`), `$1"${tag}"`)
    .replace(/(publishedTagHasAction\s*= )(true|false)/, '$1true');
}
