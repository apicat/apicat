package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/apicat/apicat/v3/internal/snapshot"
)

func testProjectOwnership(t *testing.T, store *Store, request func(string, string, string, any, int) []byte, accountFor func(string) (account, string), personalID string) {
	t.Helper()
	ctx := t.Context()
	lead, leadToken := accountFor("team-owner")
	old, oldToken := accountFor("project-owner")
	next, nextToken := accountFor("successor")
	team, err := store.createTeam(ctx, lead.ID, "Product")
	if err != nil {
		t.Fatal(err)
	}
	invite := func(actor string, target invitationTarget, a account) string {
		t.Helper()
		code, err := store.invite(ctx, actor, target, a.Email)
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
	teamTarget := invitationTarget{TeamID: &team.ID}
	accept(old, invite(lead.ID, teamTarget, old))
	p, err := store.create(ctx, old.ID, "Catalog", "private", &team.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := "/projects/" + p.ID
	ownerPath := "/teams/" + team.ID + path + "/owner"
	transfer := func(expected, candidate string) map[string]string {
		return map[string]string{"expectedOwnerId": expected, "newOwnerId": candidate}
	}
	payload := transfer(old.ID, next.ID)
	source := snapshot.Bundle{Entry: "openapi.yaml", Files: map[string]string{"openapi.yaml": "openapi: 3.1.0\ninfo: {title: Catalog, version: '1'}\npaths: {}\n"}}
	request("POST", path+"/publish", oldToken, map[string]any{"base": 0, "copyId": strings.Repeat("o", 26), "source": source}, 201)
	original := request("GET", path+"/raw/openapi", oldToken, nil, 200)
	request("GET", path+"/revisions", leadToken, nil, 404)
	request("GET", ownerPath, "", nil, 401)
	request("GET", ownerPath, oldToken, nil, 403)
	request("PUT", ownerPath, oldToken, payload, 403)
	request("GET", ownerPath, nextToken, nil, 404)
	request("PUT", ownerPath, nextToken, payload, 404)
	personal := "/teams/" + team.ID + "/projects/" + personalID + "/owner"
	request("GET", personal, leadToken, nil, 404)
	request("PUT", personal, leadToken, payload, 404)
	otherTeam, err := store.createTeam(ctx, lead.ID, "Another team")
	if err != nil {
		t.Fatal(err)
	}
	request("PUT", "/teams/"+otherTeam.ID+path+"/owner", leadToken, payload, 404)
	request("PUT", ownerPath, leadToken, transfer("", next.ID), 400)
	pending := invite(lead.ID, teamTarget, next)
	request("PUT", ownerPath, leadToken, payload, 400)
	accept(next, pending)
	var options projectOwnership
	if err := json.Unmarshal(request("GET", ownerPath, leadToken, nil, 200), &options); err != nil || options.Owner != old ||
		len(options.Candidates) != 2 || !slices.Contains(options.Candidates, lead) || !slices.Contains(options.Candidates, next) {
		t.Fatalf("ownership options: %+v, %v", options, err)
	}
	projectTarget := invitationTarget{ProjectID: &p.ID}
	invite(old.ID, projectTarget, next)
	request("GET", path, nextToken, nil, 404)
	request("PUT", ownerPath, leadToken, payload, 200)
	request("PUT", ownerPath, leadToken, payload, 200) // replay a successful transfer
	request("PUT", ownerPath, leadToken, transfer(old.ID, lead.ID), 409)
	var roster membershipList
	if err := json.Unmarshal(request("GET", path+"/members", nextToken, nil, 200), &roster); err != nil || len(roster.Invitations) != 0 || len(roster.Members) != 2 || roster.Members[0].ID != next.ID || !roster.Members[0].Owner || !roster.Members[0].CanPublish {
		t.Fatalf("members after transfer: %+v, %v", roster, err)
	}
	request("GET", path+"/members", oldToken, nil, 403)
	request("PATCH", path+"/visibility", oldToken, map[string]string{"visibility": "public"}, 403)
	request("POST", path+"/invitations", oldToken, map[string]string{"email": lead.Email}, 403)
	request("DELETE", path+"/members/"+next.ID, oldToken, nil, 403)
	var denied *fault
	if err := store.setPublish(ctx, old.ID, p.ID, old.ID, false); !errors.As(err, &denied) || denied.status != 403 {
		t.Fatal("accepted a roster edit authorized before transfer")
	}
	before, err := store.project(ctx, old.ID, p.ID)
	if err != nil || before.CanManage || !before.CanPublish || !before.CanReadHistory || before.Visibility != "private" || before.Revision != 1 {
		t.Fatalf("previous owner's access: %+v, %v", before, err)
	}
	if raw := request("GET", path+"/raw/openapi", nextToken, nil, 200); !bytes.Equal(raw, original) {
		t.Fatal("published source changed during transfer")
	}
	var history revisionPage
	if err := json.Unmarshal(request("GET", path+"/revisions", nextToken, nil, 200), &history); err != nil || len(history.Revisions) != 1 || history.Revisions[0].Author != old.Email || history.Revisions[0].Revision != 1 {
		t.Fatalf("history after transfer: %+v, %v", history, err)
	}
	request("GET", path+"/document?revision=1", nextToken, nil, 200)
	request("GET", path+"/revisions", leadToken, nil, 404)
	request("PATCH", path+"/members/"+old.ID, nextToken, map[string]bool{"canPublish": false}, 200)
	// Both recipients are on the team. Only the winner of the concurrent
	// confirmations can become owner, including promotion from read-only.
	results := make(chan error, 2)
	for _, candidate := range []string{old.ID, lead.ID} {
		go func() { results <- store.transferProject(ctx, team.ID, p.ID, lead.ID, next.ID, candidate) }()
	}
	wins, conflicts := 0, 0
	for range 2 {
		err := <-results
		var f *fault
		switch {
		case err == nil:
			wins++
		case errors.As(err, &f) && f.status == 409:
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("concurrent ownership changes: %d successes, %d conflicts", wins, conflicts)
	}
	current, err := store.projectOwnership(ctx, team.ID, p.ID, lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	request("PUT", ownerPath, leadToken, transfer(current.Owner.ID, old.ID), 200)
	after, err := store.project(ctx, old.ID, p.ID)
	if err != nil || !after.CanPublish || !after.CanManage {
		t.Fatalf("restored owner permissions: %+v, %v", after, err)
	}
}
