# Making a release

Releases are built by a GitHub Actions workflow that you start **by hand**:
[`.github/workflows/release.yml`](.github/workflows/release.yml). Nothing is released automatically
(no trigger on push, tag or schedule), so you decide when and what.

It is free for this repository: GitHub Actions has no minutes quota on public repositories.

## What the workflow does

1. Checks it runs from the `main` branch and that the version looks like `1.2.3` (or `1.2.3-rc.1`).
2. Checks that the tag `v<version>` and a release with that name do not exist yet.
3. Runs `go vet` and `go test`. **A failing test stops the release.**
4. Builds `dell-screen-manager.exe` with the version, commit and date embedded.
5. Checks that the built program really reports that version.
6. Packages `dell-screen-manager-v<version>-windows-amd64.zip` (the exe, `install.ps1`, both READMEs, the
   licence and `config.example.json`) and `SHA256SUMS.txt`.
7. Attests the build provenance (proof that the zip was built by this workflow from this repository).
8. Creates the GitHub release with generated notes, the zip and the checksums attached.

## Starting a release

1. Make sure what you want to release is on `main` and pushed.
2. On GitHub, open the repository, then the **Actions** tab.
3. In the left column, click **Release**.
4. Click the **Run workflow** button (right side, above the list of runs). A small form opens.
5. Leave **Use workflow from** on `main` and fill in:
   - **Version**: for example `1.0.0` (no leading `v`).
   - **Create the release as a draft**: ticked by default. A draft is visible only to you until you
     publish it, which lets you read the notes first. Untick it to publish straight away.
   - **Mark the release as a pre-release**: tick it for a test version such as `1.1.0-rc.1`.
6. Click the green **Run workflow** button. The new run appears after a few seconds; click it to follow it.
   It takes a few minutes. When it is green, the **summary** at the bottom of the run links to the release.
7. If you chose a draft: open **Releases** (right column of the repository page), click the pencil on the
   draft, read and edit the notes if you like, then click **Publish release**.

## Choosing the version number

`MAJOR.MINOR.PATCH`: increase PATCH for a fix, MINOR for a new feature that does not break anything,
MAJOR for a change that breaks existing configurations or usage. Use a suffix such as `-rc.1` for a
release candidate and tick *pre-release*. Versions are not reused: the workflow refuses a version that
already exists.

## Which version am I running?

- In the window: next to the title (hover for the commit and the date).
- On the command line: `dell-screen-manager.exe version`.
- In the tray icon's tooltip, and in `app.log` (the "starting version ..." line written at each launch).

A build made on your own machine reports `dev` (plus the commit, e.g. `dev (a1b2c3d)`); only the release
workflow puts a release number in the program. Compare it with the latest entry on the repository's
**Releases** page to know whether you are up to date.

## Checking a download

In the folder where you downloaded the files:

```powershell
# the hash printed here must match the one in SHA256SUMS.txt
(Get-FileHash .\dell-screen-manager-v1.0.0-windows-amd64.zip -Algorithm SHA256).Hash.ToLower()
Get-Content .\SHA256SUMS.txt
```

To check that the zip was built by this repository's workflow (needs the GitHub CLI, `gh`):

```powershell
gh attestation verify .\dell-screen-manager-v1.0.0-windows-amd64.zip --repo jcdauchy/dell-screen-manager
```

The program is **not code-signed**: Windows SmartScreen may warn the first time you run it.

## If something goes wrong

| Message in the run | Meaning and fix |
|---|---|
| `Run this workflow from the main branch` | Pick `main` in **Use workflow from**. |
| `Invalid version` | Use `1.2.3` or `1.2.3-rc.1`, without a leading `v`. |
| `The tag v1.2.3 already exists` / `A release ... already exists` | Choose another version, or delete the old draft/release and its tag first. |
| `go vet failed` / `go test failed` | A check failed: open the step to see which. Fix it, push, run again. Nothing was released. |
| `The built program reports ...` | The version was not embedded: check that `-X main.version=` in the workflow still matches `version.go` (a test guards this). |
| `gh release create failed` | Open the step for GitHub's message (permissions, network). The tag was not created if it was a draft. |

To **undo a release**: on the **Releases** page delete the release, then delete its tag
(`git push origin :refs/tags/v1.2.3`, or from the repository's **Tags** page). Then you can reuse the version.

## Trying the packaging without GitHub

```powershell
go build -ldflags "-H=windowsgui -s -w -X main.version=9.9.9-test" -o dist\dell-screen-manager.exe .
.\scripts\package-release.ps1 -Version 9.9.9-test      # writes dist\release\
```
