# Versioning the desktop app

Delegient numbers its own releases, starting at `0.1.0`. The number lives in
`frontend/package.json` (and twice in `frontend/package-lock.json`). The mobile
app is numbered separately.

Every version is `0.y.z` and a GitHub **pre-release**. There is no 1.0 or
official release until the person who owns the project decides so.

## Which number goes up

The number comes from the titles of the pull requests merged since the last tag:

| Those titles include                   | Next version after `0.1.0` |
| -------------------------------------- | -------------------------- |
| A `feat` or a breaking change (`!`)    | `0.2.0`                    |
| Neither                                | `0.1.1`                    |

## Marking the next version

A version is cut only when the person asks for one; an issue's pull request does
not change the number. The pre-release is a tag with the number and the list of
what it brings. It has no installer, and the app is still updated with
`npm run app`.

1. An agent sets the number on a branch, from `frontend/`, and opens a pull
   request:

   ```bash
   npm version 0.2.0 --no-git-tag-version
   ```

2. The person merges it into `main`.
3. The agent shows the summary of what the version brings. Only if the person
   approves it, the agent creates the pre-release on that merged commit of
   `main`. The command creates the tag:

   ```bash
   gh release create v0.2.0 --repo jotredev/delegient --target <commit> \
     --prerelease --title "0.2.0" --notes "<what this version brings>"
   ```

   Attach no files.

4. The person updates the installed app and checks that it shows the new number
   and does not offer an update.

A published tag is never moved or deleted. If a version turns out wrong, cut
another one.

Leave `min` and `latest` in `desktop-version-floor.json` empty: there is no
installer to send anyone to.

## Older copies

A build numbered `0.15.3` or lower, from before this numbering, counts as newer
than `0.1.0`. Delete old copies (in Downloads, mounted disk images or build
output): a packaged copy opened outside `/Applications` may replace the
installed app.
