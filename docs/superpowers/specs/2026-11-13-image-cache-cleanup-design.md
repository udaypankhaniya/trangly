# Image and build-cache cleanup — design

## Why

Every rebuild deploy leaves a full image behind and the BuildKit cache grows
without bound, so the VPS disk fills up (one manual cleanup reclaimed ~32 GB:
~45 old `sha-*` images plus ~10 GB of build cache).

Cause: `BuildStage` tags each build `<slug>:sha-<short>`; `CleanupStage` only
prunes *dangling* images, and a tagged image is never dangling. Nothing prunes
the build cache.

## Goals

- After a successful rebuild deploy, a project keeps exactly one `sha-*` image:
  the one it is running.
- Build cache older than 7 days is pruned after every deploy.
- Cleanup never touches another project's images or cache in active use.

## Non-goals

- Rollback. Going back = redeploying the old commit (it rebuilds). The
  `compose down` → `compose up` gap in `swap.go` and the docs' "rollback to
  previous image tag" are left as they are.
- Tagging every compose service (only the first gets a `sha-*` tag today; the
  others' old images already become dangling and are pruned).

## Approaches

1. Stop creating the `sha-*` tag — old images then go dangling and the
   existing prune removes them. Least code, but drops the commit label.
2. **Keep the tag, delete older `sha-*` tags after a successful deploy.**
   *(Chosen.)* Keeps a commit label on the running image; small amount of new
   cleanup logic.
3. Keep current + last N for rollback — rejected: Trangly has no rollback, and
   a rollback rebuilds anyway.

## Design

**`internal/infra/docker/client.go`** — two new SDK wrappers (v26.1.4 API):

- `ImageRemove(ctx, ref)` → `cl.c.ImageRemove(ctx, ref, image.RemoveOptions{PruneChildren: true})`
  (no `Force`, so an image a container still uses is refused, not deleted).
- `PruneBuildCache(ctx, olderThan time.Duration) (uint64, error)` →
  `cl.c.BuildCachePrune(ctx, types.BuildCachePruneOptions{All: true, Filters: until=<olderThan>})`,
  returns `SpaceReclaimed`. BuildKit never prunes in-use records, and the age
  filter keeps cache a concurrent build of another project just used.

**`internal/deploy/cleanup.go`** — `CleanupStage`, after workspace removal:

1. **Old image tags — success only.** `current := <slug>:sha-<job.ShortSHA()>`.
   Only if `ImageExists(current)`: list `ListImagesByPrefix(slug + ":sha-")`
   (the existing, unused helper) and `ImageRemove` every tag except `current`.
   The `ImageExists` guard makes this a no-op for hot-swap deploys and for
   builds where tagging failed, so the running image's tag is never removed.
   The `:` in the prefix keeps `smd` from matching `smd-backend`.
   Each removal failure is logged as a warning and the loop continues.
2. **Dangling prune** — unchanged.
3. **Build cache prune — always** (success or failure), with
   `buildCacheMaxAge = 7 * 24 * time.Hour` as a named constant. Logs the bytes
   reclaimed.

On failure, old `sha-*` tags are kept, so the existing
"old images retained for inspection" log line stays accurate.

All errors in cleanup stay non-fatal (logged to the job log and slog), as today.

## Left to the builder

- Exact log wording (`[cleanup] removed old image …`,
  `[cleanup] build cache pruned: N MB`).
- Updating the CLEANUP row in `.github/instructions/deploy-pipeline.instructions.md`.

## Verification

- Go isn't installed on the dev machine: CI (`.github/workflows/ci.yml`) runs
  `go vet ./...`, `go test ./... -race` and golangci-lint.
- On the VPS after two deploys of `smd-backend`:
  `docker images 'smd-backend'` shows one `sha-*` tag (the deployed commit),
  and the job log shows the removal and cache-prune lines.
