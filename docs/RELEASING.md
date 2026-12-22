# Releasing Hyper Stack

## Publish a version

```powershell
git tag v0.1.0
git push origin v0.1.0
```

The `release` workflow (`.github/workflows/release.yml`) then builds, signs and notarizes the Mac programs on a Mac (`.github/workflows/mac.yml`), runs the tests, builds `hyper.exe` with the version injected, and publishes a GitHub Release containing:

| Asset | Purpose |
| --- | --- |
| `hyper-windows-amd64.zip` | the exe |
| `HyperStack-mac.dmg` | `Hyper Stack.app` for Apple Silicon and Intel, signed and notarized |
| `hyper-darwin-arm64`, `hyper-darwin-amd64` | the signed Mac programs `install.sh` downloads |
| `install.sh` | the Mac Terminal installer |
| `checksums.txt` | SHA-256 of the downloads; the installers refuse a file that does not match |
| `install.ps1` | the installer developers run |
| `redis-darwin.tar.gz` | Redis for macOS, built and signed by `mac.yml` (Redis publishes no Mac build) |

To rehearse without publishing, run `.\scripts\build.ps1 -Version 0.1.0` and `.\scripts\test-release.ps1`.

## Mac signing

`scripts/mac-app.sh` needs these repository secrets. Without them it only ad-hoc signs, and Gatekeeper blocks a downloaded app.

| Secret | What it is |
| --- | --- |
| `MACOS_CERT_P12` | the **Developer ID Application** certificate and its key, exported as `.p12`, base64 encoded |
| `MACOS_CERT_PASSWORD` | the password of that `.p12` |
| `APPLE_API_KEY` | the text of the App Store Connect API key (`.p8`) used for notarization |
| `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID` | shown next to that key in App Store Connect |

Keep the `.p12`, the `.p8` and the password out of the repository. The certificate expires: make a new one and replace the two `MACOS_CERT_*` secrets before then.

## Updating developers

From version 0.9.1 on, Hyper Stack looks for a newer release by itself (when the window opens, then every six hours) and shows **Update to vX**; `hyper update` does the same from a terminal. It reads the release that `releases/latest` points to, so a release is offered as soon as it is published, and only a version newer than the running one is.

The update downloads the release's own files (`hyper-windows-amd64.zip`, `HyperStack-mac.dmg`, or `hyper-darwin-<arch>` for a Terminal install), refuses any that does not match `checksums.txt`, and then:

- on Windows and for a Terminal install on a Mac, runs the new program's `self-install`, which stops the dashboard, replaces the program and starts the dashboard again;
- for `Hyper Stack.app`, stops the app, puts the app from the DMG in its place and opens it again.

Re-running `install.ps1` still works and does the same. Projects, databases, settings and the certificate are untouched either way.

## Known gaps

- **Windows is not code-signed.** Windows SmartScreen warns on first run. To sign: buy a code-signing certificate, store it as a repository secret, and add a signing step (for example `signtool`) in `release.yml` between "Build" and "Publish". Do this before wide rollout.
- **Intel Macs** are built but not tested in CI.
- **Public repository.** Anyone can download releases without an account; the installers verify the SHA-256 checksum from `checksums.txt` before installing.
- No automatic update check yet; announce new versions to the team.
