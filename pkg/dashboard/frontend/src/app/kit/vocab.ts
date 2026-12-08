// One signature vocabulary for every page (code-quality D5): only a verified signature is fine. Unsigned is unknown, a
// signer nobody trusts is a warning, and a dangling referrer or a signature that does not match is an error.
export type Sig = [tone: string, word: string];
export const SIG: Record<string, Sig> = {
  verified: ['ok', 'signature verified'], signed: ['ok', 'signed'],
  untrusted: ['warn', 'signed, but the signer is not a trusted publisher'],
  unverified: ['err', 'signature not verified'], invalid: ['err', 'invalid: the signature does not match the content'],
  dangling: ['err', 'dangling: the subject is not in its repository'],
  unsigned: ['unknown', 'unsigned'], 'not-checked': ['unknown', 'signature not checked'],
  unknown: ['unknown', 'unknown: Pacto could not check the signature'],
};
// sigOf reads a verdict, or an event whose dangling flag outranks its verdict; a verdict it does not know reads unknown.
export const sigOf = (e?: string | { verdict?: string; dangling?: boolean } | null): Sig => SIG[(typeof e === 'string' ? e : e?.dangling ? 'dangling' : e?.verdict) ?? ''] ?? SIG.unknown;
