package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func testProjectMove(t *testing.T, store *Store, request func(string, string, string, any, int) []byte, accountFor func(string) (account, string)) {
	t.Helper()
	ctx := t.Context()
	owner, author := accountFor("move-owner")
	first, firstToken := accountFor("first-lead")
	second, secondToken := accountFor("second-lead")
	guest, guestToken := accountFor("project-guest")
	team := func(lead account, name string) string {
		t.Helper()
		created, err := store.createTeam(ctx, lead.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		return created.ID
	}
	invite := func(actor account, target invitationTarget, member account) string {
		t.Helper()
		code, err := store.invite(ctx, actor.ID, target, member.Email)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	accept := func(a account, code string) {
		t.Helper()
		if _, err := store.accept(ctx, a, code); err != nil {
			t.Fatal(err)
		}
	}
	a, b := team(first, "First"), team(second, "Second")
	conflict := team(owner, "Conflict")
	p, err := store.create(ctx, owner.ID, "Inventory", "private", nil)
	if err != nil || !p.CanMove {
		t.Fatalf("personal project: %+v %v", p, err)
	}
	if _, err := store.create(ctx, owner.ID, p.Name, "private", &conflict); err != nil {
		t.Fatal(err)
	}
	path := "/projects/" + p.ID
	move := func(token string, from *string, to string, status int) {
		t.Helper()
		request("PUT", path+"/workspace", token, map[string]any{"expectedTeamId": from, "teamId": to}, status)
	}
	get := func(token string) projectInfo {
		t.Helper()
		var info projectInfo
		if err := json.Unmarshal(request("GET", path, token, nil, 200), &info); err != nil {
			t.Fatal(err)
		}
		return info
	}
	spec := "openapi: 3.1.0\ninfo: {title: Inventory, version: '1'}\npaths: {}\n"
	source := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": spec}}
	request("POST", path+"/publish", author, map[string]any{"base": 0, "copyId": strings.Repeat("m", 26), "source": source}, 201)
	projectTarget := invitationTarget{ProjectID: &p.ID}
	accept(guest, invite(owner, projectTarget, guest))
	pending := invite(owner, projectTarget, second)
	move("", nil, a, 401)
	move(guestToken, nil, a, 403)
	move(firstToken, nil, a, 404)
	move(author, nil, "", 400)
	move(author, nil, conflict, 409)
	join := invite(first, invitationTarget{TeamID: &a}, owner)
	move(author, nil, a, 404)
	if info := get(author); info.TeamID != nil || !info.CanMove {
		t.Fatalf("failed move changed personal project: %+v", info)
	}
	accept(owner, join)
	move(author, nil, a, 200)
	if info := get(author); info.TeamID == nil || *info.TeamID != a || !info.CanManage || !info.CanPublish || info.CanMove {
		t.Fatalf("project owner after move: %+v", info)
	}
	if info := get(firstToken); !info.CanMove || info.CanManage || info.CanReadHistory || info.CanPublish {
		t.Fatalf("team owner after move: %+v", info)
	}
	move(author, &a, conflict, 403) // A project manager cannot take a team project away.
	move(firstToken, &a, a, 400)
	move(firstToken, nil, b, 409)
	move(firstToken, &a, b, 404)
	accept(first, invite(second, invitationTarget{TeamID: &b}, first))
	move(firstToken, &a, b, 400) // The project owner must also belong to the destination.
	accept(owner, invite(second, invitationTarget{TeamID: &b}, owner))
	move(firstToken, &a, b, 200)
	request("GET", path, firstToken, nil, 404)
	if bytes.Contains(request("GET", "/teams/"+a, firstToken, nil, 200), []byte(p.ID)) ||
		!bytes.Contains(request("GET", "/teams/"+b, secondToken, nil, 200), []byte(p.ID)) {
		t.Fatal("team lists did not reflect the move")
	}
	if info := get(author); info.ID != p.ID || info.TeamID == nil || *info.TeamID != b || info.Visibility != "private" || info.Revision != 1 {
		t.Fatalf("project after second move: %+v", info)
	}
	if info := get(guestToken); info.TeamID != nil || info.CanMove || info.CanPublish || !info.CanReadHistory {
		t.Fatalf("external member access: %+v", info)
	}
	if raw := request("GET", path+"/raw/openapi", guestToken, nil, 200); string(raw) != spec {
		t.Fatal("document changed during move")
	}
	request("GET", path+"/revisions", secondToken, nil, 404)
	accept(second, pending)
	request("GET", path+"/document?revision=1", secondToken, nil, 200)
	request("DELETE", "/teams/"+a+"/members/"+owner.ID, firstToken, nil, 200)
	request("POST", path+"/publish", author, map[string]any{"base": 1, "copyId": strings.Repeat("m", 26), "source": source}, 201)
	request("POST", path+"/revisions/1/restore", author, map[string]int{"base": 2}, 201)

	// Competing confirmations from the same personal workspace must not
	// silently move a project twice, even if both teams have the same owner.
	unpublished, err := store.create(ctx, owner.ID, "Unpublished", "public", nil)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, dest := range []string{conflict, team(owner, "Another")} {
		go func() { results <- store.moveProject(ctx, owner.ID, unpublished.ID, nil, dest) }()
	}
	wins := 0
	for range 2 {
		err := <-results
		var f *fault
		if err == nil {
			wins++
		} else if !errors.As(err, &f) || f.status != 409 {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("concurrent moves: %d successes", wins)
	}
}
