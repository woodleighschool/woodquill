//go:build e2e

package e2e

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/woodleighschool/goodies/auth/v2/authn"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/test/e2e/adminapi"
)

func createSet(t *testing.T, api *adminapi.ClientWithResponses, name string) int64 {
	t.Helper()
	created, err := api.CreateSetWithResponse(t.Context(), adminapi.SetDetails{Name: name})
	check(t, err)
	if created.JSON201 == nil || !created.JSON201.Manager || created.JSON201.Name != name {
		t.Fatalf("create set: %s", created.Body)
	}
	return created.JSON201.Id
}

func TestSetMembership(t *testing.T) {
	ctx := t.Context()
	server := startTestServer(t, "http://127.0.0.1:1")
	api := server.API
	hash, err := authn.HashPassword("member password")
	check(t, err)
	memberID, err := account.Create(ctx, server.Pool, account.LocalIssuer, "owner@example.org", "Jordan A", hash, false)
	check(t, err)
	_, err = account.Create(ctx, server.Pool, account.LocalIssuer, "other@example.org", "Jordan B", hash, false)
	check(t, err)
	id := createSet(t, api, "Orientation")
	duplicate, err := api.CreateSetWithResponse(ctx, adminapi.SetDetails{Name: " orientation "})
	check(t, err)
	if duplicate.StatusCode() != http.StatusConflict {
		t.Fatalf("duplicate set: %d", duplicate.StatusCode())
	}
	last, err := api.RemoveMemberWithResponse(ctx, id, server.AdminID)
	check(t, err)
	if last.StatusCode() != http.StatusConflict {
		t.Fatalf("removed last manager: %d", last.StatusCode())
	}
	available := &adminapi.ListPeopleParams{
		Q: new("JOR"), Sort: new("name.desc"), Page: new(int32(2)), PerPage: new(int32(1)), Available: new(true),
	}
	candidates, err := api.ListPeopleWithResponse(ctx, id, available)
	check(t, err)
	if page := candidates.JSON200; page == nil || page.Count != 2 || len(page.Items) != 1 || page.Items[0].Id != memberID {
		t.Fatalf("available page: %s", candidates.Body)
	}
	add, err := api.SetMembershipWithResponse(ctx, id, memberID, adminapi.Membership{})
	check(t, err)
	if add.JSON200 == nil || add.JSON200.Id != memberID || add.JSON200.Manager {
		t.Fatalf("add member: %s", add.Body)
	}
	members, err := api.ListPeopleWithResponse(ctx, id, &adminapi.ListPeopleParams{Q: new("Jordan")})
	check(t, err)
	if page := members.JSON200; page == nil || page.Count != 1 || len(page.Items) != 1 || page.Items[0] != *add.JSON200 {
		t.Fatalf("members: %s", members.Body)
	}

	assertMemberRestrictions(t, server, id, memberID)
}

func assertMemberRestrictions(t *testing.T, server *testServer, id, memberID int64) {
	t.Helper()
	ctx := t.Context()
	api := server.API
	jar, err := cookiejar.New(nil)
	check(t, err)
	client := &http.Client{Jar: jar, Timeout: server.Client.Timeout}
	member, err := adminapi.NewClientWithResponses(server.BaseURL, adminapi.WithHTTPClient(client))
	check(t, err)
	login, err := member.CreateSessionWithResponse(ctx, adminapi.SessionCreateInputBody{Email: "owner@example.org", Password: "member password"})
	check(t, err)
	if login.JSON200 == nil || login.JSON200.Id != memberID || login.JSON200.Admin {
		t.Fatalf("member login: %d", login.StatusCode())
	}
	for _, candidates := range []bool{false, true} {
		hidden, err := member.ListPeopleWithResponse(ctx, id, &adminapi.ListPeopleParams{Available: &candidates})
		check(t, err)
		if page := hidden.JSON200; page == nil || page.Count != 0 || page.Items == nil || len(page.Items) != 0 {
			t.Fatalf("member saw accounts: %s", hidden.Body)
		}
	}
	elevated, err := member.SetMembershipWithResponse(ctx, id, memberID, adminapi.Membership{Manager: true})
	check(t, err)
	if elevated.StatusCode() != http.StatusNotFound {
		t.Fatalf("member changed own role: %d", elevated.StatusCode())
	}
	promote, err := api.SetMembershipWithResponse(ctx, id, memberID, adminapi.Membership{Manager: true})
	check(t, err)
	if promote.JSON200 == nil || !promote.JSON200.Manager {
		t.Fatalf("promote: %s", promote.Body)
	}
	updated, err := member.UpdateSetWithResponse(ctx, id, adminapi.SetDetails{Name: "  Induction "})
	check(t, err)
	if set := updated.JSON200; set == nil || set.Name != "Induction" || set.Id != id || !set.Manager || set.Assistants == nil {
		t.Fatalf("update by manager: %s", updated.Body)
	}
	for _, want := range []int{http.StatusNoContent, http.StatusNotFound} {
		removed, err := api.RemoveMemberWithResponse(ctx, id, memberID)
		check(t, err)
		if removed.StatusCode() != want {
			t.Fatalf("remove member: got %d want %d", removed.StatusCode(), want)
		}
	}
	revoked, err := member.GetSetWithResponse(ctx, id)
	check(t, err)
	if revoked.StatusCode() != http.StatusNotFound {
		t.Fatalf("revoked member retained library access: %d", revoked.StatusCode())
	}
}

