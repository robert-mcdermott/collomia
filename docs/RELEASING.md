# Releasing Collomia

This guide defines the beta release process, artifact contract, verification
gates, and rollback procedure. The repository-root `VERSION` file is the
single source of truth. A release tag must match it exactly, including the
leading `v` and any prerelease suffix.

## Release contract

Every release draft contains:

- `collo-darwin-amd64`
- `collo-darwin-arm64`
- `collo-linux-amd64`
- `collo-linux-arm64`
- `collo-windows-amd64.exe`
- `collo-windows-arm64.exe`
- `checksums.txt`, covering all binaries and the SBOM
- `collomia.cdx.json`, the deterministic CycloneDX module SBOM

These names are an installer compatibility contract. Update `install.sh`,
`install.ps1`, installer tests, and user documentation together before changing
one.

GitHub Actions creates SLSA build-provenance attestations for every manifest
subject and a CycloneDX SBOM attestation for every binary. The signatures use a
short-lived Sigstore certificate issued from GitHub's workflow identity; no
long-lived signing secret is stored in the repository.

Apple notarization, Apple code signing, and Windows Authenticode signing are
not part of the beta workflow because they require separately managed platform
accounts and certificates. Do not describe the current raw binaries as
platform-signed.

## What the tag workflow enforces

`.github/workflows/release.yml` does not immediately publish a release. It:

1. Requires GitHub's API to report the exact release commit's signature as
   verified, then checks out the exact tag on Linux, macOS, and Windows.
2. Looks for a CI run that passed on this code. Without one it
   builds, tests without cached results, runs the race detector, runs `go vet`,
   and tests the native installer for each platform, and runs the performance
   baseline and the bounded parser fuzz campaigns. With one, those are not
   repeated.
3. Always verifies modules, runs `govulncheck` against the current
   vulnerability list, repeats the interruption tests twenty times, and runs
   the disk-exhaustion tests on macOS.
4. Requires a semantic tag equal to `VERSION` and requires the tagged commit
   to be contained in `origin/main`.
5. Cross-builds all six `CGO_ENABLED=0` artifacts with a commit-derived build
   timestamp, generates the SBOM, and verifies the complete checksum manifest.
6. Downloads and executes the produced artifact on Linux, macOS, and Windows,
   checking its embedded version and full commit identity.
7. Creates provenance/SBOM attestations and a **draft** GitHub Release.

PR/main CI and release qualification both call
`.github/actions/qualify/action.yml` for build, uncached tests, race detection,
vet, and installers. This keeps Windows race-test package concurrency and test
timeouts consistent. Passing PR/main CI is necessary but does not replace the
checks that only a release has: the source signature, the vulnerability scan,
the disk-exhaustion and longer interruption tests, and the artifact smoke tests.

A tag containing a prerelease suffix, such as `vX.Y.Z-beta.1`, produces a draft
marked as a prerelease. GitHub's `/releases/latest/download` URL continues to
refer to the latest stable, non-prerelease release. Beta users must pin the beta
tag explicitly.

### The same code is tested once

CI tests a pull request merged into `main`. If `main` does not move before the
merge, the merge commit holds the same files, and so does the tag. Testing them
again would repeat a run that passed, so CI on `main` and the tag workflow skip
it. `scripts/ci-already-passed.sh` decides, and its summary on the run links the
earlier run.

| Compared with files that passed CI | What runs |
| --- | --- |
| The same files | Nothing again |
| Only documents differ | The tests that read them, `scripts/test-documents.sh` |
| Anything else differs | Everything |

The documents are the Markdown files at the top of the repository and the
Markdown and PNG files under `docs/`. Markdown anywhere else is code: the
prompts in `internal/prompts/templates/` are compiled into the program.

- Files are compared by content, not by commit.
- The records are artifacts that CI's last job leaves after everything passed.
  They are trusted only from this repository's CI workflow, never from a fork,
  and only while that run's latest attempt is successful.
- They expire after 30 days, so old code is tested again on newer runners.
- If the lookup fails, everything is tested.
- To test the same code again, choose **Re-run all jobs** on the run. For a
  test that fails now and then, that is the way to look for it: repeated runs
  no longer happen by themselves.

## Prepare a release

