package cloud

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func testTeamWorkspaces(t *testing.T, request func(string, string, string, any, int) []byte, reader account, author, viewer, outsider string) {
	t.Helper()
	decode := func(data []byte, value any) {
		t.Helper()
		if err := json.Unmarshal(data, value); err != nil {
			t.Fatal(err)
		}
	}
	request("GET", "/teams", "", nil, 401)
	request("POST", "/teams", author, map[string]string{"name": " "}, 400)
	var team teamInfo
	decode(request("POST", "/teams", author, map[string]string{"name": "Commerce"}, 201), &team)
	if !team.Owner || team.Name != "Commerce" {
		t.Fatalf("created team: %+v", team)
	}
	path := "/teams/" + team.ID
	request("GET", path, outsider, nil, 404)
	request("GET", path+"/members", outsider, nil, 404)
	projectInput := map[string]string{"name": "Storefront", "teamId": team.ID}
	request("POST", "/projects", outsider, projectInput, 404)
	var p projectInfo
	decode(request("POST", "/projects", author, projectInput, 201), &p)
	if !p.CanManage || p.Visibility != "private" || p.TeamID == nil || *p.TeamID != team.ID {
		t.Fatalf("created project: %+v", p)
	}
	projectPath := "/projects/" + p.ID
	source := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": "openapi: 3.1.0\ninfo: {title: Storefront, version: '1'}\npaths: {}\n"}}
	publication := map[string]any{"base": 0, "copyId": strings.Repeat("t", 26), "source": source}
	request("POST", projectPath+"/publish", author, publication, 201)

	invite := func(path, email string) map[string]string {
		t.Helper()
		var link struct{ Path string }
		decode(request("POST", path+"/invitations", author, map[string]string{"email": email}, 201), &link)
		return map[string]string{"invitation": strings.TrimPrefix(link.Path, "/invite#")}
	}
	first := invite(path, reader.Email)
	var roster membershipList
	decode(request("GET", path+"/members", author, nil, 200), &roster)
	if len(roster.Invitations) != 1 || len(roster.Members) != 1 || !roster.Members[0].Owner {
		t.Fatalf("team roster: %+v", roster)
	}
	request("DELETE", projectPath+"/invitations/"+roster.Invitations[0].ID, author, nil, 403)
	request("DELETE", path+"/invitations/"+roster.Invitations[0].ID, author, nil, 200)
	request("POST", "/invitations/accept", viewer, first, 403)
	teamInvite := invite(path, reader.Email)
	projectInvite := invite(projectPath, reader.Email)
	request("POST", "/invitations/accept", outsider, teamInvite, 403)
	var preview invitationPreview
	decode(request("POST", "/invitations/preview", viewer, teamInvite, 200), &preview)
	if preview.Kind != "team" || preview.Name != team.Name {
		t.Fatalf("preview: %+v", preview)
	}
	var target invitationTarget
	for range 2 {
		decode(request("POST", "/invitations/accept", viewer, teamInvite, 200), &target)
		if target.TeamID == nil || *target.TeamID != team.ID || target.ProjectID != nil {
			t.Fatalf("team receipt: %+v", target)
		}
	}
	request("POST", path+"/invitations", author, map[string]string{"email": reader.Email}, 409)
	request("GET", path+"/members", viewer, nil, 403)
	request("POST", path+"/invitations", viewer, map[string]string{"email": reader.Email}, 403)
	if list := request("GET", "/teams", viewer, nil, 200); !bytes.Contains(list, []byte(team.ID)) {
		t.Fatalf("team missing from list: %s", list)
	}
	if list := request("GET", path, viewer, nil, 200); bytes.Contains(list, []byte(p.ID)) {
		t.Fatalf("private project listed: %s", list)
	}
	for _, suffix := range []string{"", "/document", "/raw/openapi", "/source", "/revisions"} {
		request("GET", projectPath+suffix, viewer, nil, 404)
	}
	request("POST", "/invitations/accept", viewer, projectInvite, 200)
	request("GET", projectPath+"/document", viewer, nil, 200)
	request("GET", projectPath+"/revisions", viewer, nil, 200)
	request("POST", projectPath+"/publish", viewer, publication, 403)
	var other projectInfo
	decode(request("POST", "/projects", viewer, map[string]string{"name": "Inventory", "teamId": team.ID}, 201), &other)
	request("POST", "/projects/"+other.ID+"/publish", viewer, publication, 201)
	request("GET", "/projects/"+other.ID+"/document", author, nil, 200)
	request("GET", "/projects/"+other.ID+"/revisions", author, nil, 404)
	request("POST", "/projects/"+other.ID+"/publish", author, publication, 403)
	if list := request("GET", path, author, nil, 200); !bytes.Contains(list, []byte(other.ID)) {
		t.Fatalf("owner missing team project: %s", list)
	}
	request("PATCH", "/projects/"+other.ID+"/visibility", viewer, map[string]string{"visibility": "public"}, 200)
	if meta := request("GET", "/projects/"+other.ID, outsider, nil, 200); bytes.Contains(meta, []byte(team.ID)) || bytes.Contains(meta, []byte(team.Name)) {
		t.Fatal("public project disclosed team identity")
	}
	// Legacy clients still create in the personal workspace after the owner creates a team.
	var personal projectInfo
	decode(request("POST", "/projects", author, map[string]string{"name": "Storefront"}, 201), &personal)
	if personal.TeamID != nil || personal.ID == p.ID {
		t.Fatalf("wrong personal project: %+v", personal)
	}
	if list := request("GET", path, author, nil, 200); bytes.Contains(list, []byte(personal.ID)) {
		t.Fatal("personal project in team")
	}
}
