# Installation

Install the `pacto` command-line tool (CLI). Use the installer script: it installs `pacto` and the plugins with one command. The other two ways need Go and suit contributors.

| Method | Installs | `pacto version` reports |
|---|---|---|
| [Installer script](#via-installer-script) | `pacto` plus both official plugins | the release you installed |
| [`go install`](#via-go) | `pacto` only | `dev`, with commit and date `unknown` |
| [From source](#from-source) | `pacto` only | version, commit and date from your checkout |

To look first, open the [live dashboard demo](examples/dashboard-demo.md). It runs Pacto in your browser.

## Via installer script

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh | bash
```

This puts three programs in `/usr/local/bin`: `pacto`, `pacto-plugin-schema-infer` and `pacto-plugin-openapi-infer`. The script checks each download's SHA-256 checksum first. If a plugin fails to install, the script warns and still installs `pacto`.

Pass `--version` for a specific release: `bash -s -- --version v4.0.0`. The CLI, the charts and the images each have their own version numbers. See [Versions](#versions).

!!! warning "If the script cannot find a version (GitHub API rate limit)"
    The script asks the GitHub API for the latest version. Without a token GitHub allows 60 requests per hour per IP address, so on a shared network it can fail with `Failed to fetch latest version`. Set `GH_TOKEN` to any GitHub token and run it again:

    ```bash
    curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh \
      | GH_TOKEN="$(gh auth token)" bash
    ```

### Installing without sudo

The installer calls `sudo` to write to `/usr/local/bin`. To install into your home directory with no `sudo` at all:

```bash
curl -fsSL https://raw.githubusercontent.com/TrianaLab/pacto/main/scripts/get-pacto.sh \
  | PACTO_INSTALL_DIR="$HOME/.local/bin" bash -s -- --no-sudo
```

`$HOME/.local/bin` must be on your `PATH`, and the directory must already exist.

## Via Go

```bash
go install github.com/trianalab/pacto/v4/cmd/pacto@latest
```

Requires [Go 1.27.4](https://go.dev/dl/) or later. The binary is placed in `$GOBIN` (typically `~/go/bin`).

!!! warning "`go install` builds report as `dev`"
    `pacto version` prints `Pacto: dev` and `pacto update` refuses to run. Use the installer script if you need version metadata.

## From source

Requires Go 1.27.4 or later, `make` and `git`.

```bash
git clone https://github.com/TrianaLab/pacto.git
cd pacto
make build
```

`make build` installs into `$GOBIN` (typically `~/go/bin`) and stamps the version, commit and build date.

## Versions

Pacto uses three version numbers:

| Version | What it versions | Current major |
|---|---|---|
| `pactoVersion` | The contract format, set in each `pacto.yaml` | `"2.0"`, `"2.1"`, `"2.2"`, `"2.3"`, `"2.4"`, `"2.5"` and `"2.6"` |
| Pacto core | The `pacto` CLI and the Go library `github.com/trianalab/pacto/v4` | 4.x |
| Kubernetes integration | The operator, its Helm chart and delivery | 7.x |

The version selector at the top of these docs follows Pacto core.

A contract with `pactoVersion: "2.1"` needs Pacto core 4.1.0 or later and
operator 6.1.0 or later. A contract with `pactoVersion: "2.2"` needs Pacto core
4.3.0 or later and operator 6.3.0 or later. A contract with `pactoVersion: "2.3"`
needs Pacto core 4.4.0 or later and operator 6.4.0 or later. A contract with
`pactoVersion: "2.4"` needs Pacto core 4.5.0 or later and operator 6.5.0 or
later. A contract with `pactoVersion: "2.5"` needs Pacto core 4.6.0 or later and
operator 6.6.0 or later. A contract with `pactoVersion: "2.6"` needs Pacto core
4.7.0 or later and operator 7.0.0 or later. Older releases reject it. The integration's
[version compatibility table](integrations/kubernetes/upgrade.md#version-compatibility)
lists the current releases. The [support policy](support-policy.md) says how
long each version is supported.

## Verify the installation

```bash
pacto version
```

The first line should match the release you installed, or say `dev` if you used `go install`. If it names an older release, an earlier copy is ahead on your `PATH`: `which pacto` shows which one won.

## Installing the official plugins

The two official plugins (`pacto-plugin-schema-infer` and `pacto-plugin-openapi-infer`) are separate binaries from the [pacto-plugins](https://github.com/TrianaLab/pacto-plugins) repository.

| Install method | Plugins |
|----------------|---------|
| [Installer script](#via-installer-script) | Installed (best-effort) |
| [`go install`](#via-go) | Not installed |
| [From source](#from-source) | Not installed |

Without them, `pacto generate schema-infer` fails with `plugin "schema-infer" not found`. To install by hand, download from [pacto-plugins releases](https://github.com/TrianaLab/pacto-plugins/releases) and put them on your `PATH`. See [Plugins](plugins.md).

## Update the CLI

```bash
pacto update              # latest release
pacto update v4.0.0       # a specific version
```

This verifies the new binary's SHA-256 before replacing the current one. A `go install` build cannot use it; re-run `go install github.com/trianalab/pacto/v4/cmd/pacto@latest` instead.

## Uninstall

Pacto has no uninstaller. Remove the binaries, then the state they wrote:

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

The last two follow `XDG_CONFIG_HOME` and `XDG_CACHE_HOME` where you set them. Removing `~/.config/pacto` deletes stored registry credentials; run [`pacto logout <registry>`](cli-reference.md#pacto-logout) first if you would rather drop them one registry at a time.

## Supply chain: signatures, provenance and checksums { #supply-chain-what-is-signed-and-what-is-not }

Check what ships with each release artifact before you rely on a signature:

| Artifact | What ships with it |
| --- | --- |
| `ghcr.io/trianalab/pacto/operator` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/charts/pacto-operator` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/delivery` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/dashboard` | Cosign signature (keyless), SLSA build provenance and a signed SPDX SBOM |
| `ghcr.io/trianalab/pacto/external-catalog` | Cosign signature (keyless) |
| `ghcr.io/trianalab/pacto/starter-catalog` | Cosign signature (keyless), and one on each entry under `ghcr.io/trianalab/pacto/catalog/` |
| CLI binaries on the GitHub release | `checksums.txt` (SHA-256), an SPDX SBOM and SLSA build provenance. **No Cosign signature.** |
| `ghcr.io/trianalab/pacto/dashboard-contract`, `operator-contract`, `promoter-contract` and `evidence-contract` | Nothing. **Unsigned.** |
| The demo contract bundles (`ghcr.io/trianalab/pacto/<service>`) | Nothing. **Unsigned.** |

The release workflow signs the three images, the chart, the default external catalog and the starter catalog with its entries with [Cosign](https://docs.sigstore.dev/cosign/) "keyless" signing: the signature is tied to the GitHub workflow that built the image, so you store no key. Verifying it proves *who built it*:

```bash
cosign verify \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version>
```

A successful run prints the certificate subject and the workflow ref it was issued to. Any other output, including `no signatures found`, means do not deploy it.

### Image SBOMs

The release workflow attaches an SPDX SBOM to each of the three images as a Cosign attestation, signed with the same keyless identity as the image. The SBOM lists the packages of the image's `linux/amd64` variant. Check it and read it with:

```bash
cosign verify-attestation --type spdxjson \
  --certificate-identity-regexp '^https://github\.com/TrianaLab/pacto/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/trianalab/pacto/operator:<version> | jq -r '.payload | @base64d | fromjson | .predicate.name'
```

### Build provenance

The release workflow records SLSA build provenance as GitHub artifact attestations for the CLI binaries, `checksums.txt` and the three images. The provenance names the workflow, the run and the commit it built from. Verify a binary or an image with the [GitHub CLI](https://cli.github.com/). First look up the commit the version's tag points at, then pass it to `--source-digest`. Use `v<version>` for the CLI and the dashboard, `integrations/kubernetes/v<version>` for the operator and delivery images:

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

An empty `--source-digest` turns the commit check off without a warning. `${sha:?tag not found}` stops the command when the tag lookup returned nothing. The identity pins the release workflow on `main`, and `--source-digest` pins the tag's commit.

The command exits with status 0 and prints `✓ Verification succeeded!` when the provenance verifies. Any other exit status means do not run it. Scripts should check the exit status, or add `--format json` and read `.[].verificationResult.statement.predicateType`, which is `https://slsa.dev/provenance/v1`.

Core v4.5.0, Kubernetes v6.5.0 and earlier releases carry no attestation. The first attested release is the one whose [core changelog](https://github.com/TrianaLab/pacto/blob/main/release/units/pacto-core/CHANGELOG.md) or [Kubernetes changelog](https://github.com/TrianaLab/pacto/blob/main/release/units/k8s-module/CHANGELOG.md) entry announces SLSA build-provenance attestations.

To check that a download matches the release page, use the checksum:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
```

`pacto update` performs the checksum check, and `gh attestation verify` proves who built the binary. For a release without an attestation, `checksums.txt` proves only that the download matches what the release published and says nothing about who built it, so build from source at the tag if that matters.

---

Next: [Quickstart](quickstart.md).
