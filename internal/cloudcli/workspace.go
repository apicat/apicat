package cloudcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"golang.org/x/term"
)

type teamOption struct {
	ID   string
	Name string
}

// An empty team ID selects the personal workspace in the project creation API.
func (c client) creationWorkspace(ctx context.Context, selector string, personal bool) (string, error) {
	if personal {
		return "", nil
	}
	if id := strings.ToLower(selector); idPattern.MatchString(id) {
		// Cloud checks team membership atomically when creating the project.
		return id, nil
	}
	var teams []teamOption
	if err := c.call(ctx, "GET", "/teams", nil, &teams); err != nil {
		var failure *cloudError
		// Pre-team Cloud instances only have personal workspaces. Recognize
		// their missing-route response, without hiding proxy or permission errors.
		if selector == "" && errors.As(err, &failure) && failure.code == http.StatusNotFound && failure.MessageKey == "请求失败 ({status})" {
			return "", nil
		}
		return "", fmt.Errorf("listing teams on %s: %w", c.server, err)
	}
	if teams == nil {
		return "", errors.New("missing team list in Cloud response")
	}
	for _, team := range teams {
		if !idPattern.MatchString(team.ID) || strings.TrimSpace(team.Name) == "" {
			return "", errors.New("invalid team in Cloud response")
		}
	}
	if selector != "" {
		var matches []string
		for _, team := range teams {
			if team.Name == selector {
				matches = append(matches, team.ID)
			}
		}
		switch len(matches) {
		case 0:
			return "", fmt.Errorf("no joined team named %q on %s", selector, c.server)
		case 1:
			return matches[0], nil
		default:
			return "", fmt.Errorf("multiple teams named %q; pass one of these IDs to --team: %s", selector, strings.Join(matches, ", "))
		}
	}
	if len(teams) == 0 {
		return "", nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("multiple workspaces available; specify --team <name-or-id> or --personal in non-interactive mode")
	}
	return promptWorkspace(ctx, teams, os.Stdin, os.Stderr)
}

func promptWorkspace(ctx context.Context, teams []teamOption, input io.Reader, output io.Writer) (string, error) {
	fmt.Fprintln(output, "Select a workspace:\n  1. Personal workspace")
	for i, team := range teams {
		fmt.Fprintf(output, "  %d. %q (%s)\n", i+2, team.Name, team.ID)
	}
	fmt.Fprintf(output, "Workspace [1-%d]: ", len(teams)+1)
	var choice int
	done := make(chan error, 1)
	// A terminal read can stay blocked after Ctrl-C. Let the command exit on
	// its signal context before acquiring a binding lock or sending a POST.
	go func() { _, err := fmt.Fscanln(input, &choice); done <- err }()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-done:
		if err != nil {
			return "", fmt.Errorf("reading workspace selection: %w", err)
		}
	}
	if choice < 1 || choice > len(teams)+1 {
		return "", fmt.Errorf("workspace number must be between 1 and %d", len(teams)+1)
	}
	if choice == 1 {
		return "", nil
	}
	return teams[choice-2].ID, nil
}
