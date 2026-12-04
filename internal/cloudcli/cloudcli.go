// Package cloudcli connects the local CLI to an apicat Cloud instance.
package cloudcli

import (
	"bytes"
	"context"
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

type cloudError struct {
	code       int
	status     string
	Message    string `json:"error"`
	MessageKey string `json:"messageKey"`
	Values     struct {
		CurrentRevision int64 `json:"currentRevision"`
	} `json:"values"`
}

func (e *cloudError) Error() string { return fmt.Sprintf("cloud returned %s: %s", e.status, e.Message) }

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
func cloudPath(relative string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".apicat", "cloud", relative), nil
}
func privatePath(kind, key string) (string, error) {
	return cloudPath(filepath.Join(kind, fmt.Sprintf("%x.json", sha256.Sum256([]byte(key)))))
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
		failure := &cloudError{code: res.StatusCode, status: res.Status}
		_ = decoder.Decode(failure)
		return failure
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
	case "create":
		return create(ctx, args[1:])
	case "bind":
		return bind(ctx, args)
	case "deps":
		return dependency(ctx, args)
	case "docs":
		return listDocs(args)
	case "read":
		return read(ctx, args)
	case "publish":
		return publish(ctx, args[1:])
	case "pull":
		return pull(ctx, args)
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
	instance, err := cloudPath("instance.json")
	if err == nil {
		err = project.WriteJSON(instance, origin)
	}
	if err != nil {
		return fmt.Errorf("login saved for %s, recording the default instance: %w", origin, err)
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
func publish(ctx context.Context, dirArgs []string) error {
	if len(dirArgs) > 1 {
		return errors.New("usage: apicat-cli publish [spec-directory]")
	}
	work, release, err := openCopy(dirArgs)
	if err != nil {
		return err
	}
	defer release()
	if work.state.Pending != nil {
		return fmt.Errorf("pull of revision %d is pending; %s", work.state.Pending.Revision, work.pendingInstructions())
	}
	bundle, err := snapshot.Collect(ctx, work.dir)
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
	if err := work.save(); err != nil {
		return err
	}
	var response struct {
		Revision    int64
		PublishedAt time.Time
	}
	err = work.client.call(ctx, "POST", work.path+"/publish", map[string]any{"base": work.state.Revision, "source": bundle, "copyId": work.state.CopyID}, &response)
	var failure *cloudError
	if errors.As(err, &failure) && failure.code == http.StatusConflict {
		return fmt.Errorf("%w (local base %d%s); run %s before publishing", err, work.state.Revision, failure.remoteRevision(), work.command("pull"))
	}
	if err != nil {
		return err
	}
	if response.Revision != work.state.Revision+1 {
		return errors.New("unexpected publication revision")
	}
	work.state.Revision = response.Revision
	if err = work.save(); err != nil {
		return fmt.Errorf("published revision %d, saving local revision: %w", response.Revision, err)
	}
	fmt.Printf("Published revision %d at %s\n%s%s\n", response.Revision, response.PublishedAt.Local().Format(time.RFC3339), work.client.server, work.path)
	return nil
}

func (e *cloudError) remoteRevision() string {
	if e.Values.CurrentRevision > 0 {
		return fmt.Sprintf(", cloud revision %d", e.Values.CurrentRevision)
	}
	return ""
}
