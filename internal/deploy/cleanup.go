package deploy

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/udaypankhaniya/trangly/internal/domain"
	"github.com/udaypankhaniya/trangly/internal/infra/git"
)

// buildCacheMaxAge is how long build cache may go unused before it is pruned.
const buildCacheMaxAge = 7 * 24 * time.Hour

// CleanupStage removes the git workspace, prunes old images, and performs
// final bookkeeping. It is always called — even on failure — to avoid leaking
// workspace directories. Errors here are logged but do not affect job status.
func (p *Pipeline) CleanupStage(
	ctx context.Context,
	job *domain.DeployJob,
	projectSlug string,
	succeeded bool,
	logW io.Writer,
) {
	logger := p.Log.With("stage", "cleanup", "job_id", job.ID)

	// Remove the git workspace directory.
	workspaceDir := p.WorkspaceDir(job)
	if err := git.Clean(workspaceDir); err != nil {
		logger.WarnContext(ctx, "could not remove workspace", slog.String("dir", workspaceDir), slog.Any("err", err))
		fmt.Fprintf(logW, "[cleanup] WARNING: could not remove workspace %s: %v\n", workspaceDir, err)
	} else {
		fmt.Fprintf(logW, "[cleanup] workspace removed: %s\n", workspaceDir)
	}

	// Remove this project's older sha-* images. Only after a successful deploy,
	// and only if the current tag exists: hot-swap deploys and builds where
	// tagging failed have no current tag, so the running image is never removed.
	if succeeded {
		p.removeOldImages(ctx, logger, job, projectSlug, logW)
	}

	// Prune dangling (<none>) images left over from the build.
	if err := p.Docker.PruneImages(ctx); err != nil {
		logger.WarnContext(ctx, "could not prune dangling images", slog.Any("err", err))
		fmt.Fprintf(logW, "[cleanup] WARNING: could not prune dangling images: %v\n", err)
	} else {
		fmt.Fprintf(logW, "[cleanup] dangling images pruned\n")
	}

	// Prune build cache that has not been used recently.
	reclaimed, err := p.Docker.PruneBuildCache(ctx, buildCacheMaxAge)
	if err != nil {
		logger.WarnContext(ctx, "could not prune build cache", slog.Any("err", err))
		fmt.Fprintf(logW, "[cleanup] WARNING: could not prune build cache: %v\n", err)
	} else {
		fmt.Fprintf(logW, "[cleanup] build cache pruned: %d MB reclaimed\n", reclaimed/1024/1024)
	}

	if succeeded {
		logger.InfoContext(ctx, "cleanup complete")
		fmt.Fprintf(logW, "[cleanup] deploy complete\n")
	} else {
		logger.InfoContext(ctx, "cleanup complete (build failed — images retained for inspection)")
		fmt.Fprintf(logW, "[cleanup] build failed — old images retained for inspection\n")
	}
}

// removeOldImages removes every "<slug>:sha-*" image except the one just
// deployed. Errors are logged and never returned.
func (p *Pipeline) removeOldImages(
	ctx context.Context,
	logger *slog.Logger,
	job *domain.DeployJob,
	projectSlug string,
	logW io.Writer,
) {
	current := shaImageTag(projectSlug, job)

	exists, err := p.Docker.ImageExists(ctx, current)
	if err != nil {
		logger.WarnContext(ctx, "could not check current image", slog.String("image", current), slog.Any("err", err))
		fmt.Fprintf(logW, "[cleanup] WARNING: could not check image %s: %v\n", current, err)
		return
	}
	if !exists {
		return
	}

	tags, err := p.Docker.ListImagesByPrefix(ctx, projectSlug+":sha-")
	if err != nil {
		logger.WarnContext(ctx, "could not list old images", slog.Any("err", err))
		fmt.Fprintf(logW, "[cleanup] WARNING: could not list old images: %v\n", err)
		return
	}

	for _, tag := range staleImageTags(tags, projectSlug, current) {
		if err := p.Docker.ImageRemove(ctx, tag); err != nil {
			logger.WarnContext(ctx, "could not remove old image", slog.String("image", tag), slog.Any("err", err))
			fmt.Fprintf(logW, "[cleanup] WARNING: could not remove old image %s: %v\n", tag, err)
			continue
		}
		fmt.Fprintf(logW, "[cleanup] removed old image %s\n", tag)
	}
}

// staleImageTags returns every "<slug>:sha-*" tag in tags except current.
// The ":" in the prefix keeps "smd" from matching "smd-backend".
func staleImageTags(tags []string, slug, current string) []string {
	prefix := slug + ":sha-"
	var stale []string
	for _, tag := range tags {
		if tag == current {
			continue
		}
		if strings.HasPrefix(tag, prefix) {
			stale = append(stale, tag)
		}
	}
	return stale
}
