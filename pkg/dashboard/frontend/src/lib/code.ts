import { zip } from './zip.ts';

/** One declaration file the Code drawer shows, as the registry holds it. */
export interface CodeFile { name: string; kind?: string; text: string }

/**
 * kustomizeBundle is every file plus a kustomization.yaml listing them, zipped: unzip it
 * into a GitOps repository and `kustomize build` renders the same declarations.
 */
export function kustomizeBundle(files: readonly CodeFile[]): Uint8Array<ArrayBuffer> {
  const kustomization = `apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources:\n${files.map((f) => `  - ${f.name}`).join('\n')}\n`;
  // zip builds its bytes in a fresh ArrayBuffer.
  return zip([{ path: 'kustomization.yaml', text: kustomization }, ...files.map((f) => ({ path: f.name, text: f.text }))]) as Uint8Array<ArrayBuffer>;
}
