// entityMiraURL lives apart from delivery.ts so the shell can import it
// without pulling every delivery label into the first download.

/**
 * entityMiraURL is the Mira address a service page may link to: only for a
 * caller whose permissions hide nothing. Mira has no sign-in and matches by
 * name, so a hidden same-named service would be one click away.
 */
export function entityMiraURL(caps: { miraURL?: string; auth?: { hidden?: boolean } } | null | undefined): string {
  return caps && !caps.auth?.hidden ? caps.miraURL ?? '' : '';
}