1. On the release branch, update `VERSION` to the intended semantic version,
   for example `vX.Y.Z-beta.1`, and update release notes plus [beta
   limitations](BETA.md) if behavior changed.
1. Re-review [the feature and security summary](FEATURES.md) against the
   release and update its version and commit header. It is a hand-written
   prose summary rather than a generated artifact — unlike
   [the capability matrix](CAPABILITIES.md), which `collo capabilities
   --markdown` regenerates and a test keeps in step — so nothing else catches
   it going stale. It once claimed a policy setting that could make audit
   writes mandatory, which has never existed.
1. Refresh `UserAgent` in `internal/web/client.go` to the current desktop
   Chrome release if it has fallen more than a few major versions behind.
   Presenting a browser is what keeps `web_fetch` working against CDN rules
   that refuse non-browser clients, and a version old enough to look
   implausible starts attracting the same rules it exists to satisfy.
2. When CI has passed on the release PR, merge it using GitHub's
   **Create a merge commit** option. GitHub signs the resulting merge commit.
   Wait for CI on that exact commit; it skips the tests when the files are the
   ones the PR was tested with. Include version bumps and
   any CI fixes in the PR; if another fix is needed after merging, merge it
   through another PR before tagging. A local commit pushed afterward becomes
   the release source if you tag the new tip, and does not inherit the earlier
   merge commit's signature.
3. Use a clean checkout of that `main` commit for the tag. Do not tag or build
   a release from a normal working tree containing unrelated or untracked
   files.
4. Check GitHub's signature verdict for that exact checkout before tagging:

   ```sh
   release_commit="$(git rev-parse HEAD)"
   gh api "repos/robert-mcdermott/collomia/commits/$release_commit" \
     --jq '.commit.verification | {verified, reason}'
   ```

   Require `"verified": true` and `"reason": "valid"`. If the result is unsigned,
   stop and merge the final source through GitHub, or sign a new local commit
   with a key registered to your GitHub account and check it again after pushing.
   A local signature alone is insufficient: GitHub must recognize it. Do not
   amend an already published release commit to add a signature.

