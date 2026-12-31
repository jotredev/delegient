# Versioning the desktop app

Delegient numbers its own releases, starting at `0.1.0`. The number lives in
`frontend/package.json` (and twice in `frontend/package-lock.json`). The mobile
app is numbered separately.

## Which number goes up

| The changes since the last version | Next version after `0.1.0` |
| ---------------------------------- | -------------------------- |
| Include improvements               | `0.2.0`                    |
| Are only fixes                     | `0.1.1`                    |

## Marking the next version

A version is a GitHub **pre-release**: a tag with its number and the list of
what it brings. It has no installer, and the app is still updated with
`npm run app`.

1. On a branch, set the number from `frontend/`:

   ```bash
   npm version 0.2.0 --no-git-tag-version
   ```

2. Open a pull request with that change and merge it into `main`.
3. Once a person approves it, create the pre-release on the merged commit. The
   command creates the tag:

   ```bash
   gh release create v0.2.0 --repo jotredev/delegient --target <commit> \
     --prerelease --title "0.2.0" --notes "<what this version brings>"
   ```

   Attach no files.

4. Open the installed app and check that it shows the new number and does not
   offer an update.

Leave `min` and `latest` in `desktop-version-floor.json` empty: there is no
installer to send anyone to.

## Older copies

A build numbered `0.15.3` or lower, from before this numbering, counts as newer
than `0.1.0`. Delete old copies (in Downloads, mounted disk images or build
output): a packaged copy opened outside `/Applications` may replace the
installed app.
