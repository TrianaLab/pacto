/** The organization's portal, as /api/capabilities reports it. */
export type Portal = { name: string; entityURL: string };

/** The values an entity fills the portal's URL template with. */
export type PortalValues = { kind?: string; key?: string; name?: string; namespace?: string; owner?: string };

/**
 * portalHref fills the portal's entity URL template, every value URL-encoded.
 * A placeholder the entity leaves empty gives no link: an unknown owner or
 * namespace never sends the reader to a guessed page.
 */
export function portalHref(portal: Portal | null | undefined, values: PortalValues): string {
  if (!portal?.entityURL) return '';
  let missing = false;
  const href = portal.entityURL.replace(/\{(kind|key|name|namespace|owner)\}/g, (_, k: keyof PortalValues) => {
    const v = values[k];
    if (!v) missing = true;
    return encodeURIComponent(v ?? '');
  });
  return missing ? '' : href;
}