The recommended PR merge route needs no personal signing key for the **commit**:
[GitHub signs commits created through its web interface](https://docs.github.com/en/authentication/managing-commit-signature-verification).
Local commit signing and tag signing are separate options. The release workflow
accepts either GitHub-signed or locally signed commits when GitHub reports them
verified; it does not require every ancestor commit to be signed.

This check was missing from the earlier guide. v0.4.1 pointed to GitHub's verified
PR #33 merge (`f523696`), while v0.5.1 pointed to the unsigned local “Ubuntu CI fix”
commit (`db8f2f5`). Both tags were unsigned. v0.5.1's artifact attestations passed,
but they could not supply the commit-signature badge. Keep that published release
intact; the new signature gate applies to future tags containing this workflow.

Local preflight. CI on the release PR runs all of this on three platforms, so
use it to find a problem before pushing, not to repeat a run that passed:

```sh
git status --porcelain
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
scripts/test-install.sh
scripts/build-release.sh --skip-tests --clean
```

On Windows, also run:

```powershell
./scripts/test-install.ps1
```

The build script validates `VERSION`, runs tests unless `--skip-tests` is
explicitly supplied, cross-compiles into a private staging directory, and only
replaces `dist/` artifacts after every build succeeds. It embeds the current
commit date by default, making repeated clean builds from the same commit
deterministic. A tracked dirty worktree adds `-dirty` to the embedded commit.

Verify the local checksums and native binary:

```sh
cd dist
shasum -a 256 -c checksums.txt # use sha256sum --check on Linux
cd ..
./dist/collo-darwin-arm64 --version # select the native artifact
```

Local `build-release.sh` output intentionally contains binaries and checksums;
the tag workflow adds the standardized SBOM and attestations.

## Tag and create the draft

After the commit-signature check above passes, read the version directly from
the reviewed file. If you have configured a personal signing key, sign the tag
as well:

```sh
version="$(tr -d '[:space:]' < VERSION)"
git tag -s "$version" -m "Collomia $version"
git tag -v "$version"
git push origin "$version"
```

Configure a signing key and register it with your GitHub account before this
step if you want the tag's **Verified** badge. Signing an annotated tag with
`-s` is different from creating an unsigned annotated tag with `-a`.
GitHub must be able to verify the signature; a green Actions run does not sign
an unsigned tag. See GitHub's [tag signing instructions](https://docs.github.com/en/authentication/managing-commit-signature-verification/signing-tags).

If you use the recommended GitHub-signed merge commit and do not have a personal
tag-signing key, use `git tag -a "$version" -m "Collomia $version"` followed by
`git push origin "$version"` instead. The source commit still has GitHub's
Verified badge, as with v0.4.1; the annotated tag itself remains unsigned.

There are three independent checks:

- **Commit/tag signature:** identifies the source signer. A verified merge
  commit does not give an unsigned tag its own verified signature.
- **Artifact attestations:** bind downloaded bytes to this repository's build
  workflow and source commit, verified with `gh attestation verify` below.
- **CI status:** records which qualification jobs passed. It is neither of the
  signatures above. The release command's `--verify-tag` only checks that the
  remote tag exists; it does not sign or verify a cryptographic tag signature.

Do not move or recreate a tag after it has been pushed. Watch the Release
workflow. If qualification succeeds, open the generated draft and review:

- the tag, commit, title, and generated notes, including the source commit's
  **Verified** badge (open its commit link to inspect the signature);
- all eight expected assets;
- the three native artifact smoke-test results;
- checksum and attestation steps;
- supported platforms, installation instructions, breaking changes, security
  fixes, known limitations, and unsigned/notarization status.

Download the draft assets into a new directory and verify them instead of
relying on the original workflow workspace:

```sh
check_dir="$(mktemp -d)"
gh release download "$version" --dir "$check_dir"
(cd "$check_dir" && shasum -a 256 -c checksums.txt)
gh attestation verify "$check_dir/collo-darwin-arm64" \
  --repo robert-mcdermott/collomia \
  --signer-workflow robert-mcdermott/collomia/.github/workflows/release.yml
```

Run the downloaded native binary. Draft assets are not available through the
public `/releases/download/` URL used by installers, so publish only after the
draft and release notes are reviewed:

```sh
gh release edit "$version" --draft=false
```

For a stable release, confirm GitHub marks it Latest. A prerelease must remain
a prerelease and must not replace the stable `latest` installer target.

## Manual emergency publication

Prefer the tag workflow. If GitHub attestations are unavailable, do not claim
that manually uploaded files are attested. The source-commit signature check
still applies to manual publication. Build from a clean tagged checkout,
run the complete preflight on all available platforms, upload the exact
`dist/` artifacts as a draft, download them again, and verify them before
publication. Record the missing provenance in the release notes.

## Failed and withdrawn releases

- Start with `gh run view RUN_ID --log-failed` to distinguish test failures
  from build, attestation, or publication failures. A successful tag push can
  trigger a workflow that later fails before any release draft exists.
- For a transient runner failure, rerun the original workflow on the same
  immutable tag. A rerun uses the original tagged source and workflow: fixes
  merged into `main` afterward are not picked up. If source or workflow changes
  are required, merge them, pass CI, update `VERSION` for a new patch or
  prerelease, and create a fresh signed tag from that reviewed commit.
- Before publication, leave a failed release as a draft while investigating or
  delete only the draft. Never reuse its pushed version tag for different bits.
- After publication, prefer a new patch or prerelease version containing the
  correction. Mark the affected release notes clearly rather than silently
  replacing assets.
- For a serious security or data-loss defect, mark the release unavailable,
  publish an advisory, and provide a fixed version. The checksum and
  attestation identify bytes; they do not make an unsafe version safe.
- Test rollback by pinning the prior version. Never imply that replacing the
  executable reverses configuration, sessions, workspace mutations, or
  external side effects.

## Post-release verification

After publication:

1. Confirm every public asset downloads without authentication.
2. Verify every entry in `checksums.txt`.
3. Verify provenance for at least one artifact from each operating system.
4. Run the macOS/Linux installer with the exact tag and test the PowerShell
   installer on Windows.
5. Run `collo --version`, `collo doctor`, and a credential-free local smoke
   session.
6. Confirm README and documentation links use the published asset names.
7. Record any exception or manual step in the release notes.
