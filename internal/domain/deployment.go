package domain

// DeploymentListResult is the response envelope for paginated deployment queries
// with server-side sorting, filtering, and search.
type DeploymentListResult struct {
	Items  []*DeployJob `json:"deployments"`
	Total  int          `json:"total"`
	Limit  int          `json:"limit"`
	Offset int          `json:"offset"`
}
