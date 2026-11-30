# Installation

Install the `pacto` CLI and its two plugins with one command, check what you
installed and keep it up to date.

Pick one of three ways in, then check the release with `pacto version`. The
boxes also cover updates, removal and how to check who built a release. To run
Pacto on Kubernetes, see [Install the operator](integrations/kubernetes/installation.md).

Select a box for its commands:

```mermaid
flowchart LR
    %% caption: Three ways in, one check that you run the release you expect.
    accTitle: Installing Pacto
    accDescr: Install with the script, with go install or from source, verify with pacto version, then update or uninstall. Every release artifact ships with signatures, provenance or checksums.
    subgraph ways["Three ways in"]
        direction TB
        script("Installer script"):::core
        go("go install"):::external
        src("From source"):::service
    end
    script --> verify{{"pacto version"}}:::gate
    go --> verify
    src --> verify
    subgraph after["Then"]
        direction TB
        update("Update"):::core
        uninstall("Uninstall"):::service
        versions("Versions"):::service
        supply[("Signatures")]:::registry
    end
    verify --> update
    verify --> uninstall
    verify -.-> versions
    verify -.-> supply
```

- The installer script is the quickest way in and also installs the two official plugins.
- `go install` and a source build install the CLI alone, with no plugins.
- `pacto version` names the release you run; an older one means another copy comes first on your `PATH`.
- `pacto update` checks the new binary's SHA-256 before it replaces the old one.
- The operator, delivery and dashboard images carry Cosign signatures; CLI binaries ship checksums and build provenance.

<!-- TODO(494-rebase): say core 5.x and `go install github.com/trianalab/pacto/v5/cmd/pacto@latest` once the /v5 module path lands, and link MIGRATION.md "Core 5" for upgrades from 4.x. -->

<div class="pd-details" markdown>
<section data-for="script" data-kicker="Recommended" markdown>

## Via installer script

The script checks each download's SHA-256 checksum and puts `pacto` and the two [official plugins](plugins.md) in `/usr/local/bin`. Pass `--version` for a specific release: `bash -s -- --version v4.0.0`.

!!! warning "If the script cannot find a version (GitHub API rate limit)"
    On a shared network the unauthenticated GitHub API limit can make the script fail with `Failed to fetch latest version`. Set `GH_TOKEN` to any GitHub token and run it again:

    ```bash
    curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh \
      | GH_TOKEN="$(gh auth token)" bash
    ```

### Installing without sudo

To install into your home directory without `sudo`:

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh \
  | PACTO_INSTALL_DIR="$HOME/.local/bin" bash -s -- --no-sudo
```

The directory must exist and be on your `PATH`.

</section>
<section data-for="go" data-kicker="Go toolchain" markdown>

## Via Go

```bash
go install github.com/trianalab/pacto/v4/cmd/pacto@latest
```

This needs [Go 1.27.4](https://go.dev/dl/) or later and writes the binary to `$GOBIN` (typically `~/go/bin`). It installs no plugins, `pacto version` prints `Pacto: dev` and `pacto update` refuses to run.

</section>
<section data-for="src" data-kicker="Go toolchain" markdown>

## From source

This needs Go 1.27.4 or later, `make` and `git`.

```bash
git clone https://github.com/TrianaLab/pacto.git
cd pacto
make build
```

`make build` installs into `$GOBIN` with the version, commit and build date. It installs no plugins.

</section>
<section data-for="verify" data-kicker="Check" markdown>

## Verify the installation

```bash
pacto version
```

The first line names the release you installed, or `dev` after `go install`. An older release means an earlier copy is ahead on your `PATH`; `which pacto` shows it.

</section>
<section data-for="update" data-kicker="Keep current" markdown>

## Update the CLI

```bash
pacto update              # latest release
pacto update v4.0.0       # a specific version
```

`pacto update` checks the new binary's SHA-256 before it replaces the current one. After `go install`, run `go install` again instead.

</section>
<section data-for="uninstall" data-kicker="Remove" markdown>

## Uninstall

Remove the binaries, then the state they wrote:

```bash
# 1. The binaries (adjust the directory if you set PACTO_INSTALL_DIR, or use
#    ~/go/bin if you installed with `go install` or `make build`).
sudo rm -f /usr/local/bin/pacto \
           /usr/local/bin/pacto-plugin-schema-infer \
           /usr/local/bin/pacto-plugin-openapi-infer

# 2. Registry credentials and the update-check timestamp.
rm -rf ~/.config/pacto

