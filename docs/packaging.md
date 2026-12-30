# Packaging

`frontend/images/logo.svg` is the source logo. The checked-in `frontend/images/logo.png` is the raster asset used
by Windows executable resources and MSIX package icons. Windows builds also generate an ignored
`rsrc_windows_amd64.syso` file from `frontend/images/logo.png`. The resource embeds the AI Gauge icon and Windows file metadata into `ai-gauge.exe`. Install the
resource generator once with `go install github.com/tc-hib/go-winres@v0.3.3` if it is not already
available.
The MSIX manifest supplies the Store icons on its own, so the PR-check workflows (`msix.yml`,
`pull-request.yml`) skip this step for speed. The release workflow (`release.yml`) does not skip
it: `ai-gauge.exe` is also uploaded to GitHub Releases as the portable executable, and without the
embedded resource that file has no icon at all in Explorer/the taskbar.

`.\build.ps1 checks` also creates a local MSIX and verifies that its package name and staged
manifest version match the requested version (local builds default to the version in `VERSION`). Local packages use
an explicit suffix such as `dist/ai-gauge_0.2.4.0_x64_local.msix`; the release workflow alone
produces the canonical `ai-gauge_0.2.4.0_x64.msix` asset. The versioned local package remains in
`dist/` for inspection. Remove generated packaging output explicitly when it is no longer needed:

```powershell
.\build.ps1 clean
```

Build a local MSIX package directly with:

```powershell
.\build.ps1 package
```

The `VERSION` file is the application version source of truth. For example, `0.2.1` becomes the release
tag `v0.2.1` and the four-part MSIX version `0.2.1.0`; pass `build.ps1 -Version` to override it locally. The staging directory is `dist/staging/`; the generated package is written
to `dist/` and ignored by Git.

The packaging script locates `makeappx.exe` from the Windows SDK. If it is not on `PATH`, pass its
full path through the existing packaging script parameter. `signtool.exe` is only needed when
creating a locally signed package.

## Releases

Each release is a pull request that changes two things:

1. `VERSION`: the new `X.Y.Z` version
2. `ReleaseNotes` in `hack/msstore/submission-overrides.yaml`: the Store release notes for that version

The pull request checks fail when only one of them changes, when the version does not increase, or when
it is already released. Merging the pull request starts the release. Do not push `v*` tags by hand: the
workflow creates the tag, and it skips a version whose tag already exists on another commit.

If a job fails, rerun the failed jobs of that workflow run.

The `Release` GitHub Actions workflow (`.github/workflows/release.yml`) builds the MSIX and the
standalone portable executable (`ai-gauge_<version>_x64.exe`). It attaches the executable and its
`SHA256SUMS.txt` to the GitHub release, creating the release or, if it already exists (for example
created from the GitHub UI), uploading to it. It publishes the MSIX to the Microsoft Store, which
signs it; the unsigned MSIX is not attached to the GitHub release because it cannot be installed as is.

The workflow also submits each release to the `jmnote.ai-gauge` package in
[winget-pkgs](https://github.com/microsoft/winget-pkgs) with `wingetcreate update`, pointing at the
portable executable. This needs a `WINGET_TOKEN` secret: a classic personal access token with the
`public_repo` and `workflow` scopes, which `wingetcreate` uses to sync a fork of winget-pkgs, push to
it, and open the pull request. GitHub requires `workflow` when the synced commits change workflow
files. The new version is available from winget once that pull request is merged.

If the `winget` job fails, fix the cause and rerun only that job:

- `Token was invalid`: create a new token and update the `WINGET_TOKEN` secret.
- `The forked repository could not be synced`: run
  `gh repo sync <owner>/winget-pkgs --branch master` for the fork owned by the token's account.

The portable `.exe` runs unsigned and needs no installation - unlike the MSIX, which either goes through
Store certification or needs a certificate matching the package Publisher installed and trusted
first. Running the portable `.exe` still triggers SmartScreen on a machine that has not seen it
before; that is a separate, much smaller prompt than installing a certificate.

> For Microsoft Store publishing, Partner Center credentials, and submission details, see
> [`hack/msstore/msstore.md`](../hack/msstore/msstore.md).
