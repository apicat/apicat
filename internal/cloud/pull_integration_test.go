package cloud

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/project"
)

// Runs the shipped CLI from two separate homes against PostgreSQL and S3.
func testPullCollaboration(t *testing.T, handler http.Handler, store *Store, owner, member account) {
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx := t.Context()
	bin := filepath.Join(t.TempDir(), "apicat-cli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "github.com/apicat/apicat/v3/cmd/apicat-cli")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, out)
	}
	type checkout struct{ dir, home string }
	a, b := checkout{t.TempDir(), t.TempDir()}, checkout{t.TempDir(), t.TempDir()}
	run := func(w checkout, wantError string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = w.dir
		cmd.Env = append(cmd.Environ(), "HOME="+w.home, "USERPROFILE="+w.home)
		cmd.Stdin = strings.NewReader("integration-test-only\n")
		out, err := cmd.CombinedOutput()
		if (wantError == "") != (err == nil) || !strings.Contains(string(out), wantError) {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	for w, email := range map[checkout]string{a: owner.Email, b: member.Email} {
		run(w, "", "login", server.URL, email, "--password-stdin")
	}
	const specDir = "API docs"
	write := func(w checkout, name, data string) {
		t.Helper()
		path := filepath.Join(w.dir, specDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(w checkout, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(w.dir, specDir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	doc := `openapi: 3.1.0
info:
  title: Orders
  description: original
  version: '1'
paths: {}
components:
  schemas:
    Item: {$ref: './models/item.yaml'}
`
	write(a, "models/item.yaml", "type: string\n")
	write(a, "openapi.yaml", doc)
	team, err := store.createTeam(ctx, owner.ID, "CLI Commerce")
	if err != nil {
		t.Fatal(err)
	}
	run(a, "multiple workspaces available", "create", "Pull collaboration", "--publish", specDir)
	run(b, "404", "create", "Unauthorized team project", "--team", team.ID)
	run(a, "", "create", "Pull collaboration", "--team", team.Name, "--publish", specDir)
	bound, err := project.ReadBinding(a.dir)
	if err != nil || bound == nil || bound.Server != server.URL {
		t.Fatalf("created binding: %v %v", bound, err)
	}
	p, err := store.project(ctx, owner.ID, bound.ID)
	if err != nil || p.Revision != 1 || p.Visibility != "private" || !p.CanManage || p.TeamID == nil || *p.TeamID != team.ID {
		t.Fatalf("first publication: %+v %v", p, err)
	}
	run(a, "already bound", "create", "Already bound")
	invite, err := store.invite(ctx, owner.ID, invitationTarget{ProjectID: &p.ID}, member.Email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.accept(ctx, member, invite); err != nil {
		t.Fatal(err)
	}
	run(b, "", "bind", server.URL+"/projects/"+p.ID)
	for _, v := range []string{"2", "3", "4"} {
		write(a, "openapi.yaml", strings.Replace(doc, "'1'", "'"+v+"'", 1))
		run(a, "", "publish", specDir)
	}
	run(b, "", "pull")
	defaultEntries, err := filepath.Glob(filepath.Join(b.home, ".apicat", "projects", "*", "openapi.yaml"))
	if err != nil || len(defaultEntries) != 1 {
		t.Fatalf("default pull directory: %v %v", defaultEntries, err)
	}
	defaultDoc, err := os.ReadFile(defaultEntries[0])
	if err != nil || string(defaultDoc) != read(a, "openapi.yaml") {
		t.Fatalf("default checkout: %s %v", defaultDoc, err)
	}
	run(b, "", "pull", specDir)
	original := read(b, "openapi.yaml")
	if original != read(a, "openapi.yaml") || read(b, "models/item.yaml") != "type: string\n" {
		t.Fatal("fresh pull did not reproduce original files")
	}
	run(b, "403", "publish", specDir)
	if err := store.setPublish(ctx, owner.ID, p.ID, member.ID, true); err != nil {
		t.Fatal(err)
	}
	write(b, "notes.yaml", "keep this file")
	write(b, "openapi.yaml", strings.Replace(original, "original", "local draft", 1))
	write(a, "openapi.yaml", strings.Replace(original, "original", "cloud draft", 1))
	write(a, "models/item.yaml", "type: integer\n")
	run(a, "", "publish", specDir)
	run(b, "cloud revision 5", "publish", specDir)
	run(b, "openapi.yaml", "pull", specDir)
	run(b, "--continue", "publish", specDir)
	if !strings.Contains(read(b, "openapi.yaml"), "local draft") || read(b, "models/item.yaml") != "type: integer\n" {
		t.Fatal("conflict lost work or skipped a clean update")
	}
	artifacts, err := filepath.Glob(filepath.Join(b.home, ".apicat", "cloud", "revisions", "*.merge-5"))
	if err != nil || len(artifacts) != 1 {
		t.Fatalf("comparison copies: %v %v", artifacts, err)
	}
	for side, want := range map[string]string{"base": "original", "remote": "cloud draft"} {
		data, err := os.ReadFile(filepath.Join(artifacts[0], side, "openapi.yaml"))
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("comparison %s: %s %v", side, data, err)
		}
	}
	run(b, "awaits resolution", "pull", specDir)
	write(b, "openapi.yaml", "invalid: [")
	run(b, "validating merged document", "pull", "--continue", specDir)
	resolved := strings.Replace(original, "original", "local and cloud", 1)
	write(b, "openapi.yaml", resolved)
	run(b, "", "pull", "--continue", specDir)
	if out := run(b, "", "publish", specDir); !strings.Contains(out, "revision 6") {
		t.Fatal(out)
	}
	run(a, "", "pull", specDir)
	if read(a, "openapi.yaml") != resolved {
		t.Fatal("published resolution missing")
	}
	// Cloud moves again between pull and confirmation. Confirmation only
	// acknowledges the inspected revision; the next publish still checks HEAD.
	write(b, "openapi.yaml", strings.Replace(resolved, "local and cloud", "Bob", 1))
	alice := strings.Replace(resolved, "local and cloud", "Alice", 1)
	write(a, "openapi.yaml", alice)
	run(a, "", "publish", specDir)
	run(b, "conflicts", "pull", specDir)
	write(a, "openapi.yaml", strings.Replace(alice, "Orders", "Cloud title", 1))
	run(a, "", "publish", specDir)
	write(b, "openapi.yaml", strings.Replace(resolved, "local and cloud", "Alice + Bob", 1))
	run(b, "", "pull", "--continue", specDir)
	run(b, "cloud revision 8", "publish", specDir)
	run(b, "", "pull", specDir)
	got := read(b, "openapi.yaml")
	if !strings.Contains(got, "Cloud title") || !strings.Contains(got, "Alice + Bob") || read(b, "notes.yaml") != "keep this file" {
		t.Fatalf("merge: %s", got)
	}
	if out := run(b, "", "publish", specDir); !strings.Contains(out, "revision 9") {
		t.Fatal(out)
	}
	token, err := store.login(ctx, member.Email, "integration-test-only")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/cloud/projects/"+p.ID+"/revisions/4/restore", strings.NewReader(`{"base":9}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("restore revision 4: %s", resp.Status)
	}
	var catalog struct{ Revision int64 }
	if err := json.Unmarshal([]byte(run(b, "", "read", "self")), &catalog); err != nil || catalog.Revision != 10 {
		t.Fatalf("CLI read after restore: revision %d, %v", catalog.Revision, err)
	}
	if out := run(b, "", "pull", specDir); !strings.Contains(out, "revision 10") || read(b, "openapi.yaml") != original || read(b, "models/item.yaml") != "type: string\n" {
		t.Fatalf("pull after restoring revision 4: %s", out)
	}
	if err := store.removeMember(ctx, owner.ID, p.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	run(b, "404", "pull", specDir)
	url := server.URL + "/projects/" + p.ID
	if err := store.setVisibility(ctx, owner.ID, p.ID, "public"); err != nil {
		t.Fatal(err)
	}
	run(checkout{t.TempDir(), t.TempDir()}, "log in", "read", url)
	if out := run(b, "", "read", url); !strings.Contains(out, "revision") {
		t.Fatal(out)
	}
	if err := store.setVisibility(ctx, owner.ID, p.ID, "private"); err != nil {
		t.Fatal(err)
	}
	run(b, "404", "read", url)

	teamInvite, err := store.invite(ctx, owner.ID, invitationTarget{TeamID: &team.ID}, member.Email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.accept(ctx, member, teamInvite); err != nil {
		t.Fatal(err)
	}
	if err := store.transferProject(ctx, team.ID, p.ID, owner.ID, owner.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	// Both checkouts still resolve the original private project and its history.
	if err := json.Unmarshal([]byte(run(a, "", "read", "self")), &catalog); err != nil || catalog.Revision != 10 {
		t.Fatalf("original binding after transfer: %+v %v", catalog, err)
	}
	run(b, "", "pull", specDir)
	write(b, "openapi.yaml", strings.Replace(original, "title: Orders", "title: Transferred orders", 1))
	if out := run(b, "", "publish", specDir); !strings.Contains(out, "revision 11") {
		t.Fatal(out)
	}
	if err := store.removeTeamMember(ctx, owner.ID, team.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	run(b, "404", "read", "self")
	run(b, "404", "pull", specDir)
	run(b, "404", "publish", specDir)
	run(a, "", "read", "self")

	// Failed validation keeps the new binding and leaves the head unpublished.
	retry := checkout{t.TempDir(), a.home}
	if err := project.WriteJSON(filepath.Join(retry.dir, ".apicat", "setting.json"), project.Settings{SpecDir: specDir}); err != nil {
		t.Fatal(err)
	}
	write(retry, "openapi.yaml", "invalid: [")
	run(retry, "retry with apicat-cli publish", "create", "First publication recovery", "--server", server.URL, "--personal", "--publish")
	target, err := project.ReadBinding(retry.dir)
	if err != nil || target == nil {
		t.Fatalf("missing recovery binding: %v, %v", target, err)
	}
	current, err := store.project(ctx, owner.ID, target.ID)
	if err != nil || current.Revision != 0 || current.TeamID != nil {
		t.Fatalf("after failed publication: %+v %v", current, err)
	}
	write(retry, "openapi.yaml", doc)
	write(retry, "models/item.yaml", "type: string\n")
	run(retry, "", "publish")
	current, err = store.project(ctx, owner.ID, target.ID)
	if err != nil || current.Revision != 1 {
		t.Fatalf("after publication retry: %+v %v", current, err)
	}

	// The original checkout remains bound across both kinds of workspace move.
	if err := store.moveProject(ctx, owner.ID, target.ID, nil, team.ID); err != nil {
		t.Fatal(err)
	}
	next, err := store.createTeam(ctx, owner.ID, "CLI Platform")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.moveProject(ctx, owner.ID, target.ID, &team.ID, next.ID); err != nil {
		t.Fatal(err)
	}
	write(retry, "openapi.yaml", strings.Replace(doc, "'1'", "'2'", 1))
	run(retry, "", "publish")
	current, err = store.project(ctx, owner.ID, target.ID)
	if err != nil || current.Revision != 2 || current.TeamID == nil || *current.TeamID != next.ID {
		t.Fatalf("original binding after workspace moves: %+v %v", current, err)
	}
}
