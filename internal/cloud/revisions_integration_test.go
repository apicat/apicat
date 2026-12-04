package cloud

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func testRevisionHistory(t *testing.T, store *Store, objects *Objects, request func(string, string, string, any, int) []byte, owner, reader account, author, viewer, outsider string) {
	t.Helper()
	ctx := t.Context()
	p, err := store.create(ctx, owner.ID, "History", "private", nil)
	if err != nil {
		t.Fatal(err)
	}
	code, err := store.invite(ctx, owner.ID, invitationTarget{ProjectID: &p.ID}, reader.Email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.accept(ctx, reader, code); err != nil {
		t.Fatal(err)
	}
	path := "/projects/" + p.ID
	history := func(query string) revisionPage {
		t.Helper()
		var page revisionPage
		if err := json.Unmarshal(request("GET", path+"/revisions"+query, viewer, nil, 200), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	if page := history(""); page.Revisions == nil || len(page.Revisions) != 0 || page.Project.Revision != 0 {
		t.Fatalf("empty history: %+v", page)
	}
	request("GET", path+"/revisions", "", nil, 401)
	request("GET", path+"/revisions", outsider, nil, 404)
	request("GET", path+"/revisions?before=bad", viewer, nil, 400)
	spec := "openapi: 3.1.0\ninfo: {title: First, version: '1'}\npaths: {/first: {get: {operationId: first, responses: {'200': {description: OK}}}}}"
	publish := func(base int, data string) map[string]any {
		return map[string]any{"base": base, "copyId": strings.Repeat("h", 26), "source": snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": data}}}
	}
	request("POST", path+"/publish", author, publish(0, spec), 201)
	doc1 := request("GET", path+"/document?revision=1", viewer, nil, 200)
	request("POST", path+"/publish", author, publish(1, strings.ReplaceAll(spec, "First", "Second")), 201)
	doc2 := request("GET", path+"/document?revision=2", viewer, nil, 200)
	if !strings.Contains(string(doc1), `"Title":"First"`) || !strings.Contains(string(doc2), `"Title":"Second"`) {
		t.Fatal("incorrect pinned documents")
	}
	restore := path + "/revisions/1/restore"
	body := map[string]int{"base": 2}
	request("POST", restore, viewer, body, 403)
	request("POST", restore, outsider, body, 404)
	request("GET", path+"/document?revision=1", outsider, nil, 404)
	request("GET", path+"/document?revision=25", viewer, nil, 404)
	request("POST", restore, author, map[string]int{}, 400)
	request("POST", path+"/revisions/2/restore", author, body, 400)
	if err := store.setPublish(ctx, owner.ID, p.ID, reader.ID, true); err != nil {
		t.Fatal(err)
	}
	request("POST", restore, viewer, body, 201)
	request("POST", restore, viewer, body, 409)
	page := history("")
	if page.Project.Revision != 3 || len(page.Revisions) != 3 {
		t.Fatalf("history: %+v", page)
	}
	head := page.Revisions[0]
	if head.Revision != 3 || head.RestoredFrom == nil || *head.RestoredFrom != 1 || head.Author != reader.Email || head.PublishedAt.IsZero() || page.Revisions[1].RestoredFrom != nil {
		t.Fatalf("restore attribution: %+v", page.Revisions)
	}
	first, err := store.memberRevision(ctx, reader.ID, p.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	third, err := store.memberRevision(ctx, reader.ID, p.ID, 3)
	if err != nil || first.key != third.key {
		t.Fatal("restore did not reuse the original snapshot")
	}
	for _, tc := range []struct {
		query, title string
		revision     int64
	}{{"", "First", 3}, {"?revision=2", "Second", 2}, {"?revision=1", "First", 1}} {
		var result struct {
			Project  projectInfo
			Document struct{ Title string }
		}
		if err := json.Unmarshal(request("GET", path+"/document"+tc.query, viewer, nil, 200), &result); err != nil || result.Project.Revision != tc.revision || result.Document.Title != tc.title {
			t.Fatalf("document %q: %+v %v", tc.query, result, err)
		}
	}
	// Restoring a key last published by the same copy must not look like a
	// successful retry of a CLI publish against the previous head.
	request("POST", restore, author, map[string]int{"base": 3}, 201)
	request("POST", path+"/publish", author, publish(3, spec), 409)
	// A restore racing a publish can only create one next revision.
	current, err := store.project(ctx, owner.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	service := service{store: store, objects: objects}
	results := make(chan error, 2)
	go func() { _, err := service.restoreRevision(ctx, owner, current, 2, 4); results <- err }()
	go func() { _, err := store.commit(ctx, owner.ID, p.ID, first.key, 4, nil); results <- err }()
	e1, e2 := <-results, <-results
	if !(e1 == nil && errors.Is(e2, errConflict) || e2 == nil && errors.Is(e1, errConflict)) {
		t.Fatalf("concurrent commits: %v %v", e1, e2)
	}
	// A missing historical object must not replace the current readable head.
	if _, err := store.commit(ctx, owner.ID, p.ID, "missing-object.json", 5, nil); err != nil {
		t.Fatal(err)
	}
	for base := int64(6); base < revisionsPerPage+2; base++ {
		if _, err := store.commit(ctx, owner.ID, p.ID, first.key, base, nil); err != nil {
			t.Fatal(err)
		}
	}
	request("POST", path+"/revisions/6/restore", author, map[string]int{"base": revisionsPerPage + 2}, 500)
	page = history("")
	if len(page.Revisions) != revisionsPerPage || page.Project.Revision != revisionsPerPage+2 || page.NextBefore != 3 {
		t.Fatalf("first page: %+v", page)
	}
	if older := history("?before=3"); len(older.Revisions) != 2 || older.Revisions[0].Revision != 2 || older.Revisions[1].Revision != 1 || older.NextBefore != 0 {
		t.Fatalf("older revisions: %+v", older)
	}
	if err := store.removeMember(ctx, owner.ID, p.ID, reader.ID); err != nil {
		t.Fatal(err)
	}
	request("GET", path+"/revisions", viewer, nil, 404)
	request("GET", path+"/document?revision=1", viewer, nil, 404)
	// A workspace owner who is not a project member sees only the latest document.
	if _, err := store.pool.Exec(ctx, "DELETE FROM cloud_members WHERE project_id=$1 AND user_id=$2", p.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	request("GET", path+"/document", author, nil, 200)
	request("GET", path+"/revisions", author, nil, 404)
	request("GET", path+"/document?revision=1", author, nil, 404)
}
