// Per-cluster status words for meta.clusters: the Cluster filter caption on the
// Services and Targets lists and the Clusters block on Data sources, plus the
// member join rows (514-S3) that block shows.

// shellQuote leaves a plain word alone and single-quotes anything else, so a copied
// command never runs what a value carries.
function shellQuote(s: string): string {
  return /^[A-Za-z0-9._:/-]+$/.test(s) ? s : `'${s.replaceAll("'", `'\\''`)}'`;
}

/** approveCommand is the command that approves a member: it names the key the person
 *  checked (--key), when given the display name (--name), and the registry the hub read
 *  (--registry), without which the command does not run. */
export function approveCommand(uid: string, name: string, keyID: string, registry: string): string {
  const parts = ['pacto cluster approve', shellQuote(uid), '--key', shellQuote(`sha256:${keyID}`)];
  if (name) parts.push('--name', shellQuote(name));
  if (registry) parts.push('--registry', shellQuote(registry));
  return parts.join(' ');
}

/** removeCommand is the person-signed removal of a joined member, as its Remove dialog hands it off. */
export function removeCommand(uid: string, registry: string): string {
  return ['pacto cluster remove', shellQuote(uid), ...(registry ? ['--registry', shellQuote(registry)] : [])].join(' ');
}

