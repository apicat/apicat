package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

// Uses a disposable PostgreSQL database and S3 bucket supplied by the test runner.
func TestPrivatePublication(t *testing.T) {
	dsn := os.Getenv("APICAT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set APICAT_TEST_DATABASE_URL and APICAT_TEST_S3_* to run integration tests")
	}
	ctx := context.Background()
	store, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	objects := NewObjects(os.Getenv("APICAT_TEST_S3_ENDPOINT"), "us-east-1", os.Getenv("APICAT_TEST_S3_BUCKET"), os.Getenv("APICAT_TEST_S3_ACCESS_KEY"), os.Getenv("APICAT_TEST_S3_SECRET_KEY"))
	handler, err := Handler(store, objects, true, false)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, data any, want int) []byte {
		t.Helper()
		var body bytes.Buffer
		if data != nil {
			if err := json.NewEncoder(&body).Encode(data); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, "http://localhost/api/cloud"+path, &body)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: status %d, expected %d: %s", method, path, response.Code, want, response.Body.String())
		}
		return response.Body.Bytes()
	}
	accountFor := func(role string) (account, string) {
		t.Helper()
		email := fmt.Sprintf("%s-%d@example.test", role, time.Now().UnixNano())
		const pass = "integration-test-only"
		if err := store.register(ctx, email, pass); err != nil {
			t.Fatal(err)
		}
		tok, err := store.login(ctx, email, pass)
		if err != nil {
			t.Fatal(err)
		}
		a, err := store.identity(ctx, tok)
		if err != nil {
			t.Fatal(err)
		}
		return a, tok
	}
	owner, author := accountFor("author")
	reader, viewer := accountFor("reader")
	_, outsider := accountFor("outsider")
	var p projectInfo
	if err := json.Unmarshal(request("POST", "/projects", author, map[string]string{"name": "Orders"}, 201), &p); err != nil {
		t.Fatal(err)
	}
	if _, err := store.pool.Exec(ctx, "INSERT INTO cloud_members(project_id,user_id) VALUES($1,$2)", p.ID, reader.ID); err != nil {
		t.Fatal(err)
	}
	projectPath := "/projects/" + p.ID
	request("GET", projectPath+"/document", viewer, nil, 404)
	source := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": "openapi: 3.1.0\ninfo: {title: Orders, version: '1'}\npaths: {}"}}
	publish := map[string]any{"source": source, "base": 0, "copyId": strings.Repeat("a", 26)}
	request("POST", projectPath+"/publish", viewer, publish, 403)
	request("POST", projectPath+"/publish", author, publish, 201)
	request("POST", projectPath+"/publish", author, publish, 200)
	publish["copyId"] = strings.Repeat("b", 26)
	request("POST", projectPath+"/publish", author, publish, 409)
	publish["copyId"] = strings.Repeat("a", 26)
	data := request("GET", projectPath+"/document", viewer, nil, 200)
	var got struct {
		Project  projectInfo
		Document struct{ Title string }
	}
	if err := json.Unmarshal(data, &got); err != nil || got.Project.Revision != 1 || got.Document.Title != "Orders" {
		t.Fatalf("published document: %s", data)
	}
	request("GET", projectPath+"/document", outsider, nil, 404)
	request("GET", projectPath+"/document", "", nil, 401)
	if data := request("GET", "/projects", outsider, nil, 200); strings.Contains(string(data), p.ID) {
		t.Fatal("listed private project for outsider")
	}
	source.Files["openapi.yaml"] += "\ntags: []"
	request("POST", projectPath+"/publish", author, publish, 409)
	publish["base"] = 1
	source.Files["openapi.yaml"] = "not: [valid"
	request("POST", projectPath+"/publish", author, publish, 422)
	gotProject, err := store.project(ctx, reader.ID, p.ID)
	if err != nil || gotProject.Revision != 1 {
		t.Fatalf("expected last good revision: %v, %v", gotProject, err)
	}
	// Competing commits based on revision one can only create one revision two.
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := store.commit(ctx, owner.ID, p.ID, gotProject.key, 1); results <- err }()
	}
	successes, conflicts := 0, 0
	for range 2 {
		switch e := <-results; e {
		case nil:
			successes++
		case errConflict:
			conflicts++
		default:
			t.Fatal(e)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("competing commits: %d published, %d conflicts", successes, conflicts)
	}
	req := httptest.NewRequest(http.MethodGet, "http://localhost/api/requests/execute", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Fatal("unexpected local workbench route")
	}
	req = httptest.NewRequest(http.MethodPost, "http://localhost/api/cloud/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 403 {
		body, _ := io.ReadAll(w.Result().Body)
		t.Fatalf("cross-site write: %d %s", w.Code, body)
	}
}
