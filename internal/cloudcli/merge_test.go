package cloudcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func TestMergeFile(t *testing.T) {
	v := func(s string) fileVersion { return fileVersion{s, true} }
	var absent fileVersion
	for _, tc := range []struct {
		name                      string
		base, local, remote, want fileVersion
		clean                     bool
	}{
		{"separate lines", v("a\nb\nc\n"), v("A\nb\nc\n"), v("a\nb\nC\n"), v("A\nb\nC\n"), true},
		{"adjacent lines", v("a\nb"), v("A\nb"), v("a\nB"), v("A\nB"), true},
		{"overlap", v("a\n"), v("b\n"), v("c\n"), v("b\n"), false},
		{"different inserts", v("a\nb\n"), v("a\nL\nb\n"), v("a\nR\nb\n"), v("a\nL\nb\n"), false},
		{"identical edits", v("a\nb\nc\nd\n"), v("A\nb\nC\nd\n"), v("A\nb\nc\nD\n"), v("A\nb\nC\nD\n"), true},
		{"local delete", v("old"), absent, v("old"), absent, true},
		{"remote delete", v("old"), v("old"), absent, absent, true},
		{"deleted vs modified", v("old"), absent, v("new"), absent, false},
		{"modified vs deleted", v("old"), v("new"), absent, v("new"), false},
		{"untracked collision", absent, v("mine"), v("remote"), v("mine"), false},
		{"add empty", absent, absent, v(""), v(""), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := mergeFile(tc.base, tc.local, tc.remote)
			if got != tc.want || ok != tc.clean {
				t.Fatalf("got %+v, clean=%v", got, ok)
			}
		})
	}
}

func TestPullLeavesUnrelatedFilesAndRejectsLinkedPaths(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("notes.yaml", []byte("personal"), 0600); err != nil {
		t.Fatal(err)
	}
	remote := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": "new", "schema.json": "{}"}}
	changes, conflicts, err := planPull(t.Context(), root, snapshot.Bundle{}, remote, false)
	if err != nil || len(changes) != 2 || len(conflicts) != 0 {
		t.Fatalf("%+v %v %v", changes, conflicts, err)
	}
	for _, c := range changes {
		if err := applyChange(root, c); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := root.ReadFile("notes.yaml"); err != nil || string(data) != "personal" {
		t.Fatalf("%s %v", data, err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "linked")); err != nil {
		t.Skip(err)
	}
	remote.Files["linked/file.yaml"] = "new"
	if _, _, err := planPull(t.Context(), root, snapshot.Bundle{}, remote, false); err == nil {
		t.Fatal("accepted linked destination")
	}
	delete(remote.Files, "linked/file.yaml")
	remote.Files["setting.json"] = "{}"
	if _, _, err := planPull(t.Context(), root, snapshot.Bundle{}, remote, true); err == nil || !strings.Contains(err.Error(), "project settings") {
		t.Fatalf("settings: %v", err)
	}
}

func TestFirstPullAndInterruptedReviewKeepLocalChanges(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	w := workingCopy{dir: dir, stateFile: filepath.Join(stateDir, "state.json"), state: revisionState{CopyID: strings.Repeat("a", 26)}}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const local = "openapi: 3.1.0\ninfo: {title: Local, version: '1'}\npaths: {}\n"
	const incoming = "openapi: 3.1.0\ninfo: {title: Remote, version: '1'}\npaths: {}\n"
	write("openapi.yaml", local)
	head := sourceRevision{Revision: 5, Source: snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": incoming}}}
	if err := w.applyPull(t.Context(), snapshot.Bundle{}, head); err == nil || !strings.Contains(err.Error(), "--continue") {
		t.Fatalf("first pull: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "openapi.yaml")); err != nil || string(data) != local {
		t.Fatalf("first pull: %s %v", data, err)
	}
	if w.state.Revision != 0 || !w.state.Pending.Review {
		t.Fatalf("unexpected base: %+v", w.state)
	}
	// Simulate a restart after writes but before the completed review flag was
	// stored. Even if the user just selected the base, preserve that decision.
	w.state.Revision = 4
	w.state.Pending.Review = false
	base := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": local}}
	if err := w.applyPull(t.Context(), base, head); err == nil || !w.state.Pending.Review {
		t.Fatal("lost pending resolution")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "openapi.yaml")); err != nil || string(data) != local {
		t.Fatalf("retry overwrote local resolution: %s %v", data, err)
	}
}

func TestPullCannotSelectDependency(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir(filepath.Join(dir, ".apicat"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".apicat", "setting.json"), []byte(`{"dependencies":{"orders":{"server":"https://docs.example.test","id":"d4eda215-e893-481b-b86d-612828053ba4"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), []string{"pull", "orders"}); err == nil || !strings.Contains(err.Error(), "bind this project") {
		t.Fatalf("dependency pull: %v", err)
	}
}
