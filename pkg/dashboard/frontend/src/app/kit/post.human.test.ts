// The render-time humanizer (W28, RC22): whichever component drew a raw form, the page reads it in words, and what a
// person copies (code, a field, .mono, the Code view) stays as written.
import { describe, it, expect } from 'vitest';
import { humanizeText } from './post.ts';

describe('humanizeText', () => {
  it('reads raw forms in words outside code and keeps code as written', () => {
    document.body.innerHTML = '<p id="a">Expires after 168h; the target is notFound for the apiserver.</p><p id="m">Application/vnd.oci.image.manifest.v1+json</p><code id="c">168h notFound</code><span class="mono" id="k">dashboard.auth.oidc.issuerURL</span><input id="i" value="168h">';
    humanizeText();
    const t = (id: string) => document.getElementById(id)!.textContent;
    expect(t('a')).toBe('Expires after 7 days; the target is not found for the API server.');
    expect(t('m')).not.toMatch(/application\/vnd/i);
    expect(t('c')).toBe('168h notFound');
    expect(t('k')).toBe('dashboard.auth.oidc.issuerURL');
    expect((document.getElementById('i') as HTMLInputElement).value).toBe('168h');
    document.body.innerHTML = '<p id="r">Widen the range of chargebacks-service and run pacto ci.</p>';
    humanizeText();
    expect(t('r')).toBe('Widen the range of chargebacks-service (Ask an agent has the command).');
    document.body.innerHTML = '<p id="p">approve or remove it (pacto cluster list) now; it sets spec.kubeConfig. Application/vnd.oci.image.manifest.v1+jsons</p>';
    humanizeText();
    expect(t('p')).toBe('approve or remove it now; it sets the kube config. OCI image manifests');
    // the whole dotted key is read, never a camelCase part of it ('delivery break glass.enabled')
    document.body.innerHTML = '<p id="k">break-glass is off in this installation (delivery.breakGlass.enabled)</p>';
    humanizeText();
    expect(t('k')).toBe('break-glass is off in this installation (the Emergency access setting)');
    document.body.innerHTML = '<p id="s">Application/spdx+jsons</p>';
    humanizeText();
    expect(t('s')).toBe('SPDX SBOMs');
  });
});
