# Image and Build-Cache Cleanup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After each deploy, delete a project's old `sha-*` images and prune build cache unused for 7 days, so the VPS disk stops filling.

**Architecture:** A pure helper picks which `<slug>:sha-*` tags are stale; `CleanupStage` removes them (success only, guarded by the current tag existing), keeps the existing dangling prune, then always prunes old build cache through two new wrappers in `internal/infra/docker/client.go`.

**Tech Stack:** Go 1.25, `github.com/docker/docker` v26.1.4 client.

**Spec:** `docs/superpowers/specs/2026-11-13-image-cache-cleanup-design.md`

## Global Constraints

- Docker SDK calls only in `internal/infra/docker/`; `deploy/` calls its wrappers (`.github/instructions/deploy-pipeline.instructions.md`).
- No magic numbers: `buildCacheMaxAge = 7 * 24 * time.Hour` as a named constant.
- No size cap on build cache (`KeepStorage` unset).
- `ImageRemove` never uses `Force`; uses `PruneChildren: true`.
- Every cleanup error is non-fatal: warning to slog and the job log (`[cleanup] WARNING: …`), never returned.
- Go is not installed on the dev machine: tests run in CI (`go vet ./...`, `go test ./... -race -count=1`, golangci-lint).
- Work on branch `fix/image-cache-cleanup` off `master`.

## Review Focus

- **Hot-swap deploy, or build where tagging failed** → `<slug>:sha-<current>` doesn't exist → no tag is removed (the running image's tag survives). Guard: `ImageExists(current)` in Task 2.
- **Project slug is a prefix of another** (`smd` vs `smd-backend`) → only `smd:sha-*` is touched. Test: `TestStaleImageTags/other_project_with_shared_prefix` in Task 1.
- **Redeploy of the same commit** → current tag kept, nothing else removed. Test: `TestStaleImageTags/only_current` in Task 1.
- **Old image still used by a container** (started by hand) → removal refused, warning logged, loop continues, deploy still succeeds. Covered by no `Force` + non-fatal loop in Task 2.
- **Build cache prune fails** (BuildKit disabled / old daemon) → warning only; deploy result unchanged. Task 2.

---

### Task 1: Stale-tag selection helper

**Files:**
- Modify: `internal/deploy/cleanup.go` (add helper below `CleanupStage`)
- Create: `internal/deploy/cleanup_test.go`

**Interfaces:**
- Produces: `func staleImageTags(tags []string, slug, current string) []string` — returns every tag that starts with `slug + ":sha-"` and is not `current`, in input order.

- [ ] **Step 1: Create branch**

Run: `git checkout -b fix/image-cache-cleanup`

- [ ] **Step 2: Write the failing table test `TestStaleImageTags`** in `cleanup_test.go` (package `deploy`), cases:

| name | tags | slug | current | want |
|---|---|---|---|---|
| `removes_older` | `smd-backend:sha-aaa`, `smd-backend:sha-bbb`, `smd-backend:sha-ccc` | `smd-backend` | `smd-backend:sha-ccc` | `smd-backend:sha-aaa`, `smd-backend:sha-bbb` |
| `only_current` | `smd-backend:sha-ccc` | `smd-backend` | `smd-backend:sha-ccc` | empty |
| `other_project_with_shared_prefix` | `smd:sha-aaa`, `smd-backend:sha-bbb`, `smd:sha-ccc` | `smd` | `smd:sha-ccc` | `smd:sha-aaa` |
| `ignores_non_sha_tags` | `smd-backend:latest`, `smd-backend:sha-aaa`, `smd-backend:sha-bbb` | `smd-backend` | `smd-backend:sha-bbb` | `smd-backend:sha-aaa` |
| `no_tags` | nil | `smd-backend` | `smd-backend:sha-bbb` | empty |

Compare with `len(got) == 0` for empty cases and `slices.Equal` otherwise.

- [ ] **Step 3: Verify it fails** — CI (or `go test ./internal/deploy/ -run TestStaleImageTags` where Go is available). Expected: `undefined: staleImageTags`.

- [ ] **Step 4: Implement `staleImageTags`** in `cleanup.go` with `strings.HasPrefix`.

- [ ] **Step 5: Verify it passes** — same command. Expected: `ok`.

- [ ] **Step 6: Commit**

```bash
git add internal/deploy/cleanup.go internal/deploy/cleanup_test.go
git commit -m "feat(deploy): select stale sha image tags for cleanup"
```

### Task 2: Docker wrappers and cleanup wiring

**Files:**
- Modify: `internal/infra/docker/client.go` (after `PruneImages`, ~line 206)
- Modify: `internal/deploy/cleanup.go:16-49`
- Modify: `.github/instructions/deploy-pipeline.instructions.md:23` (CLEANUP row)

**Interfaces:**
- Consumes: `staleImageTags` (Task 1); existing `ImageExists(ctx, tag) (bool, error)`, `ListImagesByPrefix(ctx, prefix) ([]string, error)`, `PruneImages(ctx) error`.
- Produces:
  - `func (cl *Client) ImageRemove(ctx context.Context, ref string) error` → `cl.c.ImageRemove(ctx, ref, image.RemoveOptions{PruneChildren: true})`, error wrapped `docker: remove image %s: %w`.
  - `func (cl *Client) PruneBuildCache(ctx context.Context, olderThan time.Duration) (uint64, error)` → `cl.c.BuildCachePrune(ctx, types.BuildCachePruneOptions{All: true, Filters: filters.NewArgs(filters.Arg("until", olderThan.String()))})`, returns `report.SpaceReclaimed`; error wrapped `docker: prune build cache: %w`.

- [ ] **Step 1: Add the two wrappers to `client.go`** (imports `types`, `filters`, `image` already present).

- [ ] **Step 2: Wire `CleanupStage`**, order:
  1. Workspace removal — unchanged.
  2. If `succeeded`: `current := fmt.Sprintf("%s:sha-%s", projectSlug, job.ShortSHA())` (same format as `build.go:18`). If `ImageExists(current)` is true, `ListImagesByPrefix(projectSlug+":sha-")`, then `ImageRemove` each `staleImageTags(...)` result; log `[cleanup] removed old image <tag>` per success, warning per failure, continue.
  3. `PruneImages` — unchanged.
  4. Always: `PruneBuildCache(ctx, buildCacheMaxAge)`; log `[cleanup] build cache pruned: <N> MB reclaimed` (bytes / 1024 / 1024).
  5. Existing succeeded/failed messages — unchanged.

  Declare `const buildCacheMaxAge = 7 * 24 * time.Hour` at the top of `cleanup.go` with a one-line comment.

- [ ] **Step 3: Update the CLEANUP row** in `deploy-pipeline.instructions.md` to: `Remove workspace dir; on success remove older <slug>:sha-* images; prune dangling images; prune build cache unused for 7 days; update DB; emit SSE`.

- [ ] **Step 4: Verify** — push the branch; CI `go vet`, `go test -race`, golangci-lint all green.

- [ ] **Step 5: Commit**

```bash
git add internal/infra/docker/client.go internal/deploy/cleanup.go .github/instructions/deploy-pipeline.instructions.md
git commit -m "fix(deploy): remove old sha images and prune build cache after deploy"
```

- [ ] **Step 6: Verify on the VPS** after deploying Trangly and then deploying `smd-backend` twice:
  - `docker images smd-backend` → exactly one `sha-*` tag, matching the deployed commit.
  - Job log contains `[cleanup] removed old image smd-backend:sha-…` and `[cleanup] build cache pruned: …`.
