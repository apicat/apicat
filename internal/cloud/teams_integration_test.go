package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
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
	if !p.CanManage || !p.CanMove || p.Visibility != "private" || p.TeamID == nil || *p.TeamID != team.ID {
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

	request("POST", "/invitations/accept", viewer, invite("/projects/"+personal.ID, reader.Email), 200)
	var pendingProject projectInfo
	decode(request("POST", "/projects", author, map[string]string{"name": "Shipping", "teamId": team.ID}, 201), &pendingProject)
	pending := invite("/projects/"+pendingProject.ID, reader.Email)
	memberPath := path + "/members/" + reader.ID
	request("DELETE", memberPath, "", nil, 401)
	request("DELETE", memberPath, outsider, nil, 404)
	request("DELETE", memberPath, viewer, nil, 403)
	request("DELETE", path+"/members/"+roster.Members[0].ID, author, nil, 400)
	request("DELETE", path+"/members/invalid", author, nil, 400)
	request("PATCH", projectPath+"/members/"+reader.ID, author, map[string]bool{"canPublish": true}, 200)
	ownedPath := "/projects/" + other.ID
	// The team owner already has a pending project invitation when they inherit it.
	var ownerLink struct{ Path string }
	decode(request("POST", ownedPath+"/invitations", viewer, map[string]string{"email": roster.Members[0].Email}, 201), &ownerLink)
	for range 2 {
		request("DELETE", memberPath, author, nil, 200)
	}
	request("GET", path, viewer, nil, 404)
	request("POST", "/projects", viewer, projectInput, 404)
	for _, suffix := range []string{"", "/operations", "/document", "/source", "/raw/openapi", "/revisions"} {
		request("GET", projectPath+suffix, viewer, nil, 404)
	}
	request("POST", projectPath+"/publish", viewer, publication, 404)
	for _, token := range []map[string]string{teamInvite, projectInvite, pending} {
		request("POST", "/invitations/preview", viewer, token, 403)
		request("POST", "/invitations/accept", viewer, token, 403)
	}
	request("POST", "/invitations/accept", author, map[string]string{"invitation": strings.TrimPrefix(ownerLink.Path, "/invite#")}, 403)
	// Published public documentation still works for visitors. Membership-only actions do not.
	request("GET", ownedPath+"/raw/openapi", viewer, nil, 200)
	request("GET", ownedPath+"/revisions", viewer, nil, 404)
	request("GET", ownedPath+"/document?revision=1", viewer, nil, 404)
	request("POST", ownedPath+"/publish", viewer, publication, 403)
	request("POST", ownedPath+"/revisions/1/restore", viewer, map[string]int{"base": 1}, 403)
	request("GET", ownedPath+"/members", viewer, nil, 403)
	var inherited projectInfo
	decode(request("GET", ownedPath, author, nil, 200), &inherited)
	if !inherited.CanManage || !inherited.CanPublish || inherited.Revision != 1 {
		t.Fatalf("team owner's inherited project: %+v", inherited)
	}
	var history revisionPage
	decode(request("GET", ownedPath+"/revisions", author, nil, 200), &history)
	if len(history.Revisions) != 1 || history.Revisions[0].Author != reader.Email {
		t.Fatalf("historical attribution after removal: %+v", history)
	}
	request("GET", "/projects/"+personal.ID, viewer, nil, 200)
	decode(request("GET", path+"/members", author, nil, 200), &roster)
	if len(roster.Members) != 1 || !roster.Members[0].Owner {
		t.Fatalf("team roster after removal: %+v", roster)
	}
	// A fresh project-only invitation is an independent grant. Retrying the team
	// removal cannot revoke it, and rejoining the team does not restore old grants.
	request("POST", "/invitations/accept", viewer, invite("/projects/"+pendingProject.ID, reader.Email), 200)
	request("DELETE", memberPath, author, nil, 200)
	request("GET", "/projects/"+pendingProject.ID, viewer, nil, 200)
	request("POST", "/invitations/accept", viewer, invite(path, reader.Email), 200)
	request("GET", path, viewer, nil, 200)
	request("GET", projectPath, viewer, nil, 404)
	request("GET", ownedPath+"/revisions", viewer, nil, 404)
}

func testConcurrentTeamRemoval(t *testing.T, store *Store, owner, departing account) {
	ctx := t.Context()
	team, err := store.createTeam(ctx, owner.ID, "Concurrent removal")
	if err != nil {
		t.Fatal(err)
	}
	join, err := store.invite(ctx, owner.ID, invitationTarget{TeamID: &team.ID}, departing.Email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.accept(ctx, departing, join); err != nil {
		t.Fatal(err)
	}
	project, err := store.create(ctx, owner.ID, "Existing", "private", &team.ID)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := store.invite(ctx, owner.ID, invitationTarget{ProjectID: &project.ID}, departing.Email)
	if err != nil {
		t.Fatal(err)
	}
	personal, err := store.create(ctx, departing.ID, "Moving", "private", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 4)
	go func() {
		<-start
		err := store.moveProject(ctx, departing.ID, personal.ID, nil, team.ID)
		if errors.Is(err, errTeamDenied) {
			err = nil
		}
		done <- err
	}()
	go func() {
		<-start
		_, err := store.create(ctx, departing.ID, "New", "private", &team.ID)
		if errors.Is(err, errTeamDenied) {
			err = nil
		}
		done <- err
	}()
	go func() {
		<-start
		_, err := store.accept(ctx, departing, pending)
		if errors.Is(err, errInvitation) {
			err = nil
		}
		done <- err
	}()
	go func() {
		<-start
		err := store.transferProject(ctx, team.ID, project.ID, owner.ID, owner.ID, departing.ID)
		var f *fault
		if errors.As(err, &f) && f.message.Key == "接任者必须是当前团队成员" {
			err = nil
		}
		done <- err
	}()
	close(start)
	if err := store.removeTeamMember(ctx, owner.ID, team.ID, departing.ID); err != nil {
		t.Error(err)
	}
	for range 4 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	projects, err := store.teamProjects(ctx, owner.ID, team.ID)
	if err != nil || len(projects) == 0 {
		t.Fatalf("list team projects: %v %v", projects, err)
	}
	for _, p := range projects {
		if !p.CanManage || !p.CanPublish {
			t.Fatalf("project left without successor: %+v", p)
		}
		if _, err := store.project(ctx, departing.ID, p.ID); !errors.Is(err, errDenied) {
			t.Fatalf("removed member retained project %s: %v", p.ID, err)
		}
	}
}
