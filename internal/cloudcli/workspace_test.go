package cloudcli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const firstTeam = "5f33f10b-3e4e-4b62-8c36-0d16a463107f"
const secondTeam = "84b5819a-a4a1-4ba8-81c8-6940cc60b081"

func TestResolveTeam(t *testing.T) {
	teams := []teamOption{{firstTeam, "Platform"}, {secondTeam, "Platform"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/cloud/teams" || r.Header.Get("Authorization") != "Bearer owner-token" {
			t.Error("unexpected team lookup")
			http.Error(w, "wrong request", 400)
			return
		}
		json.NewEncoder(w).Encode(teams)
	}))
	defer server.Close()
	c := client{server: server.URL, session: session{Token: "owner-token"}}
	id, err := c.creationWorkspace(t.Context(), strings.ToUpper(firstTeam), false)
	if id != firstTeam || err != nil {
		t.Fatalf("explicit ID: %s %v", id, err)
	}
	_, err = c.creationWorkspace(t.Context(), "Platform", false)
	if err == nil || !strings.Contains(err.Error(), firstTeam) || !strings.Contains(err.Error(), secondTeam) {
		t.Fatalf("ambiguous name: %v", err)
	}
	if _, err := c.creationWorkspace(t.Context(), "Missing", false); err == nil || !strings.Contains(err.Error(), "no joined team") {
		t.Fatalf("unknown name: %v", err)
	}
}

func TestLegacyPersonalWorkspaceDiscovery(t *testing.T) {
	for _, tc := range []struct {
		status        int
		key, selector string
		wantError     bool
	}{
		{404, "请求失败 ({status})", "", false},
		{404, "请求失败 ({status})", "Platform", true},
		{404, "", "", true}, {401, "请登录或检查邮箱和密码", "", true}, {503, "", "", true},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			json.NewEncoder(w).Encode(map[string]string{"messageKey": tc.key})
		}))
		c := client{server: s.URL}
		id, err := c.creationWorkspace(t.Context(), tc.selector, false)
		s.Close()
		if id != "" || (err != nil) != tc.wantError {
			t.Fatalf("%+v: %q %v", tc, id, err)
		}
	}
}

func TestPromptForWorkspace(t *testing.T) {
	teams := []teamOption{{firstTeam, "Commerce"}, {secondTeam, "Commerce"}}
	for _, tc := range []struct {
		input, want string
		invalid     bool
	}{
		{"1\n", "", false}, {"2\n", firstTeam, false}, {"3\n", secondTeam, false},
		{"0\n", "", true}, {"4\n", "", true}, {"oops\n", "", true}, {"", "", true}, {"\n", "", true},
	} {
		var menu bytes.Buffer
		id, err := promptWorkspace(t.Context(), teams, strings.NewReader(tc.input), &menu)
		if id != tc.want || (err != nil) != tc.invalid {
			t.Fatalf("selection %q: %s %v", tc.input, id, err)
		}
		if !strings.Contains(menu.String(), "Personal workspace") || !strings.Contains(menu.String(), firstTeam) || !strings.Contains(menu.String(), secondTeam) {
			t.Fatalf("incomplete menu: %s", menu.String())
		}
	}
}

func TestCreateRequiresMatchingWorkspaceReceipt(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ TeamID string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TeamID != firstTeam {
			t.Error("expected selected team")
		}
		json.NewEncoder(w).Encode(map[string]string{"id": secondTeam})
	}))
	defer s.Close()
	c := client{server: s.URL}
	b, err := c.createProject(t.Context(), "Orders", firstTeam)
	if err == nil || !strings.Contains(err.Error(), "different workspace") || b.ID != "" {
		t.Fatalf("unexpected binding: %+v %v", b, err)
	}
}

func TestCancelWorkspacePrompt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	cancel()
	_, err := promptWorkspace(ctx, []teamOption{{firstTeam, "Commerce"}}, r, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}
