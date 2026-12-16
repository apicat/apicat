package cloud

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func testProjectVisibility(t *testing.T, handler http.Handler, request func(string, string, string, any, int) []byte, member account, author, viewer, outsider string) {
	t.Helper()
	var p projectInfo
	request("POST", "/projects", author, map[string]string{"name": "Bad visibility", "visibility": "listed"}, 400)
	created := request("POST", "/projects", author, map[string]string{"name": "Public docs", "visibility": "public"}, 201)
	if err := json.Unmarshal(created, &p); err != nil || p.Visibility != "public" {
		t.Fatalf("create public project: %s", created)
	}
	base := "/projects/" + p.ID
	spec := "openapi: 3.1.0\ninfo: {title: Items, version: '1'}\npaths: {/items: {get: {operationId: listItems, responses: {'200': {description: OK}}}}}\ncomponents: {schemas: {Item: {$ref: './schemas/item.json'}}}\n"
	schema := `{"type":"string","description":"First schema"}`
	source := snapshot.Bundle{Entry: "openapi.yml", Files: map[string]string{"openapi.yml": spec, "schemas/item.json": schema}}
	publish := func(baseRev int, src snapshot.Bundle) {
		t.Helper()
		request("POST", base+"/publish", author, map[string]any{"base": baseRev, "source": src, "copyId": strings.Repeat("v", 26)}, 201)
	}
	for _, token := range []string{"", outsider} {
		request("GET", base+"/raw/openapi", token, nil, 404)
	}
	publish(0, source)
	for _, token := range []string{"", outsider} {
		meta := request("GET", base, token, nil, 200)
		var info projectInfo
		if err := json.Unmarshal(meta, &info); err != nil || info.Visibility != "public" || info.CanReadHistory || info.CanPublish || info.CanManage || info.CanMove {
			t.Fatalf("visitor metadata: %s", meta)
		}
		for _, suffix := range []string{"/document", "/source", "/operations", "/operations/listItems"} {
			request("GET", base+suffix, token, nil, 200)
		}
		want := 404
		if token == "" {
			want = 401
		}
		for _, suffix := range []string{"/revisions", "/document?revision=1", "/source?revision=1", "/operations/listItems?revision=1"} {
			request("GET", base+suffix, token, nil, want)
		}
	}
	for _, file := range []struct{ name, media, body string }{
		{"openapi", "application/yaml", spec},
		{"openapi.yml", "application/yaml", spec},
		{"%73chemas/item.json", "application/json", schema},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/cloud"+base+"/raw/"+file.name, nil))
		if w.Code != 200 || w.Body.String() != file.body || w.Header().Get("Content-Type") != file.media || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("raw %s: %d %s %s", file.name, w.Code, w.Header(), w.Body.String())
		}
	}
	if list := request("GET", "/projects", outsider, nil, 200); strings.Contains(string(list), p.ID) {
		t.Fatal("public project listed in outsider workspace")
	}
	request("GET", base+"/document", strings.Repeat("0", 64), nil, 401)
	request("GET", base+"/members", outsider, nil, 403)
	request("POST", base+"/publish", outsider, nil, 403)
	request("POST", base+"/revisions/1/restore", outsider, map[string]int{"base": 1}, 403)
	request("PATCH", base+"/visibility", "", map[string]string{"visibility": "private"}, 401)
	request("PATCH", base+"/visibility", outsider, map[string]string{"visibility": "private"}, 403)
	request("PATCH", base+"/visibility", author, map[string]string{"visibility": ""}, 400)
	request("GET", base+"/raw/openapi?revision=1", "", nil, 400)
	var invite struct{ Path string }
	if err := json.Unmarshal(request("POST", base+"/invitations", author, map[string]string{"email": member.Email}, 201), &invite); err != nil {
		t.Fatal(err)
	}
	request("POST", "/invitations/accept", viewer, map[string]string{"invitation": strings.TrimPrefix(invite.Path, "/invite#")}, 200)
	request("PATCH", base+"/members/"+member.ID, author, map[string]bool{"canPublish": true}, 200)
	request("PATCH", base+"/visibility", viewer, map[string]string{"visibility": "private"}, 403)

	// The stable entry follows the latest revision even if its filename changes.
	next := `{"openapi":"3.1.0","info":{"title":"New items","version":"2"},"paths":{}}`
	publish(1, snapshot.Bundle{Entry: "openapi.json", Files: map[string]string{"openapi.json": next}})
	if got := request("GET", base+"/raw/openapi", "", nil, 200); string(got) != next {
		t.Fatalf("latest entry: %s", got)
	}
	request("GET", base+"/raw/schemas/item.json", "", nil, 404)
	request("GET", base+"/raw/openapi.yml", "", nil, 404)
	request("GET", base+"/operations/listItems", "", nil, 404)
	request("GET", base+"/document?revision=1", viewer, nil, 200)
	request("GET", base+"/source?revision=1", outsider, nil, 404)
	request("PATCH", base+"/visibility", author, map[string]string{"visibility": "private"}, 200)
	for _, suffix := range []string{"", "/document", "/source", "/operations", "/raw/openapi", "/raw/schemas/item.json"} {
		request("GET", base+suffix, "", nil, 401)
		request("GET", base+suffix, outsider, nil, 404)
	}
	request("GET", base+"/raw/openapi", viewer, nil, 200)
	request("GET", base+"/revisions", viewer, nil, 200)
}
