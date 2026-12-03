package cloudcli

import (
	"path/filepath"
	"testing"

	"github.com/apicat/apicat/v3/internal/project"
)

func TestReadTargets(t *testing.T) {
	const id = "d4eda215-e893-481b-b86d-612828053ba4"
	const origin = "https://docs.example.test"
	projectPath := origin + "/projects/" + id
	for _, tc := range []struct {
		link  string
		route string
		valid bool
	}{
		{projectPath, "", true},
		{projectPath + "/", "", true},
		{projectPath + "/endpoints/createOrder", "createOrder", true},
		{projectPath + "/members", "", false},
		{projectPath + "/endpoints/create/order", "", false},
		{origin + "/projects/not-an-id", "", false},
	} {
		t.Run(tc.link, func(t *testing.T) {
			got, route, err := projectURL(tc.link)
			if !tc.valid {
				if err == nil {
					t.Fatalf("accepted invalid link %s", tc.link)
				}
				return
			}
			if err != nil || got.Server != origin || got.ID != id || route != tc.route {
				t.Fatalf("projectURL() = %+v, %q, %v", got, route, err)
			}
		})
	}
}

func TestReadSelfRequiresOwnBinding(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// A hand-edited or shared dependency map cannot redefine the reserved name.
	settings := project.Settings{Dependencies: map[string]project.Binding{
		"self": {Server: "https://docs.example.test", ID: "d4eda215-e893-481b-b86d-612828053ba4"},
	}}
	if err := project.WriteJSON(filepath.Join(dir, ".apicat", "setting.json"), settings); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), []string{"read", "self"}); err == nil || err.Error() != "this project has no document bound to self" {
		t.Fatalf("read self: %v", err)
	}
}
