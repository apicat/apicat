package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBindPreservesSpecResolutionAndProtectsTarget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	fb := filepath.Join(root, Encode(cwd))
	if err = os.MkdirAll(fb, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(fb, "setting.json"), []byte(`{"spec_dir":"specs"}`), 0600); err != nil {
		t.Fatal(err)
	}
	target := Binding{Server: "https://docs.example", ID: "first"}
	for range 2 {
		if err := Bind(cwd, target); err != nil {
			t.Fatal(err)
		}
	}
	if dir, err := DirFor(cwd); err != nil || dir != filepath.Join(cwd, "specs") {
		t.Fatalf("resolved %q: %v", dir, err)
	}
	if err := Bind(cwd, Binding{target.Server, "second"}); err == nil {
		t.Fatal("rebound without consent")
	}
	saved, err := ReadBinding(cwd)
	if err != nil || *saved != target {
		t.Fatalf("binding: %v, %v", saved, err)
	}
}