func TestDraftAssistantOutage(t *testing.T) {
	ctx := t.Context()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "private upstream details", http.StatusBadGateway)
	}))
	defer upstream.Close()
	api := startTestServer(t, upstream.URL).API
	id := createSet(t, api, "Help desk")
	unavailable, err := api.DraftAssistantWithResponse(ctx, id, adminapi.Brief{Provider: "compatible", Text: "Write a quiz"})
	check(t, err)
	if problem := unavailable.ApplicationproblemJSON503; problem == nil || problem.Detail == nil || problem.Errors != nil || strings.Contains(*problem.Detail, "private") {
		t.Fatalf("provider outage: %d %s", unavailable.StatusCode(), unavailable.Body)
	}
}

func TestSetLibrary(t *testing.T) {
	ctx := t.Context()
	api := startTestServer(t, "http://127.0.0.1:1").API
	id := createSet(t, api, "Help desk")
	note := adminapi.Material{Name: new("Office hours"), Content: new("Monday")}
	added, err := api.CreateResourceWithResponse(ctx, id, note)
	check(t, err)
	if added.JSON201 == nil {
		t.Fatalf("create resource: %s", added.Body)
	}
	resourceID := added.JSON201.Id
	note.Content = new("Tuesday")
	replaced, err := api.ReplaceResourceWithResponse(ctx, id, resourceID, note)
	check(t, err)
	if resource := replaced.JSON200; resource == nil || resource.Id != resourceID || resource.VersionId == added.JSON201.VersionId {
		t.Fatalf("replace resource: %s", replaced.Body)
	}
	source, err := api.GetSourceWithResponse(ctx, replaced.JSON200.VersionId)
	check(t, err)
	if source.JSON200 == nil || source.JSON200.Content != "Tuesday" {
		t.Fatalf("get source: %s", source.Body)
	}
	draft := adminapi.Draft{
		Name: "Contact", Instructions: "Answer from office hours.", Provider: "compatible",
		Starters: []string{}, ResourceIds: []int64{resourceID},
	}
	assistant, err := api.CreateAssistantWithResponse(ctx, id, draft)
	check(t, err)
	if saved := assistant.JSON201; saved == nil || !saved.Author || len(saved.ResourceIds) != 1 || saved.ResourceIds[0] != resourceID {
		t.Fatalf("create assistant: %s", assistant.Body)
	}
	assistantID := assistant.JSON201.Id
	draft.Name = "Support"
	draft.ShowSources = new(true)
	updated, err := api.UpdateAssistantWithResponse(ctx, id, assistantID, nil, draft)
	check(t, err)
	if saved := updated.JSON200; saved == nil || saved.Id != assistantID || saved.Name != draft.Name || !saved.ShowSources {
		t.Fatalf("update assistant: %s", updated.Body)
	}
	removed, err := api.RemoveAssistantWithResponse(ctx, id, assistantID)
	check(t, err)
	if removed.StatusCode() != http.StatusNoContent {
		t.Fatalf("remove assistant: %d", removed.StatusCode())
	}
	deleted, err := api.RemoveResourceWithResponse(ctx, id, resourceID)
	check(t, err)
	if deleted.StatusCode() != http.StatusNoContent {
		t.Fatalf("remove resource: %d", deleted.StatusCode())
	}
	library, err := api.GetSetWithResponse(ctx, id)
	check(t, err)
	if data := library.JSON200; data == nil || len(data.Assistants) != 0 || len(data.Resources) != 0 {
		t.Fatalf("get library after removal: %s", library.Body)
	}
}
