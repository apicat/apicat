package cloudcli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/apicat/apicat/v3/internal/project"
)

const createUsage = "usage: apicat-cli create <name> [--server <url>] [--team <name-or-id> | --personal] [--publish [spec-directory]]"

func create(ctx context.Context, args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(createUsage)
		return nil
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		return errors.New(createUsage)
	}
	flags := flag.NewFlagSet("create", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var server string
	flags.Func("server", "Cloud instance URL", func(value string) error {
		if value == "" {
			return errors.New("expected a Cloud instance URL")
		}
		server = value
		return nil
	})
	var team string
	flags.Func("team", "team name or ID", func(value string) error {
		team = strings.TrimSpace(value)
		if team == "" {
			return errors.New("expected a team name or ID")
		}
		return nil
	})
	personal := flags.Bool("personal", false, "use the personal workspace")
	firstPublish := flags.Bool("publish", false, "publish after binding")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Println(createUsage)
			return nil
		}
		return fmt.Errorf("%w\n%s", err, createUsage)
	}
	if team != "" && *personal {
		return errors.New("--team and --personal cannot be used together")
	}
	if flags.NArg() > 1 || flags.NArg() > 0 && (!*firstPublish || flags.Arg(0) == "") {
		return errors.New(createUsage)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	// Check before discovery, then reserve the binding only for the actual creation.
	current, err := project.ReadBinding(cwd)
	if err != nil {
		return err
	}
	if current != nil {
		return fmt.Errorf("already bound to %s/projects/%s", current.Server, current.ID)
	}
	c, err := creationClient(server)
	if err != nil {
		return err
	}
	teamID, err := c.creationWorkspace(ctx, team, *personal)
	if err != nil {
		return err
	}
	bound, err := project.CreateBinding(cwd, func() (project.Binding, error) {
		return c.createProject(ctx, args[0], teamID)
	})
	if err != nil {
		if bound.ID != "" {
			return fmt.Errorf("project created, but saving its binding failed: %w\nRecover with apicat-cli bind %s/projects/%s", err, bound.Server, bound.ID)
		}
		return err
	}
	fmt.Printf("Created and bound to %s/projects/%s\n", bound.Server, bound.ID)
	if *firstPublish {
		if err := publish(ctx, flags.Args()); err != nil {
			return fmt.Errorf("project is bound; retry with %s: %w", syncCommand("publish", flags.Arg(0)), err)
		}
	}
	return nil
}

func (c client) createProject(ctx context.Context, name, teamID string) (project.Binding, error) {
	input := map[string]string{"name": name}
	if teamID != "" {
		input["teamId"] = teamID
	}
	var result struct{ ID, TeamID string }
	if err := c.call(ctx, "POST", "/projects", input, &result); err != nil {
		var failure *cloudError
		if errors.As(err, &failure) {
			return project.Binding{}, err
		}
		return project.Binding{}, fmt.Errorf("could not confirm project creation; check your projects at %s before retrying: %w", c.server, err)
	}
	if !idPattern.MatchString(result.ID) {
		return project.Binding{}, fmt.Errorf("invalid project ID in creation response; check your projects at %s before retrying", c.server)
	}
	if result.TeamID != teamID {
		return project.Binding{}, fmt.Errorf("Cloud returned a different workspace; review the created project at %s/projects/%s before binding", c.server, result.ID)
	}
	return project.Binding{Server: c.server, ID: result.ID}, nil
}

func creationClient(server string) (client, error) {
	if server == "" {
		name, err := cloudPath("instance.json")
		if err != nil {
			return client{}, err
		}
		data, err := os.ReadFile(name)
		if errors.Is(err, os.ErrNotExist) {
			return client{}, errors.New("no default Cloud instance; run apicat-cli login <server-url> <email> or use --server with a saved login")
		}
		if err != nil {
			return client{}, err
		}
		if err := json.Unmarshal(data, &server); err != nil {
			return client{}, fmt.Errorf("reading %s: %w", name, err)
		}
	}
	origin, path, err := endpoint(server)
	if err != nil {
		return client{}, err
	}
	if path != "" {
		return client{}, errors.New("create requires a Cloud instance URL for --server")
	}
	return active(origin)
}
