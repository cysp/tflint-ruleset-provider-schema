# Development

## Try a local build

From this checkout, use the Go version in `go.mod` to build into TFLint's
manual plugin directory:

```sh
mkdir -p ~/.tflint.d/plugins
go build -o ~/.tflint.d/plugins/tflint-ruleset-provider-schema .
```

In the initialized Terraform root, enable the local binary in `.tflint.hcl`
and run `tflint`:

```hcl
plugin "provider-schema" {
  enabled = true
}
```

## Test

`go test ./...` runs the unit tests. With Terraform and TFLint on your PATH,
run the executable tests and unit tests together:

```sh
go test -race -shuffle=on -count=1 -tags=integration ./...
```

The executable tests create temporary roots. They install pinned, released providers
and compare lint diagnostics with local Terraform plans before and after a
correction. The controlled schema fixture exercises cases such as two providers
offering the same resource type.

When changing expression evaluation, check a value that TFLint can compute but
Terraform defers until apply. For a protected selector, vary a harmless input
and compare the complete diagnostics, including their source ranges. Also check
that a protected field value leaves its independently authored key reportable.
For generated objects, vary how the body is built independently of which
elements exist. Check both a surviving typo and one excluded or overwritten.

For Go changes, run `golangci-lint run` and `golangci-lint fmt --diff` with
the [pinned linter](.golangci-lint-version). The [CI workflow](.github/workflows/ci.yml)
also checks module tidiness, builds the plugin, runs govulncheck and tests the
packaged plugin.

## Release

To rehearse the build locally, use the Go version in `go.mod`, the GoReleaser
and TFLint versions in [.tool-versions](.tool-versions), and `jq`, `unzip`
and `shasum`.

```sh
goreleaser check
goreleaser release --snapshot --clean
bash scripts/verify-release.sh
```

The snapshot and publisher verify the eight TFLint archives, their SHA-256
checksums, and the executable name, OS and architecture inside each ZIP.
The verifier loads the host binary through TFLint and checks the plugin name
and version.

When changing Go or its dependencies, review the modules listed by `go version -m`
on the release binaries and update [third-party notices](LICENSE-THIRD-PARTY.txt)
for changes to their licenses, notices, and embedded code or data. Include
applicable notices from the Go distribution. The snapshot check compares both
license files in each archive with the repository copies.

### Publish a GitHub release

1. Run [Prepare release PR](.github/workflows/prepare-release-pr.yml) on
   `main` when you want to release. If more changes land before the release PR
   merges, run it again to refresh the changelog.

   ```sh
   gh workflow run prepare-release-pr.yml --repo cysp/tflint-ruleset-provider-schema --ref main
   ```

2. Review the version, changelog and compatibility notes. The initial version
   is `0.1.0`. Merging the release PR approves publication. A maintainer may
   merge their own release PR.
3. The [CI workflow](.github/workflows/ci.yml) checks the merged commit. After
   the `ci` gate succeeds, Release Please creates the tag and draft release,
   then dispatches [Publish release](.github/workflows/release.yml) at the
   tag. GoReleaser uploads the platform archives and `checksums.txt` to the
   draft. The publisher verifies the digest of the manifest and every asset it
   lists, attests the archives and manifest, and publishes the reviewed notes.
   Additional attachments can accompany a release.
4. Check that the publisher’s installation job passes before announcing the
   release. It uses a fresh plugin directory and runs `tflint --init` with the
   published version and `signature = "attestation"`. TFLint verifies the
   checksum manifest’s attestation and the downloaded archive’s digest.
   [TFLint installer](https://github.com/terraform-linters/tflint/blob/v0.66.0/plugin/install.go)

### Recovery

- If CI or release preparation fails, fix the cause and rerun the failed job.
  If the tag or draft already exists, inspect both before retrying release
  creation.
- Before a manual publisher dispatch, confirm the tag resolves to the release
  PR’s merge commit and CI passed for that SHA. If the tag exists but the
  draft is missing, restore the draft with the tag as its title, the prerelease
  flag off and the approved release notes. Check for a publisher already
  running, then dispatch `gh workflow run release.yml --repo cysp/tflint-ruleset-provider-schema --ref vX.Y.Z`
  if needed.
- While the release is a draft, rerun failed publisher jobs to rebuild and
  verify its assets. After publication, retry a failed installation check on
  the existing release. Preserve published assets and tags. A source or
  workflow correction after tagging needs a new version.
- After confirming publication, remove `autorelease: pending` from the merged
  release PR if it remains. Release Please can create the draft before failing
  to update the PR’s labels. A merged PR with that label prevents it from
  opening the next release PR.

### Repository setup

In repository provisioning, require the `ci` check on `main`, reserve `v*`
tag creation to `cysp` and `cyspbot-releaser`, and protect those tags
against updates and deletion by all actors. Keep GitHub immutable releases
enabled so published archives and checksums stay pinned.
[Repository provisioning](https://github.com/chikachow/infrastructure/tree/main/github/cysp)

Install the `cyspbot-releaser` GitHub App on this repository with Contents
and Pull requests write access. Its OIDC broker policy must authorize
`prepare-release-pr.yml` for manual dispatch and `ci.yml` for push and manual
dispatch. Both call `release-please.yml` on `main`. The unprotected
`release-preparation` environment identifies the token-requesting job to the
broker.
[Broker policy](https://github.com/chikachow/github-app-token-broker-deploy/blob/main/src/token-issuance-policy.ts)
