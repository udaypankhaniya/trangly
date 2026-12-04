// Package docker wraps the Docker SDK for Go.
// All Docker API calls in Trangly go through this package. The deploy
// pipeline still runs the docker compose CLI directly.
package docker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

// Client wraps the Docker SDK client.
type Client struct {
	c *client.Client
}

// New creates a Client connected to the local Docker daemon via the default socket.
func New() (*Client, error) {
	c, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("docker: new client: %w", err)
	}
	return &Client{c: c}, nil
}

// Close releases the underlying HTTP transport.
func (cl *Client) Close() error {
	return cl.c.Close()
}

// ImageExists returns true if an image with the given tag is present locally.
func (cl *Client) ImageExists(ctx context.Context, tag string) (bool, error) {
	_, _, err := cl.c.ImageInspectWithRaw(ctx, tag)
	if client.IsErrNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("docker: inspect image %s: %w", tag, err)
	}
	return true, nil
}

// ImageTag adds a new tag to an existing image (src → dst).
func (cl *Client) ImageTag(ctx context.Context, src, dst string) error {
	if err := cl.c.ImageTag(ctx, src, dst); err != nil {
		return fmt.Errorf("docker: tag %s → %s: %w", src, dst, err)
	}
	return nil
}

// ContainerStop stops a running container by name. Missing containers are silently ignored.
func (cl *Client) ContainerStop(ctx context.Context, name string) error {
	timeout := 30 // seconds
	err := cl.c.ContainerStop(ctx, name, container.StopOptions{Timeout: &timeout})
	if client.IsErrNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("docker: stop container %s: %w", name, err)
	}
	return nil
}

// ContainerRemove removes a container by name. Missing containers are silently ignored.
func (cl *Client) ContainerRemove(ctx context.Context, name string) error {
	err := cl.c.ContainerRemove(ctx, name, container.RemoveOptions{Force: true})
	if client.IsErrNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("docker: remove container %s: %w", name, err)
	}
	return nil
}

// PruneImages removes dangling images (not referenced by any container).
func (cl *Client) PruneImages(ctx context.Context) error {
	_, err := cl.c.ImagesPrune(ctx, filters.Args{})
	if err != nil {
		return fmt.Errorf("docker: prune images: %w", err)
	}
	return nil
}

// ImageRemove removes an image tag. It does not force removal, so an image
// still used by a container is refused rather than deleted.
func (cl *Client) ImageRemove(ctx context.Context, ref string) error {
	_, err := cl.c.ImageRemove(ctx, ref, image.RemoveOptions{PruneChildren: true})
	if err != nil {
		return fmt.Errorf("docker: remove image %s: %w", ref, err)
	}
	return nil
}

// PruneBuildCache removes build cache not used for longer than olderThan and
// returns the number of bytes reclaimed. BuildKit never prunes in-use records.
func (cl *Client) PruneBuildCache(ctx context.Context, olderThan time.Duration) (uint64, error) {
	report, err := cl.c.BuildCachePrune(ctx, types.BuildCachePruneOptions{
		All:     true,
		Filters: filters.NewArgs(filters.Arg("until", olderThan.String())),
	})
	if err != nil {
		return 0, fmt.Errorf("docker: prune build cache: %w", err)
	}
	return report.SpaceReclaimed, nil
}

// ListImagesByPrefix returns all image tags that start with the given prefix.
func (cl *Client) ListImagesByPrefix(ctx context.Context, prefix string) ([]string, error) {
	images, err := cl.c.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker: list images: %w", err)
	}
	var tags []string
	for _, img := range images {
		for _, tag := range img.RepoTags {
			if strings.HasPrefix(tag, prefix) {
				tags = append(tags, tag)
			}
		}
	}
	return tags, nil
}

// RunningContainerCount returns the number of currently running Docker containers.
func (cl *Client) RunningContainerCount(ctx context.Context) (int, error) {
	f := filters.NewArgs()
	f.Add("status", "running")
	containers, err := cl.c.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return 0, fmt.Errorf("docker: list running containers: %w", err)
	}
	return len(containers), nil
}

// ContainerSummary is a lightweight view of a running container.
type ContainerSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
	State string `json:"state"`
}

// ListContainers returns running containers belonging to a docker-compose project.
func (cl *Client) ListContainers(ctx context.Context, projectSlug string) ([]ContainerSummary, error) {
	f := filters.NewArgs()
	f.Add("status", "running")
	if projectSlug != "" {
		f.Add("label", "com.docker.compose.project="+projectSlug)
	}
	containers, err := cl.c.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return nil, fmt.Errorf("docker: list containers for project %s: %w", projectSlug, err)
	}
	out := make([]ContainerSummary, 0, len(containers))
	for _, c := range containers {
		name := c.ID[:12]
		if len(c.Names) > 0 {
			// Docker names are prefixed with "/".
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, ContainerSummary{
			ID:    c.ID,
			Name:  name,
			Image: c.Image,
			State: c.State,
		})
	}
	return out, nil
}

// ExecCreate creates an exec instance in a container and returns the exec ID.
func (cl *Client) ExecCreate(ctx context.Context, containerID string, cmd []string) (string, error) {
	resp, err := cl.c.ContainerExecCreate(ctx, containerID, types.ExecConfig{
		Cmd:          cmd,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
	})
	if err != nil {
		return "", fmt.Errorf("docker: exec create in %s: %w", containerID, err)
	}
	return resp.ID, nil
}

// ExecAttach attaches to an exec instance and returns a hijacked connection
// for bidirectional I/O. The caller must close the returned response.
func (cl *Client) ExecAttach(ctx context.Context, execID string) (types.HijackedResponse, error) {
	resp, err := cl.c.ContainerExecAttach(ctx, execID, types.ExecStartCheck{
		Tty: true,
	})
	if err != nil {
		return types.HijackedResponse{}, fmt.Errorf("docker: exec attach %s: %w", execID, err)
	}
	return resp, nil
}

// ExecResize resizes the TTY of an exec instance.
func (cl *Client) ExecResize(ctx context.Context, execID string, height, width uint) error {
	return cl.c.ContainerExecResize(ctx, execID, container.ResizeOptions{
		Height: height,
		Width:  width,
	})
}
