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

func TestDependencySettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	target := Binding{Server: "https://docs.example", ID: "orders"}
	if err := AddDependency(cwd, "orders", target); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadBinding(cwd); err != nil || b != nil {
		t.Fatalf("unexpected publish target: %v %v", b, err)
	}
	if err := AddDependency(cwd, "orders", target); err != nil {
		t.Fatal(err)
	}
	second := Binding{target.Server, "payments"}
	if err := AddDependency(cwd, "orders", second); err == nil {
		t.Fatal("replaced existing dependency")
	}
	if err := AddDependency(cwd, "self", second); err == nil {
		t.Fatal("accepted reserved alias")
	}
	if err := Bind(cwd, second); err != nil {
		t.Fatal(err)
	}
	settings, err := LocalSettings(cwd)
	if err != nil || settings.Cloud == nil || *settings.Cloud != second || settings.Dependencies["orders"] != target {
		t.Fatalf("%+v %v", settings, err)
	}
}

func TestCreateBindingReservesTargetAndReportsUnsavedProject(t *testing.T) {
	cwd := t.TempDir()
	target := Binding{"https://docs.example", "new-project"}
	got, err := CreateBinding(cwd, func() (Binding, error) {
		if err := Bind(cwd, Binding{"https://docs.example", "other"}); err == nil {
			t.Fatal("competing bind succeeded during creation")
		}
		// Simulate a local write failure after the remote project exists.
		return target, os.Mkdir(filepath.Join(cwd, ".apicat", "setting.json"), 0700)
	})
	if err == nil || got != target {
		t.Fatalf("expected a recoverable project after write failure, got %+v, %v", got, err)
	}
}
