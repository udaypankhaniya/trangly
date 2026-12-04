package github

import "testing"

func TestNextPageURL(t *testing.T) {
	tests := []struct {
		name string
		link string
		want string
	}{
		{
			name: "next_and_last",
			link: `<https://api.github.com/installation/repositories?per_page=100&page=2>; rel="next", <https://api.github.com/installation/repositories?per_page=100&page=5>; rel="last"`,
			want: "https://api.github.com/installation/repositories?per_page=100&page=2",
		},
		{
			name: "next_not_first",
			link: `<https://api.github.com/x?page=1>; rel="prev", <https://api.github.com/x?page=3>; rel="next"`,
			want: "https://api.github.com/x?page=3",
		},
		{
			name: "last_page",
			link: `<https://api.github.com/x?page=1>; rel="first", <https://api.github.com/x?page=4>; rel="prev"`,
			want: "",
		},
		{name: "empty", link: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextPageURL(tt.link); got != tt.want {
				t.Errorf("nextPageURL = %q, want %q", got, tt.want)
			}
		})
	}
}
