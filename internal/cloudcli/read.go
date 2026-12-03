package cloudcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/apicat/apicat/v3/internal/project"
)

// Both a copied Cloud link and a saved alias identify the same immutable project ID.
func projectURL(raw string) (project.Binding, string, error) {
	origin, p, err := endpoint(raw)
	if err != nil {
		return project.Binding{}, "", err
	}
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	if len(parts) < 2 || parts[0] != "projects" || !idPattern.MatchString(parts[1]) {
		return project.Binding{}, "", errors.New("expected a Cloud project or endpoint URL")
	}
	target := project.Binding{Server: origin, ID: parts[1]}
	if len(parts) == 2 {
		return target, "", nil
	}
	if len(parts) == 4 && parts[2] == "endpoints" && parts[3] != "" {
		return target, parts[3], nil
	}
	return project.Binding{}, "", errors.New("expected /projects/<id> or /projects/<id>/endpoints/<route-id>")
}
func checkAccess(ctx context.Context, target project.Binding) error {
	c, err := active(target.Server)
	if err != nil {
		return err
	}
	var remote struct{ ID string }
	if err := c.call(ctx, "GET", "/projects/"+target.ID, nil, &remote); err != nil {
		return err
	}
	if remote.ID != target.ID {
		return errors.New("project ID mismatch")
	}
	return nil
}
func dependency(ctx context.Context, args []string) error {
	if len(args) != 4 || args[1] != "add" {
		return errors.New("usage: apicat-cli deps add <alias> <project-url>")
	}
	target, route, err := projectURL(args[3])
	if err != nil {
		return err
	}
	if route != "" {
		return errors.New("deps add requires a project URL")
	}
	if err := checkAccess(ctx, target); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := project.AddDependency(cwd, args[2], target); err != nil {
		return err
	}
	fmt.Printf("%s -> %s/projects/%s\n", args[2], target.Server, target.ID)
	return nil
}
func listDocs(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: apicat-cli docs")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	settings, err := project.LocalSettings(cwd)
	if err != nil {
		return err
	}
	if settings.Dependencies == nil {
		settings.Dependencies = map[string]project.Binding{}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"self": settings.Cloud, "dependencies": settings.Dependencies})
}
func read(ctx context.Context, args []string) error {
	if len(args) < 2 || len(args) > 3 {
		return errors.New("usage: apicat-cli read <alias-or-url> [route-id]")
	}
	var target project.Binding
	var route string
	if strings.Contains(args[1], "://") {
		var err error
		target, route, err = projectURL(args[1])
		if err != nil {
			return err
		}
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		settings, err := project.LocalSettings(cwd)
		if err != nil {
			return err
		}
		if args[1] == "self" {
			if settings.Cloud == nil {
				return errors.New("this project has no document bound to self")
			}
			target = *settings.Cloud
		} else {
			target = settings.Dependencies[args[1]]
		}
	}
	if !idPattern.MatchString(target.ID) {
		return fmt.Errorf("unknown or invalid document %q; list configured documents with apicat-cli docs", args[1])
	}
	if len(args) == 3 {
		if route != "" && args[2] != route {
			return errors.New("route differs from the endpoint URL")
		}
		route = args[2]
		if route == "" {
			return errors.New("empty route ID")
		}
	}
	if route == "." || route == ".." || strings.ContainsAny(route, "/\\") {
		return errors.New("invalid route ID")
	}
	c, err := active(target.Server)
	if err != nil {
		return err
	}
	apiPath := "/projects/" + target.ID + "/operations"
	if route != "" {
		apiPath += "/" + url.PathEscape(route)
	}
	var result json.RawMessage
	if err := c.callLimit(ctx, "GET", apiPath, nil, &result, 64<<20); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(result)
}