# 3. The pulled-bundle cache.
rm -rf ~/.cache/pacto
```

The last two follow `XDG_CONFIG_HOME` and `XDG_CACHE_HOME`. To drop credentials one registry at a time, run [`pacto logout <registry>`](cli-reference.md#pacto-logout) instead.

</section>
<section data-for="supply" data-kicker="Supply chain" markdown>

## Supply chain: signatures, provenance and checksums { #supply-chain-what-is-signed-and-what-is-not }

Each release artifact ships with these checks:

| Artifact | What ships with it |
| --- | --- |
| `ghcr.io/trianalab/pacto/operator` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/charts/pacto-operator` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/delivery` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/dashboard` | Cosign signature (keyless) and SLSA build provenance |
| `ghcr.io/trianalab/pacto/external-catalog` | Cosign signature (keyless) |
| CLI binaries on the GitHub release | `checksums.txt` (SHA-256), an SPDX SBOM and SLSA build provenance. **No Cosign signature.** |
| `ghcr.io/trianalab/pacto/dashboard-contract` | Nothing. **Unsigned.** |
| The demo contract bundles (`ghcr.io/trianalab/pacto/<service>`) | Nothing. **Unsigned.** |

The release workflow signs with [Cosign](https://docs.sigstore.dev/cosign/) keyless signing, which ties each signature to the workflow that built the artifact. Verify who built an image:

```bash
cosign verify \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version>
```

Any output other than the certificate subject and workflow ref, such as `no signatures found`, means do not deploy it.

### Build provenance

SLSA build provenance names the workflow, run and commit that built an artifact. Verify it with the [GitHub CLI](https://cli.github.com/), passing the commit of the version's tag to `--source-digest`: `v<version>` for the CLI and the dashboard, `integrations/kubernetes/v<version>` for the operator and delivery images:

```bash
sha="$(git ls-remote https://github.com/TrianaLab/pacto refs/tags/v<version> | cut -f1)"
gh attestation verify pacto_darwin_arm64 --repo TrianaLab/pacto \
  --cert-identity https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main \
  --source-digest "${sha:?tag not found}" --deny-self-hosted-runners
k8s_sha="$(git ls-remote https://github.com/TrianaLab/pacto refs/tags/integrations/kubernetes/v<version> | cut -f1)"
gh attestation verify oci://ghcr.io/trianalab/pacto/operator:<version> --repo TrianaLab/pacto \
  --cert-identity https://github.com/TrianaLab/pacto/.github/workflows/release.yml@refs/heads/main \
  --source-digest "${k8s_sha:?tag not found}" --deny-self-hosted-runners
```

`${sha:?tag not found}` stops the command when the tag lookup returns nothing, since an empty `--source-digest` turns the commit check off. The command exits 0 and prints `✓ Verification succeeded!` when the provenance verifies; any other status means do not run it. Core v4.5.0, Kubernetes v6.5.0 and earlier carry no attestation.

To check that a download matches the release page, use the checksum:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
```

A checksum shows only that the download matches the release page. For a release without an attestation, build from source at the tag when who built it matters.

</section>
<section data-for="versions" data-kicker="Versions" markdown>

## Versions

| Version | What it versions | Current major |
|---|---|---|
| `pactoVersion` | The contract format, set in each `pacto.yaml` | `"2.0"`, `"2.1"`, `"2.2"`, `"2.3"`, `"2.4"`, `"2.5"` and `"2.6"` |
| Pacto core | The `pacto` CLI and the Go library `github.com/trianalab/pacto/v4` | 4.x |
| Kubernetes integration | The operator, its Helm chart and delivery | 7.x |

A contract with `pactoVersion: "2.1"` needs Pacto core 4.1.0 or later and
operator 6.1.0 or later. A contract with `pactoVersion: "2.2"` needs Pacto core
4.3.0 or later and operator 6.3.0 or later. A contract with `pactoVersion: "2.3"`
needs Pacto core 4.4.0 or later and operator 6.4.0 or later. A contract with
`pactoVersion: "2.4"` needs Pacto core 4.5.0 or later and operator 6.5.0 or
later. A contract with `pactoVersion: "2.5"` needs Pacto core 4.6.0 or later and
operator 6.6.0 or later. A contract with `pactoVersion: "2.6"` needs Pacto core
4.7.0 or later and operator 7.0.0 or later. Older releases reject it. The integration's
[version compatibility table](integrations/kubernetes/upgrade.md#version-compatibility)
lists the current releases, and the [support policy](support-policy.md) says how
long each version is supported.

</section>
</div>

## Try it

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh | bash
pacto version   # the first line names the release you installed
```

## Next

Write your first contract in the [Quickstart](quickstart.md).
