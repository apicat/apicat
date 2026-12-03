// Package cloudcli connects the local CLI to an apicat Cloud instance.
package cloudcli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/apicat/apicat/v3/internal/project"
	"github.com/apicat/apicat/v3/internal/snapshot"
	"golang.org/x/term"
)

type session struct{ Email, Token string }
type client struct {
	server  string
	session session
}

var httpClient = &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var idPattern = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func endpoint(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", fmt.Errorf("expected a Cloud URL")
	}
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || ip.IsLoopback()
	if u.Scheme != "https" && !(local && u.Scheme == "http") {
		return "", "", fmt.Errorf("use HTTPS, or HTTP on loopback for local development")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), strings.TrimSuffix(u.Path, "/"), nil
}
func privatePath(kind, key string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".apicat", "cloud", kind, fmt.Sprintf("%x.json", sha256.Sum256([]byte(key)))), nil
}
func (c client) call(ctx context.Context, method, path string, input, output any) error {
	return c.callLimit(ctx, method, path, input, output, 1<<20)
}
func (c client) callLimit(ctx context.Context, method, path string, input, output any, limit int64) error {
	var body bytes.Buffer
	if input != nil {
		if err := json.NewEncoder(&body).Encode(input); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.server+"/api/cloud"+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.session.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.session.Token)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, limit))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var status struct{ Error string }
		_ = decoder.Decode(&status)
		return fmt.Errorf("cloud returned %s: %s", res.Status, status.Error)
	}
	return decoder.Decode(output)
}
func active(server string) (client, error) {
	c := client{server: server}
	origin, p, err := endpoint(server)
	if err != nil || origin != server || p != "" {
		return c, errors.New("invalid Cloud origin")
	}
	name, err := privatePath("sessions", server)
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return c, fmt.Errorf("log in to %s first", server)
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c.session); err != nil {
		return c, err
	}
	if c.session.Token == "" || c.session.Email == "" {
		return c, errors.New("invalid saved login")
	}
	return c, nil
}
func Run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("expected a cloud command")
	}
	switch args[0] {
	case "login":
		return login(ctx, args)
	case "bind":
		return bind(ctx, args)
	case "deps":
		return dependency(ctx, args)
	case "docs":
		return listDocs(args)
	case "read":
		return read(ctx, args)
	case "publish":
		return publish(ctx, args)
	default:
		return fmt.Errorf("unknown cloud command %q", args[0])
	}
}
func login(ctx context.Context, args []string) error {

	if len(args) < 3 || len(args) > 4 || len(args) == 4 && args[3] != "--password-stdin" {
		return errors.New("usage: apicat-cli login <server-url> <email> [--password-stdin]")
	}
	origin, p, err := endpoint(args[1])
	if err != nil {
		return err
	}
	if p != "" {
		return errors.New("login requires an instance URL")
	}
	var pass []byte
	if len(args) == 4 {
		pass, err = io.ReadAll(io.LimitReader(os.Stdin, 1024))
		pass = bytes.TrimRight(pass, "\r\n")
	} else {
		fmt.Fprint(os.Stderr, "Password: ")
		pass, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	}
	if err != nil {
		return err
	}
	c := client{server: origin}
	var result struct{ Token string }
	email := strings.ToLower(strings.TrimSpace(args[2]))
	if err = c.call(ctx, "POST", "/token", map[string]string{"email": email, "password": string(pass)}, &result); err != nil {
		return err
	}
	if result.Token == "" {
		return errors.New("empty login response")
	}
	name, err := privatePath("sessions", origin)
	if err != nil {
		return err
	}
	if err := project.WriteJSON(name, session{email, result.Token}); err != nil {
		return err
	}
	fmt.Printf("Logged in to %s as %s\n", origin, email)
	return nil
}
func bind(ctx context.Context, args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	if len(args) != 2 {
		return errors.New("usage: apicat-cli bind <project-url>")
	}
	target, route, err := projectURL(args[1])
	if err != nil {
		return err
	}
	if route != "" {
		return errors.New("bind requires a project URL")
	}
	current, err := project.ReadBinding(cwd)
	if err != nil {
		return err
	}
	if current != nil && *current != target {
		return fmt.Errorf("already bound to %s/projects/%s", current.Server, current.ID)
	}
	if err := checkAccess(ctx, target); err != nil {
		return err
	}
	if err := project.Bind(cwd, target); err != nil {
		return err
	}
	fmt.Printf("Bound to %s/projects/%s\n", target.Server, target.ID)
	return nil
}
func publish(ctx context.Context, args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	if len(args) > 2 {
		return errors.New("usage: apicat-cli publish [spec-directory]")
	}
	target, err := project.ReadBinding(cwd)
	if err != nil {
		return err
	}
	if target == nil {
		return errors.New("bind this project before publishing")
	}
	if !idPattern.MatchString(target.ID) {
		return errors.New("invalid bound project ID")
	}
	c, err := active(target.Server)
	if err != nil {
		return err
	}
	dir, err := project.DirFor(cwd)
	if err != nil {
		return err
	}
	if len(args) == 2 {
		dir, err = filepath.Abs(args[1])
		if err != nil {
			return err
		}
	}
	bundle, err := snapshot.Collect(ctx, dir)
	if err != nil {
		return err
	}
	doc, err := bundle.Render(ctx)
	if err != nil {
		return err
	}
	if doc.LintTotal > 0 {
		fmt.Fprintf(os.Stderr, "Documentation hints: %d\n", doc.LintTotal)
	}
	revFile, err := privatePath("revisions", strings.Join([]string{cwd, dir, target.Server, target.ID, c.session.Email}, "\x00"))
	if err != nil {
		return err
	}
	release, err := project.LockFile(revFile + ".lock")
	if err != nil {
		return err
	}
	defer release()
	var state struct {
		Revision int64  `json:"revision"`
		CopyID   string `json:"copyId"`
	}
	saved, err := os.ReadFile(revFile)
	switch {
	case errors.Is(err, os.ErrNotExist):
		state.CopyID = rand.Text()
		if err := project.WriteJSON(revFile, state); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(saved, &state); err != nil {
			return err
		}
		if len(state.CopyID) != 26 || state.Revision < 0 {
			return fmt.Errorf("invalid revision state in %s", revFile)
		}
	}
	var response struct {
		Revision    int64
		PublishedAt time.Time
	}
	err = c.call(ctx, "POST", "/projects/"+target.ID+"/publish", map[string]any{"base": state.Revision, "source": bundle, "copyId": state.CopyID}, &response)
	if err != nil {
		return err
	}
	if response.Revision != state.Revision+1 {
		return errors.New("unexpected publication revision")
	}
	state.Revision = response.Revision
	if err = project.WriteJSON(revFile, state); err != nil {
		return fmt.Errorf("published revision %d, saving local revision: %w", response.Revision, err)
	}
	fmt.Printf("Published revision %d at %s\n%s/projects/%s\n", response.Revision, response.PublishedAt.Local().Format(time.RFC3339), target.Server, target.ID)
	return nil
}
