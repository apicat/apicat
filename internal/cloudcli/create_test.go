package cloudcli

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/apicat/apicat/v3/internal/project"
)

func TestCreateUsesSelectedLoginAndProtectsExistingBinding(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	const id = "d4eda215-e893-481b-b86d-612828053ba4"
	var creations atomic.Int32
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer saved-token" {
			http.Error(w, "missing login", 401)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/api/cloud/teams" {
			w.Write([]byte("[]"))
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api/cloud/projects" {
			http.Error(w, "wrong request", 400)
			return
		}
		var body struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if body.Name != "Orders" {
			http.Error(w, "wrong project name", 400)
			return
		}
		creations.Add(1)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"id": id})
	}))
	defer stub.Close()
	args := []string{"create", "Orders"}
	if err := Run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "no default Cloud instance") {
		t.Fatalf("unselected instance: %v", err)
	}
	explicit := []string{"create", "Orders", "--server", stub.URL}
	if err := Run(t.Context(), explicit); err == nil || !strings.Contains(err.Error(), "log in") {
		t.Fatalf("missing login: %v", err)
	}
	// Sessions saved by older CLI versions contain just the account and token.
	file, err := privatePath("sessions", stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.WriteJSON(file, session{"owner@example.test", "saved-token"}); err != nil {
		t.Fatal(err)
	}
	selected, err := cloudPath("instance.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := project.WriteJSON(selected, "https://other.example.test"); err != nil {
		t.Fatal(err)
	}
	dep := project.Binding{Server: "https://docs.example.test", ID: id}
	if err := project.AddDependency(".", "inventory", dep); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), explicit); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "already bound to "+stub.URL) {
		t.Fatalf("create in bound directory: %v", err)
	}
	state, err := project.LocalSettings(".")
	if err != nil || state.Cloud == nil || *state.Cloud != (project.Binding{Server: stub.URL, ID: id}) || state.Dependencies["inventory"] != dep {
		t.Fatalf("settings: %+v %v", state, err)
	}
	if count := creations.Load(); count != 1 {
		t.Fatalf("unexpected project creation count: %d", count)
	}
	if data, err := os.ReadFile(filepath.Join(".apicat", "setting.json")); err != nil || strings.Contains(string(data), "saved-token") {
		t.Fatalf("login credentials in project settings or unreadable settings: %v", err)
	}
}

func TestCreateDoesNotBindOnInvalidCloudResponse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"bad-id"}`))
	}))
	defer s.Close()
	file, err := privatePath("sessions", s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := project.WriteJSON(file, session{"owner@example.test", "saved-token"}); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), []string{"create", "Orders", "--server", s.URL, "--personal"}); err == nil || !strings.Contains(err.Error(), "invalid project ID") {
		t.Fatalf("bad response: %v", err)
	}
	if _, err := os.Stat(filepath.Join(".apicat", "setting.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected settings after invalid response: %v", err)
	}
}
