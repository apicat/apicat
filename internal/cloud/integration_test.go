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
	t.Run("restart during an invitation", func(t *testing.T) {
		tx, err := store.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "LOCK TABLE cloud_invitations IN ROW EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		start, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		other, err := Open(start, dsn)
		if err != nil {
			t.Fatal(err)
		}
		other.Close()
	})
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
		if err := store.register(ctx, email, pass, ""); err != nil {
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
	if p.Visibility != "private" {
		t.Fatalf("default visibility: %q", p.Visibility)
	}
	projectPath := "/projects/" + p.ID
	invite := func(email string) string {
		t.Helper()
		var link struct{ Path string }
		if err := json.Unmarshal(request("POST", projectPath+"/invitations", author, map[string]string{"email": email}, 201), &link); err != nil {
			t.Fatal(err)
		}
		token, ok := strings.CutPrefix(link.Path, "/invite#")
		if !ok || token == "" {
			t.Fatal("missing invitation token")
		}
		return token
	}
	first := invite(reader.Email)
	token := invite(strings.ToUpper(reader.Email))
	accept := func(session, code string, status int) {
		t.Helper()
		request("POST", "/invitations/accept", session, map[string]string{"invitation": code}, status)
	}
	accept(viewer, first, 403)
	accept(outsider, token, 403)
	accept(viewer, token, 200)
	accept(viewer, token, 200)
	request("GET", projectPath+"/members", viewer, nil, 403)
	request("PATCH", projectPath+"/members/"+reader.ID, viewer, map[string]bool{"canPublish": true}, 403)
	request("DELETE", projectPath+"/members/"+owner.ID, author, nil, 400)
	request("GET", projectPath+"/document", viewer, nil, 404)
	request("GET", projectPath+"/source", viewer, nil, 404)
	source := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": "openapi: 3.1.0\ninfo: {title: Orders, version: '1'}\npaths: {/orders: {post: {operationId: createOrder, responses: {'201': {description: Created}}}}}"}}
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
	catalog := request("GET", projectPath+"/operations", viewer, nil, 200)
	if !strings.Contains(string(catalog), "createOrder") {
		t.Fatalf("catalog: %s", catalog)
	}
	detail := request("GET", projectPath+"/operations/createOrder", viewer, nil, 200)
	if !strings.Contains(string(detail), "Created") {
		t.Fatalf("details: %s", detail)
	}
	request("GET", projectPath+"/operations/missing", viewer, nil, 404)
	request("PATCH", projectPath+"/members/"+reader.ID, author, map[string]bool{"canPublish": true}, 200)
	if p, e := store.project(ctx, reader.ID, p.ID); e != nil || !p.CanPublish {
		t.Fatalf("publish grant: %+v %v", p, e)
	}
	request("GET", projectPath+"/members", viewer, nil, 403)
	request("PATCH", projectPath+"/members/"+reader.ID, author, map[string]bool{"canPublish": false}, 200)
	request("POST", projectPath+"/publish", viewer, publish, 403)
	request("DELETE", projectPath+"/members/"+reader.ID, author, nil, 200)
	accept(viewer, token, 403)
	request("GET", projectPath+"/document", viewer, nil, 404)
	request("GET", projectPath+"/operations/createOrder", viewer, nil, 404)
	request("GET", projectPath+"/operations", viewer, nil, 404)
	request("GET", projectPath+"/source", viewer, nil, 404)
	request("GET", projectPath+"/source?revision=1", viewer, nil, 404)
	request("GET", projectPath+"/source", "", nil, 401)
	request("GET", projectPath+"/source?revision=2", author, nil, 404)
	// With open registration disabled, only the matching invite can create an account.
	invitedEmail := fmt.Sprintf("invited-%d@example.test", time.Now().UnixNano())
	code := invite(invitedEmail)
	var roster membershipList
	if err := json.Unmarshal(request("GET", projectPath+"/members", author, nil, 200), &roster); err != nil || len(roster.Invitations) != 1 {
		t.Fatalf("unexpected roster: %+v, %v", roster, err)
	}
	request("DELETE", projectPath+"/invitations/"+roster.Invitations[0].ID, author, nil, 200)
	handler, err = Handler(store, objects, false, false)
	if err != nil {
		t.Fatal(err)
	}
	signup := map[string]string{"email": invitedEmail, "password": "invite-test-password"}
	request("POST", "/register", "", signup, 403)
	signup["invitation"] = code
	request("POST", "/register", "", signup, 403)
	signup["invitation"] = invite(invitedEmail)
	signup["email"] = "wrong-" + invitedEmail
	request("POST", "/register", "", signup, 403)
	signup["email"] = invitedEmail
	request("POST", "/register", "", signup, 201)
	invitedToken, err := store.login(ctx, invitedEmail, signup["password"])
	if err != nil {
		t.Fatal(err)
	}
	accept(invitedToken, signup["invitation"], 200)
	request("GET", projectPath+"/operations", invitedToken, nil, 200)
	// Competing commits based on revision one can only create one revision two.
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := store.commit(ctx, owner.ID, p.ID, gotProject.key, 1, nil); results <- err }()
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
	testTeamWorkspaces(t, request, reader, author, viewer, outsider)
	t.Run("remove member during project grants", func(t *testing.T) {
		testConcurrentTeamRemoval(t, store, owner, reader)
	})
	testProjectOwnership(t, store, request, accountFor, p.ID)
	testProjectMove(t, store, request, accountFor)
	testProjectVisibility(t, handler, request, reader, author, viewer, outsider)
	testRevisionHistory(t, store, objects, request, owner, reader, author, viewer, outsider)
	t.Run("CLI pull collaboration", func(t *testing.T) { testPullCollaboration(t, handler, store, owner, reader) })
}
