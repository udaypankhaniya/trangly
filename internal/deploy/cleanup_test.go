package deploy

import (
	"slices"
	"testing"
)

func TestStaleImageTags(t *testing.T) {
	tests := []struct {
		name    string
		tags    []string
		slug    string
		current string
		want    []string
	}{
		{
			name:    "removes_older",
			tags:    []string{"smd-backend:sha-aaa", "smd-backend:sha-bbb", "smd-backend:sha-ccc"},
			slug:    "smd-backend",
			current: "smd-backend:sha-ccc",
			want:    []string{"smd-backend:sha-aaa", "smd-backend:sha-bbb"},
		},
		{
			name:    "only_current",
			tags:    []string{"smd-backend:sha-ccc"},
			slug:    "smd-backend",
			current: "smd-backend:sha-ccc",
			want:    nil,
		},
		{
			name:    "other_project_with_shared_prefix",
			tags:    []string{"smd:sha-aaa", "smd-backend:sha-bbb", "smd:sha-ccc"},
			slug:    "smd",
			current: "smd:sha-ccc",
			want:    []string{"smd:sha-aaa"},
		},
		{
			name:    "ignores_non_sha_tags",
			tags:    []string{"smd-backend:latest", "smd-backend:sha-aaa", "smd-backend:sha-bbb"},
			slug:    "smd-backend",
			current: "smd-backend:sha-bbb",
			want:    []string{"smd-backend:sha-aaa"},
		},
		{
			name:    "no_tags",
			tags:    nil,
			slug:    "smd-backend",
			current: "smd-backend:sha-bbb",
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := staleImageTags(tt.tags, tt.slug, tt.current)
			if !slices.Equal(got, tt.want) {
				t.Errorf("staleImageTags() = %v, want %v", got, tt.want)
			}
		})
	}
}
