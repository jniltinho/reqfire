---
name: create-release
description: Create a version tag and a GitHub Release for reqfire (release archives for Linux amd64/arm64 and Windows amd64, and the Docker image on GitHub Packages), with structured release notes. Use when asked to release, tag a version, publish a new version or write release notes.
---

# Releasing reqfire

This skill guides the complete process for creating a version tag and a GitHub Release of this project.
Pushing a `vX.Y.Z` tag is what publishes: two workflows start from it.

---

## Before You Start

Gather project facts automatically:

```bash
APP=$(basename $(git rev-parse --show-toplevel))
REMOTE=$(git remote get-url origin)
LAST_TAG=$(git describe --tags --abbrev=0 2>/dev/null || echo "none")
echo "Last tag: $LAST_TAG | Remote: $REMOTE"
```

Check prerequisites:

```bash
gh auth status          # must have repo scope
git status              # must be clean
git fetch origin
git checkout main
git pull --ff-only
make check              # gofmt, vet, frontend lint/format, Go tests — a release never goes out red
```

Never release a tree that contains `base/` (real request payloads and live cookies), `data/`, `data-local/`,
`config.toml`, `*.key`, `*.pem` or `dist/`:

```bash
git ls-files | grep -E '^(base|data|data-local|dist)/|config\.toml$|\.key$|\.pem$|\.db$' && echo "STOP: remove these from the index"
```

---

## Versioning Scheme

Semantic versions, always prefixed with `v`: `v0.1.0`, `v0.1.1`, `v0.2.0`, …

- patch (`v0.1.x`): fixes and small improvements — the default;
- minor (`v0.x.0`): new user-visible features, or anything that changes the database schema or the configuration;
- a suffix (`v0.2.0-rc.1`) marks a pre-release: the GitHub Release is flagged as such and the image does not move
  `latest`.

To determine the next patch version automatically (the first release is `v0.1.0`):

```bash
LAST=$(git describe --tags --abbrev=0 2>/dev/null)
if [ -z "$LAST" ]; then NEXT="v0.1.0"; else NEXT="${LAST%.*}.$((${LAST##*.} + 1))"; fi
echo "Next version: $NEXT"
```

Ask the user before choosing a minor bump.

---

## Recommended Process

### 1. Review changes since the last release

```bash
git log $LAST_TAG..HEAD --oneline
git log $LAST_TAG..HEAD --stat   # more detail
```

### 2. Categorize commits

Use these sections in this exact order. Omit any section that has no items.

| Section | Prefix(es) | Description |
|---------|-----------|-------------|
| **✨ New Features** | `feat:` | New user-visible functionality |
| **🔧 Improvements** | `fix:`, `perf:`, `refactor:`, `ci:` | Fixes, perf, refactors, CI |
| **🧹 Cleanup** | `chore:`, `cleanup:` | Dead code removal, dep cleanup |
| **📚 Documentation** | `docs:`, `doc:` | README, guides, comments |

Write each item for someone who runs the tests, not for someone who reads the diff. Call out, at the top,
anything an upgrade needs (a new configuration key, a changed default).

### 3. Create an annotated tag

```bash
git tag -a $NEXT -m "Release $NEXT"
```

### 4. Push the tag (triggers CI)

```bash
git push origin $NEXT
```

`release.yml` will:

1. install the dependencies and build the console (`make deps`, `make frontend`);
2. run `make check`;
3. build the archives inside Docker (`make dist`, which is `Dockerfile.build`):
   `reqfire_X.Y.Z_linux_amd64.tar.gz`, `reqfire_X.Y.Z_linux_arm64.tar.gz`, `reqfire_X.Y.Z_windows_amd64.zip`,
   `checksums.txt`;
4. create the GitHub Release and attach the four files.

`docker.yml` will build the all-in-one image for `linux/amd64` and `linux/arm64` and push it to GitHub Packages:
`ghcr.io/jniltinho/reqfire:X.Y.Z`, `:X.Y` and `:latest` (stable tags only).

### 5. Monitor CI

```bash
gh run list --limit 5
gh run watch            # pick the run to follow
gh release view $NEXT   # wait until the assets appear
```

If a workflow fails, fix the cause on `main`, delete the tag and the draft or partial release, and tag again:

```bash
gh release delete $NEXT --yes 2>/dev/null; git push origin :refs/tags/$NEXT; git tag -d $NEXT
```

(ask the user first: deleting a published tag is visible to everyone who already pulled it).

### 6. Edit release notes

Prepare the notes file:

```bash
NOTES=$(mktemp)
cat > $NOTES << 'EOF'
# Release vX.Y.Z

## ✨ New Features

- ...

## 🔧 Improvements

- ...

## 🧹 Cleanup

- ...

## 📚 Documentation

- ...

## 📦 Install

```bash
docker pull ghcr.io/jniltinho/reqfire:X.Y.Z
```

**Full Changelog**: https://github.com/jniltinho/reqfire/compare/vPREV...vNEXT
EOF
```

For the first release there is no previous tag: link to
`https://github.com/jniltinho/reqfire/commits/vNEXT` instead of a compare range.

Then publish:

```bash
gh release edit $NEXT --title "$NEXT" --notes-file $NOTES
```

### 7. Verify

```bash
gh release view $NEXT
docker pull ghcr.io/jniltinho/reqfire:${NEXT#v}
docker run --rm ghcr.io/jniltinho/reqfire:${NEXT#v} reqfire version
```

Check:

- the title matches `$NEXT` and the structured sections are present;
- four assets are attached: two `.tar.gz`, one `.zip` and `checksums.txt`;
- the image exists under Packages and `reqfire version` prints `$NEXT`;
- the Full Changelog link points to the correct range.

The repository is public. The first time an image is published its package is private: make it public in
*GitHub → Packages → reqfire → Package settings* so it can be pulled without signing in.

---

## Quick Reference

```bash
LAST=$(git describe --tags --abbrev=0 2>/dev/null)
if [ -z "$LAST" ]; then NEXT="v0.1.0"; else NEXT="${LAST%.*}.$((${LAST##*.} + 1))"; fi

make check
git tag -a $NEXT -m "Release $NEXT"
git push origin $NEXT

gh run list --limit 3
gh release view $NEXT

gh release edit $NEXT --title "$NEXT" --notes-file $NOTES
gh release view $NEXT
```

---

## Workflow Capabilities

| Artifact | Status |
|---|---|
| `linux/amd64` and `linux/arm64` archives (`.tar.gz`) | ✅ `release.yml`, built by `Dockerfile.build` |
| `windows/amd64` archive (`.zip`) | ✅ `release.yml`, built by `Dockerfile.build` |
| `checksums.txt` (SHA-256) | ✅ |
| Docker image `linux/amd64` + `linux/arm64` on GitHub Packages | ✅ `docker.yml` |
| `.deb` / `.rpm` packages | ❌ Not implemented |
| macOS | ❌ Not built |
| Auto release notes | ❌ Notes are written with this skill |

Building the same archives locally needs only Docker: `make dist` (output in `dist/`, which is never committed).
