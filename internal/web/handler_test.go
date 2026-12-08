package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gopher-launch/curu/internal/activity"
	"github.com/gopher-launch/curu/internal/auth"
	"github.com/gopher-launch/curu/internal/authorization"
	"github.com/gopher-launch/curu/internal/session"
)

func TestHealthEndpoints(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	ready.Store(true)
	handler := newTestHandler(t, ready.Load)

	tests := []struct {
		path string
		body string
	}{
		{path: "/health/live", body: "ok\n"},
		{path: "/health/ready", body: "ready\n"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.String() != tt.body {
				t.Errorf("response = (%d, %q)", response.Code, response.Body.String())
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q", response.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestReadinessFailsClosedBeforeServerStarts(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	handler := newTestHandler(t, ready.Load)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != "not ready\n" {
		t.Errorf("response = (%d, %q)", response.Code, response.Body.String())
	}
}

func TestUnknownRouteUsesEscapedLayout(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	handler := newTestHandler(t, ready.Load)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/%3Cscript%3E", nil)
	request.Header.Set("Authorization", "Bearer owner")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d", response.Code)
	}
	body := response.Body.String()
	if !strings.Contains(body, "Curu") || strings.Contains(body, "/<script>") || !strings.Contains(body, "/&lt;script&gt;") {
		t.Errorf("body is missing layout or contains unescaped input: %q", body)
	}
}

func TestActivityLibraryListSearchAndEmptyStates(t *testing.T) {
	t.Parallel()

	duration := 300
	library := &fakeActivityLibrary{items: []activity.Summary{{
		ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		Title: "Evasion Gauntlet", Summary: "Footwork and acceleration", DurationSeconds: &duration,
	}}}
	handler := newTestHandlerWithLibrary(t, library)
	request := httptest.NewRequest(http.MethodGet, "/activities?q=Evasion%20%26%20%3Cscript%3E", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %q", response.Code, response.Body.String())
	}
	if library.search != "Evasion & <script>" || library.principal.OwnerID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatalf("library input = principal %+v, search %q", library.principal, library.search)
	}
	body := response.Body.String()
	if !strings.Contains(body, `href="/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb?`) || !strings.Contains(body, "Evasion Gauntlet") {
		t.Errorf("list omitted stable link or known activity: %q", body)
	}
	if strings.Contains(body, "<script>Evasion") || !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("search was not safely rendered: %q", body)
	}

	library.items = nil
	empty := httptest.NewRecorder()
	emptyRequest := httptest.NewRequest(http.MethodGet, "/activities", nil)
	emptyRequest.Header.Set("Authorization", "Bearer owner")
	handler.ServeHTTP(empty, emptyRequest)
	if !strings.Contains(empty.Body.String(), "activity library is empty") {
		t.Errorf("empty library state missing: %q", empty.Body.String())
	}

	noMatch := httptest.NewRecorder()
	noMatchRequest := httptest.NewRequest(http.MethodGet, "/activities?q=unknown", nil)
	noMatchRequest.Header.Set("Authorization", "Bearer owner")
	handler.ServeHTTP(noMatch, noMatchRequest)
	if !strings.Contains(noMatch.Body.String(), "No current activities match") {
		t.Errorf("empty search state missing: %q", noMatch.Body.String())
	}
}

func TestActivityDiscoveryFiltersPreserveContextAndRejectInvalidRanges(t *testing.T) {
	t.Parallel()
	duration := 300
	library := &fakeActivityLibrary{items: []activity.Summary{{
		ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		Title: "Passing square", Phase: "Warmup", Theme: "Handling", Tags: []string{"ball", "scan"}, DurationSeconds: &duration,
	}}}
	library.item = activity.Activity{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Passing square", Revision: 1}
	handler := newTestHandlerWithLibrary(t, library)
	request := httptest.NewRequest(http.MethodGet, "/activities?q=pass&phase=Warmup&theme=Handling&tag=ball&min_duration=240&max_duration=360", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %q", response.Code, response.Body.String())
	}
	if library.query.Search != "pass" || library.query.Phase != "Warmup" || library.query.Theme != "Handling" || library.query.Tag != "ball" ||
		library.query.MinDurationSeconds == nil || *library.query.MinDurationSeconds != 240 || library.query.MaxDurationSeconds == nil || *library.query.MaxDurationSeconds != 360 {
		t.Fatalf("library query = %+v", library.query)
	}
	body := response.Body.String()
	for _, wanted := range []string{`name="phase" maxlength="100" value="Warmup"`, `name="theme" maxlength="100" value="Handling"`,
		`name="tag" maxlength="50" value="ball"`, `name="min_duration"`, `value="240"`, `Passing square`, `Phase: Warmup`, `Theme: Handling`, `Tags: ball, scan`} {
		if !strings.Contains(body, wanted) {
			t.Errorf("filtered response missing %q: %q", wanted, body)
		}
	}
	if !strings.Contains(body, `/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb?`) || !strings.Contains(body, `phase=Warmup`) {
		t.Errorf("detail link did not retain discovery context: %q", body)
	}
	detailRequest := httptest.NewRequest(http.MethodGet, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb?q=pass&phase=Warmup&theme=Handling&tag=ball&min_duration=240&max_duration=360", nil)
	detailRequest.Header.Set("Authorization", "Bearer owner")
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, detailRequest)
	if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), `href="/activities?`) || !strings.Contains(detailResponse.Body.String(), `phase=Warmup`) {
		t.Errorf("detail back link did not retain discovery context: status=%d body=%q", detailResponse.Code, detailResponse.Body.String())
	}

	for _, target := range []string{"/activities?min_duration=361&max_duration=360", "/activities?tag=one&tag=two", "/activities?unknown=value"} {
		invalid := httptest.NewRequest(http.MethodGet, target, nil)
		invalid.Header.Set("Authorization", "Bearer owner")
		invalidResponse := httptest.NewRecorder()
		handler.ServeHTTP(invalidResponse, invalid)
		if invalidResponse.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, invalidResponse.Code)
		}
	}
}

func TestSessionActivityDiscoveryBoundsPagesEmptyResultsAndOwnerAccess(t *testing.T) {
	t.Parallel()
	const sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	items := make([]activity.Summary, 101)
	for i := range items {
		items[i] = activity.Summary{ID: fmt.Sprintf("%08d-0000-4000-8000-%012d", i+1, i+1), OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: fmt.Sprintf("Activity %03d", i)}
	}
	library := &fakeActivityLibrary{items: items, honorQueryBounds: true}
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 1, Blocks: []session.Block{{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", Name: "Main"}}}}
	handler := newTestHandlerWithSessionsAndLibrary(t, planner, library)

	get := func(path, token string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	first := get("/sessions/"+sessionID+"/activity-discovery?offset=0", "Bearer owner")
	if first.Code != http.StatusOK {
		t.Fatalf("first page status = %d; body = %q", first.Code, first.Body.String())
	}
	firstBody := first.Body.String()
	if strings.Count(firstBody, `name="activity_id"`) != 50 || !strings.Contains(firstBody, `id="activity-discovery-more" data-next-offset="50"`) || strings.Contains(firstBody, "Activity 050") {
		t.Fatalf("first page was not bounded/reachable: %q", firstBody)
	}
	second := get("/sessions/"+sessionID+"/activity-discovery?offset=50", "Bearer owner")
	secondBody := second.Body.String()
	if second.Code != http.StatusOK || !strings.Contains(secondBody, "Activity 050") || !strings.Contains(secondBody, "Activity 099") || strings.Contains(secondBody, "Activity 049") || strings.Contains(secondBody, "Activity 100") {
		t.Fatalf("second page ordering/boundary incorrect: %d %q", second.Code, secondBody)
	}
	last := get("/sessions/"+sessionID+"/activity-discovery?offset=100", "Bearer owner")
	if last.Code != http.StatusOK || strings.Count(last.Body.String(), `name="activity_id"`) != 1 || strings.Contains(last.Body.String(), "activity-discovery-more") || !strings.Contains(last.Body.String(), "Activity 100") {
		t.Fatalf("last page incorrect: %d %q", last.Code, last.Body.String())
	}
	empty := get("/sessions/"+sessionID+"/activity-discovery?q=missing&offset=0", "Bearer owner")
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `role="status"`) || !strings.Contains(empty.Body.String(), "No current activities match") {
		t.Fatalf("empty discovery state missing: %d %q", empty.Code, empty.Body.String())
	}
	denied := get("/sessions/"+sessionID+"/activity-discovery?offset=0", "Bearer stranger")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("other owner discovery status = %d; body = %q", denied.Code, denied.Body.String())
	}
	tooFar := get("/sessions/"+sessionID+"/activity-discovery?offset=5050", "Bearer owner")
	if tooFar.Code != http.StatusBadRequest {
		t.Fatalf("over-bound discovery offset status = %d; body = %q", tooFar.Code, tooFar.Body.String())
	}

	cookie := csrfCookie(t, handler)
	values := "title=Plan&intent=&revision=1&block_id=cccccccc-cccc-4ccc-8ccc-cccccccccccc&block_name=Main&block_intent=&block_notes=&block_observation_lens=&block_allocation_seconds=&activity_id=" + items[50].ID + "&add_to_block=cccccccc-cccc-4ccc-8ccc-cccccccccccc&csrf_token=" + cookie.Value
	request := newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/placements", values)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || planner.action.ActivityID != items[50].ID {
		t.Fatalf("later-page selection was not placed: status=%d action=%+v", response.Code, planner.action)
	}
}

func TestSessionAndTemplateEditorsRenderBoundedDiscoveryIncludingEmptyState(t *testing.T) {
	t.Parallel()
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	items := make([]activity.Summary, 51)
	for i := range items {
		items[i] = activity.Summary{ID: fmt.Sprintf("%08d-0000-4000-8000-%012d", i+1, i+1), OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: fmt.Sprintf("Activity %03d", i)}
	}
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 1, Blocks: []session.Block{{ID: blockID, Name: "Main"}}}}
	handler := newTestHandlerWithTemplatesAndLibrary(t, planner, &fakeActivityLibrary{items: items, honorQueryBounds: true})
	request := httptest.NewRequest(http.MethodGet, "/templates/"+sessionID+"/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || strings.Count(response.Body.String(), `type="radio" name="activity_id"`) != 50 || !strings.Contains(response.Body.String(), `id="activity-discovery-more" data-next-offset="50"`) {
		t.Fatalf("template editor paging missing: status=%d count=%d more=%t", response.Code, strings.Count(response.Body.String(), `type="radio" name="activity_id"`), strings.Contains(response.Body.String(), `id="activity-discovery-more" data-next-offset="50"`))
	}

	emptyPlanner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Empty", Revision: 1, Blocks: []session.Block{{ID: blockID, Name: "Main"}}}}
	emptyHandler := newTestHandlerWithSessionsAndLibrary(t, emptyPlanner, &fakeActivityLibrary{honorQueryBounds: true})
	emptyRequest := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	emptyRequest.Header.Set("Authorization", "Bearer owner")
	emptyResponse := httptest.NewRecorder()
	emptyHandler.ServeHTTP(emptyResponse, emptyRequest)
	if emptyResponse.Code != http.StatusOK || strings.Count(emptyResponse.Body.String(), `id="activity-filter-empty"`) != 1 || !strings.Contains(emptyResponse.Body.String(), `role="status"`) || !strings.Contains(emptyResponse.Body.String(), "No current activities match") {
		t.Fatalf("initial empty editor state missing: %d %q", emptyResponse.Code, emptyResponse.Body.String())
	}
}

func TestSessionCreateEditConflictPreservesCompleteSubmission(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	planner := &fakeSessionPlanner{item: session.Session{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Draft", Revision: 4}}
	handler := newTestHandlerWithSessions(t, planner)
	cookie := csrfCookie(t, handler)
	values := "title=Future+session&date=&group_context=U12&intent=Support&block_id=&block_name=Arrival&block_intent=Explore&block_notes=Choose+freely&block_observation_lens=Scanning&revision=4&csrf_token=" + cookie.Value
	request := httptest.NewRequest(http.MethodPost, "/sessions/"+id, strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || planner.operation != "update" || planner.revision != 4 || planner.input.Date != nil || len(planner.input.Blocks) != 1 {
		t.Fatalf("response/update = %d/%q/%d %+v", response.Code, planner.operation, planner.revision, planner.input)
	}
	planner.err = session.ErrConflict
	stale := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/sessions/"+id, strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	handler.ServeHTTP(stale, request)
	body := stale.Body.String()
	for _, wanted := range []string{"Future session", "U12", "Arrival", "Choose freely", "Scanning", "newer revision exists"} {
		if stale.Code != http.StatusConflict || !strings.Contains(body, wanted) {
			t.Fatalf("conflict omitted %q: status %d body %q", wanted, stale.Code, body)
		}
	}
	planner.err = session.ErrArchivedConflict
	archivedConflict := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/sessions/"+id, strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	handler.ServeHTTP(archivedConflict, request)
	body = archivedConflict.Body.String()
	for _, wanted := range []string{"Future session", "U12", "Arrival", "Choose freely", "Scanning", "was archived after you opened", `href="/sessions/` + id + `/archived">View saved session</a>`} {
		if archivedConflict.Code != http.StatusConflict || !strings.Contains(body, wanted) {
			t.Fatalf("archived conflict omitted %q: status %d body %q", wanted, archivedConflict.Code, body)
		}
	}
}

func TestSessionDetailAllowsBlocksWithoutActivitiesAndArchiveLifecycle(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	planner := &fakeSessionPlanner{item: session.Session{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Undated plan", Revision: 2, Blocks: []session.Block{{Name: "Warmup", Notes: "Freeform"}}}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+id, nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, wanted := range []string{"Undated plan", "No date set", "Warmup", "No activities are required"} {
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), wanted) {
			t.Fatalf("detail omitted %q: %q", wanted, response.Body.String())
		}
	}
	cookie := csrfCookie(t, handler)
	archive := httptest.NewRequest(http.MethodPost, "/sessions/"+id+"/archive", strings.NewReader("revision=2&csrf_token="+cookie.Value))
	archive.Header.Set("Authorization", "Bearer owner")
	archive.Header.Set("Origin", "https://curu.example")
	archive.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	archive.AddCookie(cookie)
	archived := httptest.NewRecorder()
	handler.ServeHTTP(archived, archive)
	if archived.Code != http.StatusSeeOther || archived.Header().Get("Location") != "/sessions/"+id+"/archived" || planner.operation != "archive" {
		t.Fatalf("archive = %d %q %q", archived.Code, archived.Header().Get("Location"), planner.operation)
	}
}

func TestSessionDuplicateActionsIncludeArchivedSourceAndRedirectToUndatedEditor(t *testing.T) {
	t.Parallel()
	const sourceID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const duplicateID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	planner := &fakeSessionPlanner{item: session.Session{ID: sourceID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Source plan", Revision: 4}}
	handler := newTestHandlerWithSessions(t, planner)

	currentDetail := httptest.NewRequest(http.MethodGet, "/sessions/"+sourceID, nil)
	currentDetail.Header.Set("Authorization", "Bearer owner")
	currentResponse := httptest.NewRecorder()
	handler.ServeHTTP(currentResponse, currentDetail)
	if currentResponse.Code != http.StatusOK || !strings.Contains(currentResponse.Body.String(), `action="/sessions/`+sourceID+`/duplicate"`) || !strings.Contains(currentResponse.Body.String(), "Duplicate as undated plan") {
		t.Fatalf("current duplicate action missing: status=%d body=%q", currentResponse.Code, currentResponse.Body.String())
	}

	cookie := csrfCookie(t, handler)
	planner.item.ID = duplicateID
	duplicate := newOwnerMutation(t, cookie, "/sessions/"+sourceID+"/duplicate", "revision=4&csrf_token="+cookie.Value)
	duplicateResponse := httptest.NewRecorder()
	handler.ServeHTTP(duplicateResponse, duplicate)
	if duplicateResponse.Code != http.StatusSeeOther || duplicateResponse.Header().Get("Location") != "/sessions/"+duplicateID+"/edit?duplicated=1" || planner.operation != "duplicate" || planner.id != sourceID || planner.revision != 4 || planner.archived {
		t.Fatalf("current duplicate = status %d location %q planner %+v", duplicateResponse.Code, duplicateResponse.Header().Get("Location"), planner)
	}

	planner.item.ID = sourceID
	archivedDetail := httptest.NewRequest(http.MethodGet, "/sessions/"+sourceID+"/archived", nil)
	archivedDetail.Header.Set("Authorization", "Bearer owner")
	archivedResponse := httptest.NewRecorder()
	handler.ServeHTTP(archivedResponse, archivedDetail)
	if archivedResponse.Code != http.StatusOK || !strings.Contains(archivedResponse.Body.String(), `action="/sessions/`+sourceID+`/archived/duplicate"`) {
		t.Fatalf("archived duplicate action missing: status=%d body=%q", archivedResponse.Code, archivedResponse.Body.String())
	}

	planner.item.ID = duplicateID
	duplicate = newOwnerMutation(t, cookie, "/sessions/"+sourceID+"/archived/duplicate", "revision=4&csrf_token="+cookie.Value)
	duplicateResponse = httptest.NewRecorder()
	handler.ServeHTTP(duplicateResponse, duplicate)
	if duplicateResponse.Code != http.StatusSeeOther || !planner.archived {
		t.Fatalf("archived duplicate = status %d planner %+v", duplicateResponse.Code, planner)
	}

	edit := httptest.NewRequest(http.MethodGet, "/sessions/"+duplicateID+"/edit?duplicated=1", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	editResponse := httptest.NewRecorder()
	handler.ServeHTTP(editResponse, edit)
	if editResponse.Code != http.StatusOK || !strings.Contains(editResponse.Body.String(), "independent undated plan") {
		t.Fatalf("duplicate confirmation missing: status=%d body=%q", editResponse.Code, editResponse.Body.String())
	}
}

func TestTemplateConversionEditorArchiveAndConflictRecovery(t *testing.T) {
	t.Parallel()
	const sourceID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const templateID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	planner := &fakeSessionPlanner{item: session.Session{ID: sourceID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Tuesday plan", Revision: 4}}
	handler := newTestHandlerWithTemplates(t, planner)
	denied := httptest.NewRequest(http.MethodGet, "/templates", nil)
	denied.Header.Set("Authorization", "Bearer stranger")
	deniedResponse := httptest.NewRecorder()
	handler.ServeHTTP(deniedResponse, denied)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("unauthorized template list status = %d", deniedResponse.Code)
	}

	detail := httptest.NewRequest(http.MethodGet, "/sessions/"+sourceID, nil)
	detail.Header.Set("Authorization", "Bearer owner")
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, detail)
	if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), `action="/sessions/`+sourceID+`/template"`) {
		t.Fatalf("template action missing: %d %q", detailResponse.Code, detailResponse.Body.String())
	}

	cookie := csrfCookie(t, handler)
	planner.item.ID = templateID
	convert := newOwnerMutation(t, cookie, "/sessions/"+sourceID+"/template", "revision=4&csrf_token="+cookie.Value)
	converted := httptest.NewRecorder()
	handler.ServeHTTP(converted, convert)
	if converted.Code != http.StatusSeeOther || converted.Header().Get("Location") != "/templates/"+templateID+"/edit?created=1" || planner.operation != "save-template" || planner.id != sourceID || planner.archived {
		t.Fatalf("conversion = %d %q planner=%+v", converted.Code, converted.Header().Get("Location"), planner)
	}

	blockID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	planner.item = session.Session{ID: templateID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Reusable plan", Intent: "Support", Revision: 1, Blocks: []session.Block{{ID: blockID, Name: "Main", Intent: "Scan", ObservationLens: "Second option"}}}
	edit := httptest.NewRequest(http.MethodGet, "/templates/"+templateID+"/edit?created=1", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	edited := httptest.NewRecorder()
	handler.ServeHTTP(edited, edit)
	body := edited.Body.String()
	for _, wanted := range []string{"Edit template", "independent reusable copy", "Reusable plan", "Observation lens", `action="/templates/` + templateID + `"`} {
		if edited.Code != http.StatusOK || !strings.Contains(body, wanted) {
			t.Fatalf("template editor omitted %q: %d %q", wanted, edited.Code, body)
		}
	}
	if strings.Contains(body, `id="session-date"`) || strings.Contains(body, `id="group-context"`) {
		t.Fatalf("template editor exposed occurrence fields: %q", body)
	}

	values := "title=Reusable+edited&intent=Support&allocation_seconds=&block_id=" + blockID + "&block_name=Main&block_intent=Scan&block_observation_lens=Second+option&block_allocation_seconds=&revision=1&csrf_token=" + cookie.Value
	planner.err = session.ErrConflict
	stale := newOwnerMutation(t, cookie, "/templates/"+templateID, values)
	staleResponse := httptest.NewRecorder()
	handler.ServeHTTP(staleResponse, stale)
	if staleResponse.Code != http.StatusConflict || !strings.Contains(staleResponse.Body.String(), "newer revision exists") || !strings.Contains(staleResponse.Body.String(), "Reusable edited") {
		t.Fatalf("template conflict = %d %q", staleResponse.Code, staleResponse.Body.String())
	}

	planner.err = nil
	planner.item.Revision = 2
	archive := newOwnerMutation(t, cookie, "/templates/"+templateID+"/archive", "revision=2&csrf_token="+cookie.Value)
	archived := httptest.NewRecorder()
	handler.ServeHTTP(archived, archive)
	if archived.Code != http.StatusSeeOther || archived.Header().Get("Location") != "/templates/"+templateID+"/archived" || planner.operation != "archive" {
		t.Fatalf("template archive = %d %q planner=%+v", archived.Code, archived.Header().Get("Location"), planner)
	}
}

func TestTemplateInstantiationUsesDeliberateCurrentAndArchivedActions(t *testing.T) {
	t.Parallel()
	const templateID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const sessionID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	planner := &fakeSessionPlanner{item: session.Session{ID: templateID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Reusable plan", Revision: 3}}
	handler := newTestHandlerWithTemplates(t, planner)

	current := httptest.NewRequest(http.MethodGet, "/templates/"+templateID, nil)
	current.Header.Set("Authorization", "Bearer owner")
	currentResponse := httptest.NewRecorder()
	handler.ServeHTTP(currentResponse, current)
	if currentResponse.Code != http.StatusOK || !strings.Contains(currentResponse.Body.String(), `action="/templates/`+templateID+`/instantiate"`) {
		t.Fatalf("current template instantiate action missing: %d %q", currentResponse.Code, currentResponse.Body.String())
	}

	cookie := csrfCookie(t, handler)
	planner.item.ID = sessionID
	instantiate := newOwnerMutation(t, cookie, "/templates/"+templateID+"/instantiate", "revision=3&csrf_token="+cookie.Value)
	instantiateResponse := httptest.NewRecorder()
	handler.ServeHTTP(instantiateResponse, instantiate)
	if instantiateResponse.Code != http.StatusSeeOther || instantiateResponse.Header().Get("Location") != "/sessions/"+sessionID+"/edit?instantiated=1" || planner.operation != "instantiate-template" || planner.id != templateID || planner.archived {
		t.Fatalf("current instantiation = %d %q planner=%+v", instantiateResponse.Code, instantiateResponse.Header().Get("Location"), planner)
	}

	planner.item = session.Session{ID: templateID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Archived reusable plan", Revision: 4, Archived: true}
	archived := httptest.NewRequest(http.MethodGet, "/templates/"+templateID+"/archived", nil)
	archived.Header.Set("Authorization", "Bearer owner")
	archivedResponse := httptest.NewRecorder()
	handler.ServeHTTP(archivedResponse, archived)
	if archivedResponse.Code != http.StatusOK || !strings.Contains(archivedResponse.Body.String(), `action="/templates/`+templateID+`/archived/instantiate"`) || !strings.Contains(archivedResponse.Body.String(), "hidden from current templates") {
		t.Fatalf("archived template action missing: %d %q", archivedResponse.Code, archivedResponse.Body.String())
	}

	planner.item.ID = sessionID
	instantiateArchived := newOwnerMutation(t, cookie, "/templates/"+templateID+"/archived/instantiate", "revision=4&csrf_token="+cookie.Value)
	instantiateArchivedResponse := httptest.NewRecorder()
	handler.ServeHTTP(instantiateArchivedResponse, instantiateArchived)
	if instantiateArchivedResponse.Code != http.StatusSeeOther || planner.operation != "instantiate-template" || !planner.archived {
		t.Fatalf("archived instantiation = %d planner=%+v", instantiateArchivedResponse.Code, planner)
	}

	planner.item = session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Reusable plan", Revision: 1}
	edit := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit?instantiated=1", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	editResponse := httptest.NewRecorder()
	handler.ServeHTTP(editResponse, edit)
	if editResponse.Code != http.StatusOK || !strings.Contains(editResponse.Body.String(), "independent undated copy of the template") {
		t.Fatalf("instantiation confirmation missing: %d %q", editResponse.Code, editResponse.Body.String())
	}
}

func TestSessionDetailWithoutBlocksOmitsDeadOutlineAction(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	planner := &fakeSessionPlanner{item: session.Session{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Empty plan", Revision: 1}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+id, nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "This session has no blocks yet.") || !strings.Contains(body, `href="/sessions/`+id+`/edit"`) {
		t.Fatalf("zero-block reader response=%d body=%q", response.Code, body)
	}
	if strings.Contains(body, `href="#plan-outline"`) || strings.Contains(body, `id="plan-outline"`) {
		t.Fatalf("zero-block reader exposed a dead outline action: %q", body)
	}
}

func TestSessionDetailRendersPlacementSnapshotWithoutLibraryLookup(t *testing.T) {
	t.Parallel()
	duration := 75
	planDuration := 60
	planner := &fakeSessionPlanner{item: session.Session{
		ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Snapshot plan", Revision: 3,
		Blocks: []session.Block{{Name: "Warmup", Placements: []session.Placement{{
			Title: "Copied activity", Summary: "Saved summary", ContentMarkdown: "Use **cones**.\n\n<script>unsafe</script>", RecommendedDurationSeconds: &duration, DurationSeconds: &planDuration, LocalNotes: "Watch the defensive line",
			Phase: "Arrival", Theme: "Scanning", Tags: []string{"ball"},
		}}}},
	}}
	library := &fakeActivityLibrary{err: errors.New("library must not be queried")}
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"}, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), func() bool { return true }, fakeAuthenticator{}, policy, library, planner, BrowserConfig{PublicOrigin: "https://curu.example"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+planner.item.ID, nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{"Snapshot plan", "Copied activity", "Saved summary", "Plan duration:</strong> 1 minute", "Recommended duration: 75 seconds", "Plan-local notes:</strong> Watch the defensive line", "Arrival", "Scanning", "ball", "<strong>cones</strong>"} {
		if response.Code != http.StatusOK || !strings.Contains(body, wanted) {
			t.Fatalf("snapshot detail omitted %q: status %d body %q", wanted, response.Code, body)
		}
	}
	if library.calls != 0 || strings.Contains(body, "<script>unsafe</script>") {
		t.Fatalf("snapshot detail used library or rendered unsafe HTML: calls=%d body=%q", library.calls, body)
	}
}

func TestPhoneSessionReaderWalksCompleteReferencePlan(t *testing.T) {
	t.Parallel()
	const sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	placementNumber := 0
	placements := func(count int, prefix string) []session.Placement {
		items := make([]session.Placement, count)
		for i := range items {
			placementNumber++
			duration := 60
			items[i] = session.Placement{
				ID:              fmt.Sprintf("dddddddd-dddd-4ddd-8ddd-%012d", placementNumber),
				Title:           fmt.Sprintf("%s %d", prefix, i+1),
				Summary:         "Compact field cue",
				ContentMarkdown: "Keep the group moving and scan for support.",
				DurationSeconds: &duration,
			}
		}
		return items
	}
	block := func(position int, name string, count int) session.Block {
		return session.Block{ID: fmt.Sprintf("cccccccc-cccc-4ccc-8ccc-%012d", position), Name: name, Intent: "Clear field intent", Placements: placements(count, name)}
	}
	planner := &fakeSessionPlanner{item: session.Session{
		ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Complete field session", Revision: 3,
		Blocks: []session.Block{
			block(1, "Arrival", 3),
			block(2, "Dynamic warmup", 10),
			block(3, "Main block 1", 2),
			block(4, "Main block 2", 2),
			block(5, "Main block 3", 2),
			block(6, "Main block 4", 2),
			block(7, "Constraint game", 1),
			block(8, "Reflection and cheer", 1),
			block(9, "Cooldown and stretch", 1),
		},
	}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID, nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()

	for _, wanted := range []string{
		`<meta name="viewport" content="width=device-width, initial-scale=1">`,
		`@media (max-width: 34rem)`,
		`min-height: 2.75rem`,
		`aria-label="Plan outline"`,
		`class="reader-actions"`,
		`href="/sessions/` + sessionID + `/edit"`,
		`id="block-cccccccc-cccc-4ccc-8ccc-000000000002"`,
		`href="#activity-dddddddd-dddd-4ddd-8ddd-000000000004"`,
		"Arrival", "Dynamic warmup", "Main block 4", "Constraint game", "Reflection and cheer", "Cooldown and stretch",
		"Keep the group moving and scan for support.", "Back to plan outline",
	} {
		if response.Code != http.StatusOK || !strings.Contains(body, wanted) {
			t.Fatalf("phone reader omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
	if got, want := strings.Count(body, `<details class="activity-reader"`), placementNumber; got != want {
		t.Fatalf("expandable activity count = %d, want %d", got, want)
	}
	if strings.Contains(body, `<details class="activity-reader" open`) {
		t.Fatal("activity instructions should start collapsed for a compact outline")
	}
	if strings.Contains(body, `id="session-form"`) || strings.Contains(body, `name="block_name"`) {
		t.Fatal("reading view must remain separate from the session editor")
	}

	editRequest := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	editRequest.Header.Set("Authorization", "Bearer owner")
	editResponse := httptest.NewRecorder()
	handler.ServeHTTP(editResponse, editRequest)
	editBody := editResponse.Body.String()
	for _, wanted := range []string{`aria-label="Editable plan outline"`, "Jump directly to any saved part of the growing plan.", `href="#item-cccccccc-cccc-4ccc-8ccc-000000000009"`, `href="#item-dddddddd-dddd-4ddd-8ddd-000000000024"`} {
		if editResponse.Code != http.StatusOK || !strings.Contains(editBody, wanted) {
			t.Fatalf("editor outline omitted %q: status=%d body=%q", wanted, editResponse.Code, editBody)
		}
	}
}

func TestSessionTimingEditorPersistsSecondsAndShowsNonBlockingWarnings(t *testing.T) {
	t.Parallel()
	const (
		sessionID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		placementID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	sessionAllocation, blockAllocation, duration := 900, 300, 400
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Timed plan", Revision: 5, AllocationSeconds: &sessionAllocation, Blocks: []session.Block{{ID: blockID, Name: "Warmup", AllocationSeconds: &blockAllocation, Placements: []session.Placement{{ID: placementID, Title: "Quick feet", DurationSeconds: &duration}}}}}}
	handler := newTestHandlerWithSessions(t, planner)

	edit := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit?saved=1", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	shown := httptest.NewRecorder()
	handler.ServeHTTP(shown, edit)
	for _, wanted := range []string{`name="allocation_seconds"`, `value="900"`, `name="block_allocation_seconds"`, `value="300"`, `name="placement_duration_seconds_` + blockID + `"`, `value="400"`, "differs from its activity total", "Saved with timing warnings", "save is still allowed"} {
		if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), wanted) {
			t.Fatalf("timing editor omitted %q: status=%d body=%q", wanted, shown.Code, shown.Body.String())
		}
	}

	cookie := csrfCookie(t, handler)
	values := "title=Timed+plan&date=&group_context=&intent=&allocation_seconds=900&revision=5&block_id=" + blockID + "&block_name=Warmup&block_intent=&block_notes=&block_observation_lens=&block_allocation_seconds=300&placement_id_" + blockID + "=" + placementID + "&placement_notes_" + blockID + "=Keep&placement_duration_seconds_" + blockID + "=400&csrf_token=" + cookie.Value
	request := httptest.NewRequest(http.MethodPost, "/sessions/"+sessionID, strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || planner.input.AllocationSeconds == nil || *planner.input.AllocationSeconds != 900 || planner.input.Blocks[0].AllocationSeconds == nil || *planner.input.Blocks[0].AllocationSeconds != 300 || planner.input.Blocks[0].Placements[0].DurationSeconds == nil || *planner.input.Blocks[0].Placements[0].DurationSeconds != 400 {
		t.Fatalf("timing save response=%d input=%+v", response.Code, planner.input)
	}

	invalid := strings.Replace(values, "allocation_seconds=900", "allocation_seconds=1.5", 1)
	request = httptest.NewRequest(http.MethodPost, "/sessions/"+sessionID, strings.NewReader(invalid))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "whole seconds") || !strings.Contains(response.Body.String(), `value="1.5"`) {
		t.Fatalf("malformed timing response=%d body=%q", response.Code, response.Body.String())
	}
}

func TestSessionEditorSelectsAndChangesPlacementsWithoutLosingEnteredData(t *testing.T) {
	t.Parallel()
	const (
		sessionID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		placementID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		activityID  = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	)
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 6, Blocks: []session.Block{{ID: blockID, Name: "Warmup", Placements: []session.Placement{{ID: placementID, Title: "Old snapshot", LocalNotes: "Watch feet"}}}}}}
	recommended := 480
	library := &fakeActivityLibrary{items: []activity.Summary{{ID: activityID, Title: "Evasion game", Summary: "Find space", Phase: "Warmup", Theme: "Evasion", Tags: []string{"ball", "scan"}, DurationSeconds: &recommended}}}
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"}, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), func() bool { return true }, fakeAuthenticator{}, policy, library, planner, BrowserConfig{PublicOrigin: "https://curu.example"})
	if err != nil {
		t.Fatal(err)
	}
	edit := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	shown := httptest.NewRecorder()
	handler.ServeHTTP(shown, edit)
	for _, wanted := range []string{"Old snapshot", "Watch feet", "Evasion game", "Find an activity", "retaining plan-local notes and duration", "event.submitter", "submitter.formAction",
		`data-picker-action="add" data-picker-target="` + blockID + `"`, `data-picker-action="replace" data-picker-target="` + placementID + `"`, `name="move_placement" value="` + placementID + `"`, `name="remove_placement" value="` + placementID + `"`,
		`id="activity-discovery-form"`, `id="activity-phase-filter" form="activity-discovery-form"`, `id="activity-theme-filter" form="activity-discovery-form"`, `id="activity-tag-filter" form="activity-discovery-form"`,
		`id="activity-min-duration-filter" form="activity-discovery-form"`, `data-activity-phase="Warmup"`, `data-activity-theme="Evasion"`, `data-activity-tags="ball,scan"`, `data-activity-duration="480"`,
		"filter in place without submitting, reloading, marking plan content dirty, or participating in plan validation", "event.target.form===sessionForm", "No current activities match all active discovery criteria", "duration>=minimum"} {
		if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), wanted) {
			t.Fatalf("editor omitted %q: status=%d body=%q", wanted, shown.Code, shown.Body.String())
		}
	}
	cookie := csrfCookie(t, handler)
	values := "title=Unsaved+title&date=&group_context=U14&intent=Scan&revision=6&block_id=" + blockID + "&block_name=Warmup+edited&block_intent=Move&block_notes=Keep&block_observation_lens=Space&placement_id_" + blockID + "=" + placementID + "&placement_notes_" + blockID + "=Unsaved+placement+note&activity_id=" + activityID + "&replace_placement=" + placementID + "&csrf_token=" + cookie.Value
	request := httptest.NewRequest(http.MethodPost, "/sessions/"+sessionID+"/placements", strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sessions/"+sessionID+"/edit?placement=replaced" || planner.action.Kind != session.ReplacePlacementAction || planner.action.ActivityID != activityID || planner.input.Title != "Unsaved title" || planner.input.Blocks[0].Placements[0].LocalNotes != "Unsaved placement note" {
		t.Fatalf("placement action response=%d location=%q planner=%+v", response.Code, response.Header().Get("Location"), planner)
	}
	planner.err = session.ErrConflict
	conflict := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/sessions/"+sessionID+"/placements", strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	handler.ServeHTTP(conflict, request)
	for _, wanted := range []string{"Unsaved title", "Warmup edited", "Unsaved placement note", "no structural action was applied"} {
		if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), wanted) {
			t.Fatalf("conflict omitted %q: status=%d body=%q", wanted, conflict.Code, conflict.Body.String())
		}
	}
}

func TestSessionEditorAddsInitialActivityWithNewBlockAndPreservesRejection(t *testing.T) {
	t.Parallel()
	const (
		sessionID  = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID    = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		activityID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 3, Blocks: []session.Block{{ID: blockID, Name: "Arrival"}}}}
	library := &fakeActivityLibrary{items: []activity.Summary{{ID: activityID, Title: "Passing game"}}}
	handler := newTestHandlerWithSessionsAndLibrary(t, planner, library)

	edit := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	shown := httptest.NewRecorder()
	handler.ServeHTTP(shown, edit)
	for _, wanted := range []string{`data-picker-action="add-new"`, `"add_to_new_block"`, "Create this block with the selected activity"} {
		if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), wanted) {
			t.Fatalf("editor omitted %q: status=%d body=%q", wanted, shown.Code, shown.Body.String())
		}
	}

	cookie := csrfCookie(t, handler)
	values := "title=Entered+plan&date=&group_context=U14&intent=Scan&revision=3" +
		"&block_id=" + blockID + "&block_name=Arrival&block_intent=&block_notes=Saved+note&block_observation_lens=" +
		"&block_id=&block_name=Main+game&block_intent=Decision+making&block_notes=Retain+this&block_observation_lens=Space" +
		"&activity_id=" + activityID + "&add_to_new_block=1&csrf_token=" + cookie.Value
	request := newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/placements", values)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sessions/"+sessionID+"/edit?placement=added" || planner.action.Kind != session.AddBlockPlacementAction || planner.action.NewBlockPosition == nil || *planner.action.NewBlockPosition != 1 || planner.action.ActivityID != activityID || planner.input.Blocks[1].Name != "Main game" {
		t.Fatalf("combined action response=%d location=%q planner=%+v", response.Code, response.Header().Get("Location"), planner)
	}

	planner.placementErr = activity.ErrNotFound
	library.items = nil
	request = newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/placements", values)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{"Main game", "Decision making", "Retain this", "attempted activity", activityID, `name="recovery_action" value="add_block_placement"`, `name="recovery_activity_id" value="` + activityID + `"`, `name="recovery_new_block_position" value="1"`, "Save separate recovery copy", `data-picker-action="add-new"`} {
		if response.Code != http.StatusConflict || !strings.Contains(body, wanted) {
			t.Fatalf("rejection omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
	if strings.Contains(body, `value="`+activityID+`" checked`) {
		t.Fatalf("unavailable activity was unexpectedly returned by the current library: %q", body)
	}

	planner.placementErr = session.ErrConflict
	request = newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/placements", values)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body = response.Body.String()
	for _, wanted := range []string{"Main game", `name="recovery_action" value="add_block_placement"`, `name="recovery_activity_id" value="` + activityID + `"`, `name="recovery_new_block_position" value="1"`} {
		if response.Code != http.StatusConflict || !strings.Contains(body, wanted) {
			t.Fatalf("stale response omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
}

func TestRejectedPlacementActionPreservesPlacedIdentityAndSubmittedFields(t *testing.T) {
	t.Parallel()
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockOne  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		blockTwo  = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		placeOne  = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		placeTwo  = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	)
	durationOne, durationTwo := 90, 120
	planner := &fakeSessionPlanner{
		item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Authoritative plan", Revision: 7, Blocks: []session.Block{
			{ID: blockOne, Name: "Arrival", Placements: []session.Placement{{ID: placeOne, SourceActivityID: "11111111-1111-4111-8111-111111111111", Title: "Shared source", LocalNotes: "First saved note", DurationSeconds: &durationOne}}},
			{ID: blockTwo, Name: "Warmup", Placements: []session.Placement{{ID: placeTwo, SourceActivityID: "11111111-1111-4111-8111-111111111111", Title: "Shared source", LocalNotes: "Second saved note", DurationSeconds: &durationTwo}}},
		}},
		placementErr: session.ValidationErrors{"placement_action": "Choose a placed activity."},
	}
	handler := newTestHandlerWithSessions(t, planner)
	cookie := csrfCookie(t, handler)
	values := "title=Entered+plan&date=&group_context=U14&intent=Keep+width&allocation_seconds=600&revision=7" +
		"&block_id=" + blockOne + "&block_name=Arrival+edited&block_intent=Scan&block_notes=Keep+arrival&block_observation_lens=Space&block_allocation_seconds=180" +
		"&placement_id_" + blockOne + "=" + placeOne + "&placement_title_" + blockOne + "=Shared+source&placement_notes_" + blockOne + "=First+entered+note&placement_duration_seconds_" + blockOne + "=95" +
		"&block_id=" + blockTwo + "&block_name=Warmup+edited&block_intent=Move&block_notes=Keep+warmup&block_observation_lens=Support&block_allocation_seconds=240" +
		"&placement_id_" + blockTwo + "=" + placeTwo + "&placement_title_" + blockTwo + "=Shared+source&placement_notes_" + blockTwo + "=Second+entered+note&placement_duration_seconds_" + blockTwo + "=125" +
		"&placement_action=remove&csrf_token=" + cookie.Value
	request := newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/placements", values)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{"Choose a placed activity.", "No session changes were saved", "Entered plan", "Arrival edited", "Warmup edited", "First entered note", "Second entered note", `value="95"`, `value="125"`} {
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, wanted) {
			t.Fatalf("rejected response omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
	if got := strings.Count(body, `<strong>Shared source</strong>`); got != 2 || strings.Contains(body, `<strong>Placed activity</strong>`) {
		t.Fatalf("rejected response placement identity count=%d body=%q", got, body)
	}
	if planner.item.Revision != 7 || len(planner.item.Blocks[0].Placements) != 1 || len(planner.item.Blocks[1].Placements) != 1 {
		t.Fatalf("authoritative fake changed after rejection: %+v", planner.item)
	}

	freshRequest := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	freshRequest.Header.Set("Authorization", "Bearer owner")
	fresh := httptest.NewRecorder()
	handler.ServeHTTP(fresh, freshRequest)
	if fresh.Code != http.StatusOK || strings.Count(fresh.Body.String(), `<strong>Shared source</strong>`) != 2 || !strings.Contains(fresh.Body.String(), `name="revision" value="7"`) {
		t.Fatalf("fresh authoritative editor changed: status=%d body=%q", fresh.Code, fresh.Body.String())
	}
}

func TestSessionEditorReordersWithBoundaryControlsAndFocusedRedirect(t *testing.T) {
	t.Parallel()
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockOne  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		blockTwo  = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		placeOne  = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		placeTwo  = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	)
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 9, Blocks: []session.Block{
		{ID: blockOne, Name: "Arrival", Placements: []session.Placement{{ID: placeOne, Title: "First"}, {ID: placeTwo, Title: "Second"}}},
		{ID: blockTwo, Name: "Warmup"},
	}}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{"move_block_up", "move_block_down", "move_placement_up", "move_placement_down", "id=\"item-" + placeOne + "\"", "location.hash", "getElementById(location.hash.slice(1))", "focus({preventScroll:true})", "redirectHash", "redirectURL.hash=redirectHash", "submitter.disabled=true", "submitter.disabled=false"} {
		if response.Code != http.StatusOK || !strings.Contains(body, wanted) {
			t.Fatalf("reorder editor omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
	if !strings.Contains(body, `name="move_block_up" value="`+blockOne+`" data-focus-id="`+blockOne+`" disabled`) || !strings.Contains(body, `name="move_block_down" value="`+blockTwo+`" data-focus-id="`+blockTwo+`" disabled`) ||
		!strings.Contains(body, `name="move_placement_up" value="`+placeOne+`" data-focus-id="`+placeOne+`" disabled`) || !strings.Contains(body, `name="move_placement_down" value="`+placeTwo+`" data-focus-id="`+placeTwo+`" disabled`) {
		t.Fatalf("first/last boundary controls were not disabled: %q", body)
	}
	cookie := csrfCookie(t, handler)
	values := "title=Unsaved+title&date=&group_context=U14&intent=Scan&revision=9&block_id=" + blockOne + "&block_name=Arrival&block_intent=&block_notes=Keep&block_observation_lens=&placement_id_" + blockOne + "=" + placeOne + "&placement_notes_" + blockOne + "=First+note&placement_id_" + blockOne + "=" + placeTwo + "&placement_notes_" + blockOne + "=Second+note&block_id=" + blockTwo + "&block_name=Warmup&block_intent=&block_notes=&block_observation_lens=&move_placement_down=" + placeOne + "&csrf_token=" + cookie.Value
	request = httptest.NewRequest(http.MethodPost, "/sessions/"+sessionID+"/placements", strings.NewReader(values))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	wantLocation := "/sessions/" + sessionID + "/edit?placement=reordered#item-" + placeOne
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != wantLocation || planner.action.Kind != session.MovePlacementDownAction || planner.action.PlacementID != placeOne || planner.input.Title != "Unsaved title" || planner.input.Blocks[0].Placements[1].LocalNotes != "Second note" {
		t.Fatalf("reorder response=%d location=%q planner=%+v", response.Code, response.Header().Get("Location"), planner)
	}
}

func TestSessionConflictRecoveryCopySaveAndFailureRetention(t *testing.T) {
	const (
		sessionID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		placementID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	snapshot := session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Original", Revision: 5, Blocks: []session.Block{{ID: blockID, Name: "Warmup", Placements: []session.Placement{{ID: placementID, Title: "Copied snapshot", ContentMarkdown: "Exact instructions"}}}}}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	planner := &fakeSessionPlanner{item: snapshot}
	handler := newTestHandlerWithSessions(t, planner)
	cookie := csrfCookie(t, handler)
	values := "title=Submitted+plan&date=&group_context=U12&intent=Support&revision=5&recovery_snapshot=" + base64.RawURLEncoding.EncodeToString(raw) + "&recovery_action=move&recovery_placement_id=" + placementID + "&recovery_target_block_id=" + blockID + "&block_id=" + blockID + "&block_name=Warmup&block_intent=&block_notes=Entered+notes&block_observation_lens=&placement_id_" + blockID + "=" + placementID + "&placement_notes_" + blockID + "=Local+note&csrf_token=" + cookie.Value
	request := newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/recovery-draft", values)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/session-recovery-drafts/ffffffff-ffff-4fff-8fff-ffffffffffff?saved=1" || planner.operation != "save-session-draft" || planner.input.Title != "Submitted plan" || planner.action.Kind != session.MovePlacementAction {
		t.Fatalf("save response=%d location=%q planner=%+v body=%q", response.Code, response.Header().Get("Location"), planner, response.Body.String())
	}
	planner.err = errors.New("database unavailable")
	request = newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/recovery-draft", values)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, wanted := range []string{"not saved", "Submitted plan", "Entered notes", "Local note", "recovery_snapshot"} {
		if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), wanted) {
			t.Fatalf("failure omitted %q: status=%d body=%q", wanted, response.Code, response.Body.String())
		}
	}
}

func TestLargeValidSessionSnapshotDoesNotEnterOrdinaryMutationRequest(t *testing.T) {
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	placements := make([]session.Placement, 8)
	for i := range placements {
		placements[i] = session.Placement{ID: fmt.Sprintf("dddddddd-dddd-4ddd-8ddd-%012d", i), Title: fmt.Sprintf("Large snapshot %d", i), ContentMarkdown: strings.Repeat("x", 100000)}
	}
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Large valid plan", Revision: 6, Blocks: []session.Block{{ID: blockID, Name: "Warmup", Placements: placements}}}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+sessionID+"/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.Len() <= maxRequestBody || !strings.Contains(response.Body.String(), `id="recovery-snapshot"`) || strings.Contains(response.Body.String(), `id="recovery-snapshot" name="recovery_snapshot"`) {
		t.Fatalf("large editor snapshot transport status=%d size=%d", response.Code, response.Body.Len())
	}

	cookie := csrfCookie(t, handler)
	var values strings.Builder
	values.WriteString("title=Large+valid+plan&date=&group_context=&intent=&revision=6&block_id=" + blockID + "&block_name=Warmup&block_intent=&block_notes=&block_observation_lens=")
	for _, placement := range placements {
		values.WriteString("&placement_id_" + blockID + "=" + placement.ID + "&placement_notes_" + blockID + "=")
	}
	values.WriteString("&csrf_token=" + cookie.Value)
	planner.err = session.ErrConflict
	request = newOwnerMutation(t, cookie, "/sessions/"+sessionID, values.String())
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusConflict || planner.operation != "update" || !strings.Contains(response.Body.String(), "newer revision exists") || !strings.Contains(response.Body.String(), "DOMParser") {
		t.Fatalf("large ordinary mutation did not reach conflict handling: status=%d operation=%q body=%q", response.Code, planner.operation, response.Body.String())
	}
}

func TestOversizeSessionRecoveryCopyFailsWithEditorRetained(t *testing.T) {
	const sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	snapshot := session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Oversize snapshot", Revision: 4, Intent: strings.Repeat("x", (1<<20)+1)}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	planner := &fakeSessionPlanner{item: snapshot}
	handler := newTestHandlerWithSessions(t, planner)
	cookie := csrfCookie(t, handler)
	values := "title=Entered+oversize+plan&date=&group_context=&intent=Retained+intent&revision=4&recovery_snapshot=" + base64.RawURLEncoding.EncodeToString(raw) + "&csrf_token=" + cookie.Value
	request := newOwnerMutation(t, cookie, "/sessions/"+sessionID+"/recovery-draft", values)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, wanted := range []string{"exceeds the 1 MiB limit", "Entered oversize plan", "Retained intent", "recovery_snapshot"} {
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), wanted) {
			t.Fatalf("oversize recovery omitted %q: status=%d body-size=%d", wanted, response.Code, response.Body.Len())
		}
	}
	if planner.operation == "save-session-draft" {
		t.Fatal("oversize recovery reached persistence")
	}
}

func TestSessionRecoveryDetailShowsTimingArchivedTruthAndActionIntent(t *testing.T) {
	const (
		draftID     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		sessionID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		blockID     = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		placementID = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		activityID  = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	)
	sessionAllocation, blockAllocation, placementDuration := 900, 300, 400
	planner := &fakeSessionPlanner{draft: session.RecoveryDraft{ID: draftID, SessionID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", CurrentArchived: true, Action: session.PlacementAction{Kind: session.ReplacePlacementAction, PlacementID: placementID, ActivityID: activityID}, Plan: session.Session{ID: sessionID, Title: "Timed recovery", AllocationSeconds: &sessionAllocation, Blocks: []session.Block{{ID: blockID, Name: "Warmup", AllocationSeconds: &blockAllocation, Placements: []session.Placement{{ID: placementID, Title: "Retained snapshot", DurationSeconds: &placementDuration}}}}}}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/session-recovery-drafts/"+draftID, nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{"Session allocation:</strong> 15 minutes", "Block allocation:</strong> 5 minutes", "Plan duration:</strong> 400 seconds", "Timing warnings", "replacement of Retained snapshot with library activity " + activityID, `href="/sessions/` + sessionID + `/archived"`} {
		if response.Code != http.StatusOK || !strings.Contains(body, wanted) {
			t.Fatalf("recovery detail omitted %q: status=%d body=%q", wanted, response.Code, body)
		}
	}
}

func TestActivityDetailRendersCompleteSafeContent(t *testing.T) {
	t.Parallel()

	duration := 305
	library := &fakeActivityLibrary{item: activity.Activity{
		ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		Title: "Known activity", Summary: "Useful summary", DurationSeconds: &duration,
		ContentMarkdown: "## Setup\nUse **cones**.\n\n<script>private</script>\n\n[unsafe](javascript:alert(1))",
	}}
	handler := newTestHandlerWithLibrary(t, library)
	request := httptest.NewRequest(http.MethodGet, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, wanted := range []string{"Known activity", "Useful summary", "305 seconds", "<h2>Setup</h2>", "<strong>cones</strong>"} {
		if !strings.Contains(body, wanted) {
			t.Errorf("detail omitted %q: %q", wanted, body)
		}
	}
	if strings.Contains(body, "<script>private</script>") || strings.Contains(body, `href="javascript:`) {
		t.Errorf("detail rendered unsafe Markdown: %q", body)
	}
}

func TestActivityArchiveViewRestoreAndStaleAction(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	library := &fakeActivityLibrary{
		items: []activity.Summary{{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Retained activity"}},
		item:  activity.Activity{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Retained activity", Revision: 7},
	}
	handler := newTestHandlerWithLibrary(t, library)

	archivedList := httptest.NewRequest(http.MethodGet, "/activities/archived?q=retained", nil)
	archivedList.Header.Set("Authorization", "Bearer owner")
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, archivedList)
	if listResponse.Code != http.StatusOK || library.operation != "list-archived" || library.search != "retained" || !strings.Contains(listResponse.Body.String(), "/activities/"+id+"/archived") {
		t.Fatalf("archived list response/operation/search = %d/%q/%q; body %q", listResponse.Code, library.operation, library.search, listResponse.Body.String())
	}

	archivedDetail := httptest.NewRequest(http.MethodGet, "/activities/"+id+"/archived", nil)
	archivedDetail.Header.Set("Authorization", "Bearer owner")
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, archivedDetail)
	for _, wanted := range []string{"Retained activity", "hidden from the current library", `action="/activities/` + id + `/restore"`, `name="revision" value="7"`} {
		if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), wanted) {
			t.Fatalf("archived detail omitted %q: status %d body %q", wanted, detailResponse.Code, detailResponse.Body.String())
		}
	}

	cookie := csrfCookie(t, handler)
	archiveRequest := httptest.NewRequest(http.MethodPost, "/activities/"+id+"/archive", strings.NewReader("revision=7&csrf_token="+cookie.Value))
	archiveRequest.Header.Set("Authorization", "Bearer owner")
	archiveRequest.Header.Set("Origin", "https://curu.example")
	archiveRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	archiveRequest.AddCookie(cookie)
	archiveResponse := httptest.NewRecorder()
	handler.ServeHTTP(archiveResponse, archiveRequest)
	if archiveResponse.Code != http.StatusSeeOther || archiveResponse.Header().Get("Location") != "/activities/"+id+"/archived" || library.operation != "archive" || library.revision != 7 {
		t.Fatalf("archive response/operation/revision = %d/%q/%d, location %q", archiveResponse.Code, library.operation, library.revision, archiveResponse.Header().Get("Location"))
	}

	library.archiveErr = activity.ErrConflict
	staleRequest := httptest.NewRequest(http.MethodPost, "/activities/"+id+"/restore", strings.NewReader("revision=7&csrf_token="+cookie.Value))
	staleRequest.Header.Set("Authorization", "Bearer owner")
	staleRequest.Header.Set("Origin", "https://curu.example")
	staleRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	staleRequest.AddCookie(cookie)
	staleResponse := httptest.NewRecorder()
	handler.ServeHTTP(staleResponse, staleRequest)
	if staleResponse.Code != http.StatusConflict || !strings.Contains(staleResponse.Body.String(), "changed") {
		t.Fatalf("stale restore response = %d, body %q", staleResponse.Code, staleResponse.Body.String())
	}

	library.archiveErr = nil
	restoreRequest := httptest.NewRequest(http.MethodPost, "/activities/"+id+"/restore", strings.NewReader("revision=8&csrf_token="+cookie.Value))
	restoreRequest.Header.Set("Authorization", "Bearer owner")
	restoreRequest.Header.Set("Origin", "https://curu.example")
	restoreRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	restoreRequest.AddCookie(cookie)
	restoreResponse := httptest.NewRecorder()
	handler.ServeHTTP(restoreResponse, restoreRequest)
	if restoreResponse.Code != http.StatusSeeOther || restoreResponse.Header().Get("Location") != "/activities/"+id || library.operation != "restore" || library.revision != 8 {
		t.Fatalf("restore response/operation/revision = %d/%q/%d, location %q", restoreResponse.Code, library.operation, library.revision, restoreResponse.Header().Get("Location"))
	}
}

func TestActivityRoutesDoNotReachLibraryForDeniedIdentity(t *testing.T) {
	t.Parallel()

	library := &fakeActivityLibrary{}
	handler := newTestHandlerWithLibrary(t, library)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/activities"},
		{http.MethodGet, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"},
		{http.MethodGet, "/activities/archived"},
		{http.MethodGet, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/archived"},
		{http.MethodPost, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/archive"},
		{http.MethodPost, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/restore"},
	}
	for _, test := range requests {
		request := httptest.NewRequest(test.method, test.path, nil)
		request.Header.Set("Authorization", "Bearer stranger")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s %s status = %d, want 403", test.method, test.path, response.Code)
		}
	}
	if library.calls != 0 {
		t.Fatalf("denied requests reached library %d times", library.calls)
	}
}

func TestProductLikeMethodsAreUnavailable(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	handler := newTestHandler(t, ready.Load)
	cookie := csrfCookie(t, handler)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/templates", strings.NewReader("private=data"))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("X-CSRF-Token", cookie.Value)
	request.AddCookie(cookie)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}

func TestActivityCreateExplicitSaveAndEditReopen(t *testing.T) {
	t.Parallel()
	library := &fakeActivityLibrary{persist: true, item: activity.Activity{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Renamed", Revision: 1}}
	handler := newTestHandlerWithLibrary(t, library)
	cookie := csrfCookie(t, handler)
	form := "csrf_token=" + cookie.Value + "&title=Renamed&summary=Useful&duration_seconds=95&phase=Warmup&theme=Passing&tags=ball%2C+handling&content_markdown=%23%23+Setup%0A%0A%23%23+Progression+1%0A%0AAdd+pressure"
	request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader(form))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb" {
		t.Fatalf("create response = %d, location %q, body %q", response.Code, response.Header().Get("Location"), response.Body.String())
	}
	if library.input.Title != "Renamed" || library.input.DurationSeconds == nil || *library.input.DurationSeconds != 95 || len(library.input.Tags) != 2 {
		t.Fatalf("create input = %+v", library.input)
	}

	reopen := httptest.NewRequest(http.MethodGet, response.Header().Get("Location"), nil)
	reopen.Header.Set("Authorization", "Bearer owner")
	reopened := httptest.NewRecorder()
	handler.ServeHTTP(reopened, reopen)
	for _, wanted := range []string{`<h1>Renamed</h1>`, "Useful", "Setup", `href="/activities">Activities</a>`} {
		if !strings.Contains(reopened.Body.String(), wanted) {
			t.Errorf("saved activity detail omitted %q: %q", wanted, reopened.Body.String())
		}
	}
}

func TestSessionCreateRedirectsToSavedDetail(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	planner := &fakeSessionPlanner{item: session.Session{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "New plan", Revision: 1}}
	handler := newTestHandlerWithSessions(t, planner)
	cookie := csrfCookie(t, handler)
	form := "csrf_token=" + cookie.Value + "&title=New+plan&intent=Keep+the+group+moving"
	request := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(form))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sessions/"+id {
		t.Fatalf("create response = %d, location %q, body %q", response.Code, response.Header().Get("Location"), response.Body.String())
	}

	detail := httptest.NewRequest(http.MethodGet, response.Header().Get("Location"), nil)
	detail.Header.Set("Authorization", "Bearer owner")
	detailResponse := httptest.NewRecorder()
	handler.ServeHTTP(detailResponse, detail)
	for _, wanted := range []string{"New plan", "Keep the group moving", `href="/sessions">Sessions</a>`} {
		if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), wanted) {
			t.Errorf("saved session detail omitted %q: status=%d body=%q", wanted, detailResponse.Code, detailResponse.Body.String())
		}
	}
}

func TestNewActivityDoesNotAdvertiseSavedDetail(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, func() bool { return true })
	request := httptest.NewRequest(http.MethodGet, "/activities/new", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK || strings.Contains(body, "View saved activity") || !strings.Contains(body, `href="/activities">Activities</a>`) || !strings.Contains(body, "beforeunload") {
		t.Fatalf("new activity navigation = %d %q", response.Code, body)
	}
}

func TestNewActivityOffersSuggestedCoachingStructure(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, func() bool { return true })
	request := httptest.NewRequest(http.MethodGet, "/activities/new", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("new activity status = %d", response.Code)
	}
	for _, wanted := range []string{
		"coaching-guidance", "Insert suggested structure", "Objective states the outcome",
		"Setup covers players", "Game Play explains actions and rules", "Performance Factors records cues",
		"Progressions lists optional changes", `type="button" id="insert-suggested-structure"`,
		`var suggestedStructure = "## Objective\n\n## Setup\n\n## Game Play\n\n## Performance Factors\n\n## Progressions"`,
		"structureButton.disabled = coachingContent.value.trim() !== \"\"", "coachingContent.value = suggestedStructure",
	} {
		if !strings.Contains(body, wanted) {
			t.Errorf("new activity form omitted suggested structure behavior %q", wanted)
		}
	}

	edit := httptest.NewRequest(http.MethodGet, "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb/edit", nil)
	edit.Header.Set("Authorization", "Bearer owner")
	editResponse := httptest.NewRecorder()
	handler.ServeHTTP(editResponse, edit)
	if strings.Contains(editResponse.Body.String(), "Insert suggested structure") {
		t.Fatal("existing activity editor unexpectedly offered new-activity structure insertion")
	}
}

func TestSessionEditorLinksToSavedDetailAndWarnsBeforeNavigation(t *testing.T) {
	t.Parallel()
	const id = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	planner := &fakeSessionPlanner{item: session.Session{ID: id, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 2}}
	handler := newTestHandlerWithSessions(t, planner)
	request := httptest.NewRequest(http.MethodGet, "/sessions/"+id+"/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body := response.Body.String()
	for _, wanted := range []string{`href="/sessions/` + id + `">View saved session</a>`, `href="/activities">Activities</a>`, "beforeunload", "Unsaved changes."} {
		if !strings.Contains(body, wanted) {
			t.Errorf("session editor omitted %q: %q", wanted, body)
		}
	}
}

func TestDurationFieldsRoundTripAndValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                 string
		hours, minutes, secs string
		want                 *int
		wantErr              bool
	}{
		{name: "blank"},
		{name: "zero", hours: "0", minutes: "0", want: intPointer(0)},
		{name: "fifteen minutes", hours: "0", minutes: "15", want: intPointer(900)},
		{name: "hour and minutes", hours: "1", minutes: "2", want: intPointer(3720)},
		{name: "second precision", hours: "0", minutes: "15", secs: "5", want: intPointer(905)},
		{name: "maximum", hours: "24", minutes: "0", want: intPointer(86400)},
		{name: "minute out of range", hours: "0", minutes: "60", wantErr: true},
		{name: "seconds out of range", hours: "0", minutes: "0", secs: "60", wantErr: true},
		{name: "maximum exceeded", hours: "24", minutes: "1", wantErr: true},
		{name: "not a number", hours: "hours", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseDurationFields(test.hours, test.minutes, test.secs)
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, want error %t", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if !sameOptionalInt(got, test.want) {
				t.Fatalf("duration = %v, want %v", got, test.want)
			}
			if got != nil {
				hours, minutes, seconds := durationFormParts(got)
				if reparsed, parseErr := parseDurationFields(hours, minutes, seconds); parseErr != nil || !sameOptionalInt(reparsed, got) {
					t.Fatalf("form parts %q:%q:%q did not round-trip: %v, %v", hours, minutes, seconds, reparsed, parseErr)
				}
			}
		})
	}
}

func TestLegacyProgressionDurationTotalConvertsToDurationFields(t *testing.T) {
	t.Parallel()
	library := &fakeActivityLibrary{item: activity.Activity{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Revision: 1}}
	handler := newTestHandlerWithLibrary(t, library)
	cookie := csrfCookie(t, handler)
	form := "csrf_token=" + cookie.Value + "&title=Legacy&content_markdown=Content&duration_seconds="
	request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader(form))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || library.input.DurationSeconds != nil {
		t.Fatalf("legacy duration response=%d input=%+v", response.Code, library.input)
	}
}

func intPointer(value int) *int { return &value }

func sameOptionalInt(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func TestActivityFormUsesPreservationAwareSavePath(t *testing.T) {
	t.Parallel()

	library := &fakeActivityLibrary{}
	handler := newTestHandlerWithLibrary(t, library)
	pageRequest := httptest.NewRequest(http.MethodGet, "/activities/new", nil)
	pageRequest.Header.Set("Authorization", "Bearer owner")
	pageResponse := httptest.NewRecorder()
	handler.ServeHTTP(pageResponse, pageRequest)
	if pageResponse.Code != http.StatusOK {
		t.Fatalf("activity form status = %d", pageResponse.Code)
	}
	body := pageResponse.Body.String()
	for _, wanted := range []string{
		`data-preserve-on-rejection="true"`, `addEventListener("submit"`, "event.preventDefault()",
		`hasAttribute("formaction")`,
		`"Content-Type": "application/x-www-form-urlencoded"`, `"HX-Request": "true"`,
		`"X-CSRF-Token"`, `response.status === 401`, `response.status === 403`,
		`CustomEvent("curu:authentication-required")`, `CustomEvent("curu:save-rejected")`,
		"Your unsaved changes remain", "Sign in again through the application gateway in a new tab", "Open a fresh editor in a new tab",
	} {
		if !strings.Contains(body, wanted) {
			t.Errorf("activity form omitted preservation mechanism %q", wanted)
		}
	}

	form := "title=Entered+title&content_markdown=Unsaved+content&progression_title=Harder&progression_content_markdown=Unsaved+progression&progression_duration_seconds="
	expired := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader(form))
	expired.Header.Set("Authorization", "Bearer expired")
	expired.Header.Set("Origin", "https://curu.example")
	expired.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	expired.Header.Set("HX-Request", "true")
	expiredResponse := httptest.NewRecorder()
	handler.ServeHTTP(expiredResponse, expired)
	if expiredResponse.Code != http.StatusUnauthorized || expiredResponse.Header().Get("HX-Reswap") != "none" || expiredResponse.Header().Get("HX-Trigger") != htmxAuthEventName {
		t.Fatalf("expired save response = %d, reswap %q, trigger %q", expiredResponse.Code, expiredResponse.Header().Get("HX-Reswap"), expiredResponse.Header().Get("HX-Trigger"))
	}
	if strings.Contains(expiredResponse.Body.String(), "Entered title") || library.calls != 0 {
		t.Fatalf("expired save exposed input or reached library: body %q, calls %d", expiredResponse.Body.String(), library.calls)
	}

	validCookie := csrfCookie(t, handler)
	for _, test := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{name: "missing cookie"},
		{name: "replaced cookie", cookie: validCookie},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader(form))
			request.Header.Set("Authorization", "Bearer owner")
			request.Header.Set("Origin", "https://curu.example")
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.Header.Set("HX-Request", "true")
			request.Header.Set("X-CSRF-Token", mustCSRFToken(t))
			if test.cookie != nil {
				request.AddCookie(test.cookie)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden || response.Header().Get("HX-Reswap") != "none" || response.Header().Get("HX-Trigger") != htmxRejectedEventName {
				t.Fatalf("CSRF rejection = %d, reswap %q, trigger %q", response.Code, response.Header().Get("HX-Reswap"), response.Header().Get("HX-Trigger"))
			}
			if strings.Contains(response.Body.String(), "Unsaved content") {
				t.Errorf("CSRF rejection exposed submitted content: %q", response.Body.String())
			}
		})
	}
}

func TestActivityMutationRejectsUnsupportedMediaTypesWithHeaderCSRF(t *testing.T) {
	t.Parallel()

	for _, contentType := range []string{"application/json", "multipart/form-data; boundary=curu-test"} {
		t.Run(contentType, func(t *testing.T) {
			library := &fakeActivityLibrary{}
			handler := newTestHandlerWithLibrary(t, library)
			cookie := csrfCookie(t, handler)
			request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader(`{"title":"unsupported"}`))
			request.Header.Set("Authorization", "Bearer owner")
			request.Header.Set("Origin", "https://curu.example")
			request.Header.Set("Content-Type", contentType)
			request.Header.Set("X-CSRF-Token", cookie.Value)
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("content type %q status = %d, want 415; body %q", contentType, response.Code, response.Body.String())
			}
			if library.calls != 0 {
				t.Fatalf("unsupported content type reached library %d times", library.calls)
			}
		})
	}
}

func TestActivityValidationAndConflictPreserveSubmittedValues(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name        string
		create      bool
		err         error
		status      int
		path, extra string
	}{
		{name: "validation", create: true, err: activity.ValidationErrors{"title": "required"}, status: http.StatusUnprocessableEntity, path: "/activities"},
		{name: "stale update", err: activity.ErrConflict, status: http.StatusConflict, path: "/activities/bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", extra: "&revision=3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			library := &fakeActivityLibrary{item: activity.Activity{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
			if test.create {
				library.createErr = test.err
			} else {
				library.updateErr = test.err
			}
			handler := newTestHandlerWithLibrary(t, library)
			cookie := csrfCookie(t, handler)
			form := "csrf_token=" + cookie.Value + "&title=Submitted&summary=%3Cscript%3Eprivate%3C%2Fscript%3E&duration_seconds=&content_markdown=My+unsaved+notes" + test.extra
			request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(form))
			request.Header.Set("Authorization", "Bearer owner")
			request.Header.Set("Origin", "https://curu.example")
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body %q", response.Code, test.status, response.Body.String())
			}
			body := response.Body.String()
			for _, wanted := range []string{"Submitted", "My unsaved notes", "&lt;script&gt;private&lt;/script&gt;"} {
				if !strings.Contains(body, wanted) {
					t.Errorf("preserved editor omitted %q: %q", wanted, body)
				}
			}
			if strings.Contains(body, "<script>private</script>") {
				t.Errorf("preserved editor rendered unsafe input: %q", body)
			}
		})
	}
}

func TestActivityConflictRecoveryDraftSaveReopenAndDiscard(t *testing.T) {
	t.Parallel()
	activityID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	draftID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	library := &fakeActivityLibrary{
		updateErr: activity.ErrConflict,
		draft: activity.RecoveryDraft{ID: draftID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", ActivityID: activityID, BaseRevision: 3,
			Input: activity.Input{Title: "Submitted", Summary: "Private summary", ContentMarkdown: "Exact unsaved notes"}},
	}
	handler := newTestHandlerWithLibrary(t, library)
	cookie := csrfCookie(t, handler)
	form := "csrf_token=" + cookie.Value + "&title=Submitted&summary=Private+summary&duration_seconds=&content_markdown=Exact+unsaved+notes&revision=3&progression_title=Harder&progression_content_markdown=Recovered+progression&progression_duration_seconds="

	conflict := newOwnerMutation(t, cookie, "/activities/"+activityID, form)
	conflictResponse := httptest.NewRecorder()
	handler.ServeHTTP(conflictResponse, conflict)
	if conflictResponse.Code != http.StatusConflict || !strings.Contains(conflictResponse.Body.String(), "Save separate recovery draft") || !strings.Contains(conflictResponse.Body.String(), "/activities/"+activityID+"/recovery-draft") {
		t.Fatalf("conflict response = %d, body %q", conflictResponse.Code, conflictResponse.Body.String())
	}

	save := newOwnerMutation(t, cookie, "/activities/"+activityID+"/recovery-draft", form)
	saveResponse := httptest.NewRecorder()
	handler.ServeHTTP(saveResponse, save)
	if saveResponse.Code != http.StatusSeeOther || saveResponse.Header().Get("Location") != "/recovery-drafts/"+draftID+"?saved=1" {
		t.Fatalf("draft save response = %d, location %q, body %q", saveResponse.Code, saveResponse.Header().Get("Location"), saveResponse.Body.String())
	}
	if library.operation != "save-draft" || library.id != activityID || library.revision != 3 || library.input.ContentMarkdown != "Exact unsaved notes" {
		t.Fatalf("saved draft call = %q/%q/%d/%+v", library.operation, library.id, library.revision, library.input)
	}

	reopen := httptest.NewRequest(http.MethodGet, saveResponse.Header().Get("Location"), nil)
	reopen.Header.Set("Authorization", "Bearer owner")
	reopenResponse := httptest.NewRecorder()
	handler.ServeHTTP(reopenResponse, reopen)
	for _, wanted := range []string{"Recovery draft saved", "current activity was not changed", "Submitted", "Exact unsaved notes", "Discard recovery draft"} {
		if !strings.Contains(reopenResponse.Body.String(), wanted) {
			t.Errorf("reopened draft omitted %q: %q", wanted, reopenResponse.Body.String())
		}
	}

	discard := newOwnerMutation(t, cookie, "/recovery-drafts/"+draftID+"/discard", "csrf_token="+cookie.Value)
	discardResponse := httptest.NewRecorder()
	handler.ServeHTTP(discardResponse, discard)
	if discardResponse.Code != http.StatusSeeOther || discardResponse.Header().Get("Location") != "/recovery-drafts" || library.operation != "discard-draft" || library.id != draftID {
		t.Fatalf("discard response/call = %d/%q/%q/%q", discardResponse.Code, discardResponse.Header().Get("Location"), library.operation, library.id)
	}
}

func TestActivityRecoveryDraftFailureRetainsOpenSubmission(t *testing.T) {
	t.Parallel()
	activityID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	library := &fakeActivityLibrary{draftErr: errors.New("database unavailable")}
	handler := newTestHandlerWithLibrary(t, library)
	cookie := csrfCookie(t, handler)
	form := "csrf_token=" + cookie.Value + "&title=Still+open&summary=&duration_seconds=&content_markdown=Do+not+lose+this&revision=3"
	request := newOwnerMutation(t, cookie, "/activities/"+activityID+"/recovery-draft", form)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("draft failure status = %d, body %q", response.Code, response.Body.String())
	}
	for _, wanted := range []string{"not saved", "Still open", "Do not lose this", "retry deliberately"} {
		if !strings.Contains(response.Body.String(), wanted) {
			t.Errorf("draft failure omitted %q: %q", wanted, response.Body.String())
		}
	}
}

func newOwnerMutation(t *testing.T, cookie *http.Cookie, path, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	return request
}

func TestBrowserProtectionRejectsCrossOriginAndInvalidCSRF(t *testing.T) {
	t.Parallel()

	handler := newTestHandler(t, func() bool { return true })
	cookie := csrfCookie(t, handler)
	for _, test := range []struct {
		name, origin, token, fetchSite string
		status                         int
	}{
		{name: "missing origin", token: cookie.Value, status: http.StatusForbidden},
		{name: "cross origin", origin: "https://attacker.example", token: cookie.Value, status: http.StatusForbidden},
		{name: "cross-site fetch", origin: "https://curu.example", token: cookie.Value, fetchSite: "cross-site", status: http.StatusForbidden},
		{name: "missing token", origin: "https://curu.example", status: http.StatusUnsupportedMediaType},
		{name: "wrong token", origin: "https://curu.example", token: mustCSRFToken(t), status: http.StatusForbidden},
	} {
		test := test
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader("title=entered"))
			request.Header.Set("Authorization", "Bearer owner")
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.token != "" {
				request.Header.Set("X-CSRF-Token", test.token)
			}
			if test.fetchSite != "" {
				request.Header.Set("Sec-Fetch-Site", test.fetchSite)
			}
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Errorf("status = %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestSafePageReusesValidCSRFTokenAndConfiguresHTMX(t *testing.T) {
	t.Parallel()

	handler := newTestHandler(t, func() bool { return true })
	cookie := csrfCookie(t, handler)
	request := httptest.NewRequest(http.MethodGet, "/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if setCookies := response.Result().Cookies(); len(setCookies) != 0 {
		t.Errorf("valid CSRF cookie was rotated: %+v", setCookies)
	}
	body := response.Body.String()
	if !strings.Contains(body, `name="curu-csrf-token" content="`+cookie.Value+`"`) || !strings.Contains(body, `headers["X-CSRF-Token"]`) {
		t.Errorf("safe page does not configure HTMX CSRF: %q", body)
	}
}

func TestFormMutationIsBoundedAndPreservesValidationInput(t *testing.T) {
	t.Parallel()

	handler := newValidationFixtureHandler(t)
	cookie := csrfCookie(t, handler)
	value := `<script>alert("private")</script>`
	body := "csrf_token=" + cookie.Value + "&title=" + value
	request := httptest.NewRequest(http.MethodPost, "/edit", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer owner")
	request.Header.Set("Origin", "https://curu.example")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body = %q", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "<script>") || !strings.Contains(response.Body.String(), template.HTMLEscapeString(value)) {
		t.Errorf("validation response did not safely preserve input: %q", response.Body.String())
	}

	oversized := httptest.NewRequest(http.MethodPost, "/edit", strings.NewReader(strings.Repeat("x", maxRequestBody+1)))
	oversized.Header.Set("Authorization", "Bearer owner")
	oversized.Header.Set("Origin", "https://curu.example")
	oversized.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	oversized.AddCookie(cookie)
	tooLarge := httptest.NewRecorder()
	handler.ServeHTTP(tooLarge, oversized)
	if tooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized status = %d, want 413", tooLarge.Code)
	}
}

func TestSafeRequestBodyIsBounded(t *testing.T) {
	t.Parallel()

	handler := newBodyReadingFixtureHandler(t)
	for _, test := range []struct {
		name   string
		size   int
		status int
	}{
		{name: "at limit", size: maxRequestBody, status: http.StatusNoContent},
		{name: "over limit", size: maxRequestBody + 1, status: http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/read-body", strings.NewReader(strings.Repeat("x", test.size)))
			request.Header.Set("Authorization", "Bearer owner")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Errorf("safe request status = %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestHTMXAuthenticationFailurePreservesEditorDOM(t *testing.T) {
	t.Parallel()

	handler := newTestHandler(t, func() bool { return true })
	request := httptest.NewRequest(http.MethodPost, "/activities", strings.NewReader("title=unsaved private value"))
	request.Header.Set("Authorization", "Bearer expired")
	request.Header.Set("HX-Request", "true")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("response = %d, challenge %q", response.Code, response.Header().Get("WWW-Authenticate"))
	}
	if response.Header().Get("HX-Reswap") != "none" || response.Header().Get("HX-Trigger") != htmxAuthEventName {
		t.Errorf("HTMX preservation headers = reswap %q, trigger %q", response.Header().Get("HX-Reswap"), response.Header().Get("HX-Trigger"))
	}
	if strings.Contains(response.Body.String(), "unsaved private value") {
		t.Errorf("response exposes submitted value: %q", response.Body.String())
	}
}

func TestTrustedProxyAddressRequiresConfiguredImmediatePeer(t *testing.T) {
	t.Parallel()

	fixture := newClientAddressFixtureHandler(t)
	for _, test := range []struct {
		name, remote, forwarded, want string
	}{
		{name: "trusted peer", remote: "10.0.0.4:1234", forwarded: "203.0.113.7", want: "203.0.113.7"},
		{name: "untrusted peer", remote: "192.0.2.4:1234", forwarded: "203.0.113.7", want: "192.0.2.4"},
		{name: "appended chain ignored", remote: "10.0.0.4:1234", forwarded: "203.0.113.7, 192.0.2.8", want: "10.0.0.4"},
	} {
		request := httptest.NewRequest(http.MethodGet, "/address", nil)
		request.RemoteAddr = test.remote
		request.Header.Set("Authorization", "Bearer owner")
		request.Header.Set("X-Forwarded-For", test.forwarded)
		response := httptest.NewRecorder()
		fixture.ServeHTTP(response, request)
		if strings.TrimSpace(response.Body.String()) != test.want {
			t.Errorf("%s address = %q, want %q", test.name, response.Body.String(), test.want)
		}
	}
}

func TestPrivateRoutesDistinguishAuthenticationAndAuthorization(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	handler := newTestHandler(t, ready.Load)
	tests := []struct {
		name      string
		token     string
		status    int
		challenge string
	}{
		{name: "missing", status: http.StatusUnauthorized, challenge: "Bearer"},
		{name: "invalid", token: "invalid", status: http.StatusUnauthorized, challenge: "Bearer"},
		{name: "dependency unavailable", token: "outage", status: http.StatusServiceUnavailable},
		{name: "authenticated stranger", token: "stranger", status: http.StatusForbidden},
		{name: "owner", token: "owner", status: http.StatusNotFound},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/activities/guessed", nil)
			if test.token != "" {
				request.Header.Set("Authorization", "Bearer "+test.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if got := response.Header().Get("WWW-Authenticate"); got != test.challenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, test.challenge)
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q", response.Header().Get("Cache-Control"))
			}
			if test.token != "" && strings.Contains(response.Body.String(), test.token) {
				t.Errorf("response exposes credential: %q", response.Body.String())
			}
		})
	}
}

func TestEveryNonHealthRouteUsesOwnerBoundary(t *testing.T) {
	t.Parallel()

	var ready atomic.Bool
	handler := newTestHandler(t, ready.Load)
	for _, test := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/activities/guessed"},
		{http.MethodPost, "/activities"},
		{http.MethodPatch, "/activities/guessed"},
		{http.MethodPost, "/activities/guessed/archive"},
		{http.MethodGet, "/recovery-drafts/guessed"},
		{http.MethodPost, "/sessions/guessed/duplicate"},
		{http.MethodPost, "/sessions/guessed/archived/duplicate"},
		{http.MethodGet, "/htmx/activities"},
	} {
		request := httptest.NewRequest(test.method, test.path, nil)
		request.Header.Set("HX-Request", "true")
		request.Header.Set("Authorization", "Bearer stranger")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s %s status = %d, want 403", test.method, test.path, response.Code)
		}
	}
}

func TestSecurityFailureLogsContainOnlyReasonAndCorrelation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		token  string
		reason string
	}{
		{name: "unauthenticated", token: "private-token", reason: "authentication_failed"},
		{name: "unauthorized", token: "stranger", reason: "authorization_denied"},
		{name: "authentication unavailable", token: "outage", reason: "authentication_unavailable"},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			handler := newTestHandlerWithLogger(t, func() bool { return false }, slog.New(slog.NewJSONHandler(&logs, nil)))
			request := httptest.NewRequest(http.MethodPost, "/activities/secret-object?private=query", strings.NewReader("private=form"))
			request.Header.Set("Authorization", "Bearer "+test.token)
			request.Header.Set("Cookie", "private=cookie")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			decoder := json.NewDecoder(&logs)
			var record map[string]any
			if err := decoder.Decode(&record); err != nil {
				t.Fatalf("decode security log: %v; log = %q", err, logs.String())
			}
			if decoder.More() {
				t.Fatalf("unexpected additional log record: %q", logs.String())
			}
			if record["msg"] != "security failure" || record["reason"] != test.reason {
				t.Errorf("security log = %#v", record)
			}
			requestID, ok := record["request_id"].(string)
			if !ok || requestID == "" || len(requestID) > 64 {
				t.Errorf("request_id = %#v", record["request_id"])
			}
			for _, forbidden := range []string{"method", "path", "status", "duration_ms", "issuer", "subject", "token", "cookie", "form"} {
				if _, present := record[forbidden]; present {
					t.Errorf("security log contains %q: %#v", forbidden, record)
				}
			}
			for _, private := range []string{test.token, "secret-object", "private=query", "private=form", "private=cookie"} {
				if strings.Contains(logs.String(), private) {
					t.Errorf("security log exposes private value %q: %q", private, logs.String())
				}
			}
			var extra map[string]any
			if err := decoder.Decode(&extra); err != io.EOF {
				t.Errorf("second log decode error = %v; record = %#v", err, extra)
			}
		})
	}
}

type fakeAuthenticator struct{}

func (fakeAuthenticator) AuthenticateRequest(_ context.Context, values []string) (auth.Principal, error) {
	if len(values) != 1 {
		return auth.Principal{}, auth.ErrInvalidCredentials
	}
	switch values[0] {
	case "Bearer owner":
		return auth.Principal{Issuer: "https://issuer.example/tenant", Subject: "coach-123"}, nil
	case "Bearer stranger":
		return auth.Principal{Issuer: "https://issuer.example/tenant", Subject: "someone-else"}, nil
	case "Bearer outage":
		return auth.Principal{}, auth.ErrKeyService
	default:
		return auth.Principal{}, auth.ErrInvalidCredentials
	}
}

type fakeActivityLibrary struct {
	items                []activity.Summary
	item                 activity.Activity
	err                  error
	principal            authorization.Principal
	search               string
	query                activity.Query
	id                   string
	calls                int
	input                activity.Input
	revision             int64
	operation            string
	createErr, updateErr error
	archiveErr           error
	drafts               []activity.RecoveryDraftSummary
	draft                activity.RecoveryDraft
	draftErr             error
	persist              bool
	conflictRevision     int64
	honorQueryBounds     bool
}

func (l *fakeActivityLibrary) ListRecoveryDrafts(_ context.Context, principal authorization.Principal) ([]activity.RecoveryDraftSummary, error) {
	l.calls++
	l.operation, l.principal = "list-drafts", principal
	return l.drafts, l.draftErr
}

func (l *fakeActivityLibrary) RecoveryDraft(_ context.Context, principal authorization.Principal, id string) (activity.RecoveryDraft, error) {
	l.calls++
	l.operation, l.principal, l.id = "find-draft", principal, id
	return l.draft, l.draftErr
}

func (l *fakeActivityLibrary) SaveRecoveryDraft(_ context.Context, principal authorization.Principal, id string, revision int64, input activity.Input) (activity.RecoveryDraft, error) {
	l.calls++
	l.operation, l.principal, l.id, l.revision, l.input = "save-draft", principal, id, revision, input
	if l.persist && l.draftErr == nil {
		l.draft = activity.RecoveryDraft{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", OwnerID: principal.OwnerID, ActivityID: id, BaseRevision: revision, Input: input}
	}
	return l.draft, l.draftErr
}

func (l *fakeActivityLibrary) DiscardRecoveryDraft(_ context.Context, principal authorization.Principal, id string) error {
	l.calls++
	l.operation, l.principal, l.id = "discard-draft", principal, id
	return l.draftErr
}

func (l *fakeActivityLibrary) Create(_ context.Context, principal authorization.Principal, input activity.Input) (activity.Activity, error) {
	l.calls++
	l.operation, l.principal, l.input = "create", principal, input
	if l.createErr != nil {
		return activity.Activity{}, l.createErr
	}
	if l.persist {
		if strings.TrimSpace(input.Title) == "" {
			return activity.Activity{}, activity.ErrInvalidInput
		}
		l.item = persistedActivity("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", principal.OwnerID, 1, input)
	}
	return l.item, nil
}

func (l *fakeActivityLibrary) Update(_ context.Context, principal authorization.Principal, id string, revision int64, input activity.Input) (activity.Activity, error) {
	l.calls++
	l.operation, l.principal, l.id, l.revision, l.input = "update", principal, id, revision, input
	if l.updateErr != nil {
		return activity.Activity{}, l.updateErr
	}
	if l.persist {
		if strings.TrimSpace(input.Title) == "" {
			return activity.Activity{}, activity.ErrInvalidInput
		}
		if revision == l.conflictRevision || l.item.ID != id || l.item.Revision != revision {
			return activity.Activity{}, activity.ErrConflict
		}
		l.item = persistedActivity(id, principal.OwnerID, revision+1, input)
	}
	return l.item, nil
}

func persistedActivity(id, ownerID string, revision int64, input activity.Input) activity.Activity {
	item := activity.Activity{
		ID: id, OwnerID: ownerID, Revision: revision, Title: input.Title, Summary: input.Summary,
		ContentMarkdown: input.ContentMarkdown, DurationSeconds: input.DurationSeconds,
		Phase: input.Phase, Theme: input.Theme, Tags: append([]string(nil), input.Tags...),
	}
	return item
}

func (l *fakeActivityLibrary) List(_ context.Context, principal authorization.Principal, query activity.Query) ([]activity.Summary, error) {
	l.calls++
	l.operation = "list-current"
	l.principal, l.search, l.query = principal, query.Search, query
	if l.err != nil || !l.honorQueryBounds {
		return l.items, l.err
	}
	filtered := make([]activity.Summary, 0, len(l.items))
	for _, item := range l.items {
		if query.Search != "" && !strings.Contains(strings.ToLower(item.Title+" "+item.Summary), strings.ToLower(query.Search)) {
			continue
		}
		filtered = append(filtered, item)
	}
	start := query.Offset
	if start > len(filtered) {
		start = len(filtered)
	}
	end := len(filtered)
	if query.Limit > 0 && start+query.Limit < end {
		end = start + query.Limit
	}
	return filtered[start:end], nil
}

func (l *fakeActivityLibrary) ListArchived(_ context.Context, principal authorization.Principal, query activity.Query) ([]activity.Summary, error) {
	l.calls++
	l.operation, l.principal, l.search, l.query = "list-archived", principal, query.Search, query
	return l.items, l.err
}

func (l *fakeActivityLibrary) Detail(_ context.Context, principal authorization.Principal, id string) (activity.Activity, error) {
	l.calls++
	l.operation = "detail-current"
	l.principal, l.id = principal, id
	if l.err != nil {
		return activity.Activity{}, l.err
	}
	if l.item.ID == "" {
		return activity.Activity{}, activity.ErrNotFound
	}
	return l.item, nil
}

func (l *fakeActivityLibrary) ArchivedDetail(_ context.Context, principal authorization.Principal, id string) (activity.Activity, error) {
	l.calls++
	l.operation, l.principal, l.id = "detail-archived", principal, id
	if l.err != nil {
		return activity.Activity{}, l.err
	}
	if l.item.ID == "" {
		return activity.Activity{}, activity.ErrNotFound
	}
	return l.item, nil
}

func (l *fakeActivityLibrary) Archive(_ context.Context, principal authorization.Principal, id string, revision int64) (activity.Activity, error) {
	l.calls++
	l.operation, l.principal, l.id, l.revision = "archive", principal, id, revision
	if l.archiveErr != nil {
		return activity.Activity{}, l.archiveErr
	}
	return l.item, nil
}

func (l *fakeActivityLibrary) Restore(_ context.Context, principal authorization.Principal, id string, revision int64) (activity.Activity, error) {
	l.calls++
	l.operation, l.principal, l.id, l.revision = "restore", principal, id, revision
	if l.archiveErr != nil {
		return activity.Activity{}, l.archiveErr
	}
	return l.item, nil
}

type fakeSessionPlanner struct {
	items           []session.Summary
	item            session.Session
	draft           session.RecoveryDraft
	err             error
	updateErr       error
	archiveErr      error
	operation, id   string
	principal       authorization.Principal
	revision        int64
	archived        bool
	input           session.Input
	action          session.PlacementAction
	placementErr    error
	persistCombined bool
	savedSnapshot   session.Session
}

func (p *fakeSessionPlanner) List(_ context.Context, principal authorization.Principal, archived bool) ([]session.Summary, error) {
	p.operation, p.principal = "list", principal
	if archived {
		p.operation = "list-archived"
	}
	return p.items, p.err
}
func (p *fakeSessionPlanner) Detail(_ context.Context, principal authorization.Principal, id string, archived bool) (session.Session, error) {
	p.operation, p.principal, p.id = "detail", principal, id
	if archived {
		p.operation = "detail-archived"
	}
	if p.err != nil {
		return session.Session{}, p.err
	}
	if p.item.ID == "" {
		return session.Session{}, session.ErrNotFound
	}
	return p.item, nil
}
func (p *fakeSessionPlanner) Create(_ context.Context, principal authorization.Principal, input session.Input) (session.Session, error) {
	p.operation, p.principal, p.input = "create", principal, input
	p.item.Title, p.item.GroupContext, p.item.Intent = input.Title, input.GroupContext, input.Intent
	p.item.Date, p.item.AllocationSeconds = input.Date, input.AllocationSeconds
	return p.item, p.err
}
func (p *fakeSessionPlanner) Duplicate(_ context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision = "duplicate", principal, id, revision
	p.archived = archived
	if p.err != nil {
		return session.Session{}, p.err
	}
	return p.item, nil
}
func (p *fakeSessionPlanner) SaveSession(_ context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision, p.archived = "save-template", principal, id, revision, archived
	return p.item, p.err
}
func (p *fakeSessionPlanner) Instantiate(_ context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision, p.archived = "instantiate-template", principal, id, revision, archived
	return p.item, p.err
}
func (p *fakeSessionPlanner) Update(_ context.Context, principal authorization.Principal, id string, revision int64, input session.Input) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision, p.input = "update", principal, id, revision, input
	if p.updateErr != nil {
		return p.item, p.updateErr
	}
	return p.item, p.err
}
func (p *fakeSessionPlanner) Archive(_ context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision = "restore", principal, id, revision
	if archived {
		p.operation = "archive"
	}
	if p.archiveErr != nil {
		return session.Session{}, p.archiveErr
	}
	return p.item, p.err
}
func (p *fakeSessionPlanner) ApplyPlacementAction(_ context.Context, principal authorization.Principal, id string, revision int64, input session.Input, action session.PlacementAction) (session.Session, error) {
	p.operation, p.principal, p.id, p.revision, p.input, p.action = "placement", principal, id, revision, input, action
	if p.placementErr != nil {
		return p.item, p.placementErr
	}
	if p.persistCombined && action.Kind == session.AddBlockPlacementAction && action.NewBlockPosition != nil {
		p.item.Title, p.item.Revision = input.Title, revision+1
		p.item.Blocks = append([]session.Block(nil), p.item.Blocks...)
		entered := input.Blocks[*action.NewBlockPosition]
		p.item.Blocks = append(p.item.Blocks, session.Block{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", Position: *action.NewBlockPosition, Name: entered.Name, Intent: entered.Intent, Notes: entered.Notes, ObservationLens: entered.ObservationLens, Placements: []session.Placement{{ID: "ffffffff-ffff-4fff-8fff-ffffffffffff", SourceActivityID: action.ActivityID, Title: "Passing game"}}})
	}
	return p.item, p.err
}
func (p *fakeSessionPlanner) SaveRecoveryDraft(_ context.Context, principal authorization.Principal, id string, revision int64, snapshot session.Session, input session.Input, action session.PlacementAction, currentArchived bool) (session.RecoveryDraft, error) {
	p.operation, p.principal, p.id, p.revision, p.input, p.action = "save-session-draft", principal, id, revision, input, action
	p.savedSnapshot = snapshot
	p.draft = session.RecoveryDraft{ID: "ffffffff-ffff-4fff-8fff-ffffffffffff", OwnerID: principal.OwnerID, SessionID: id, Plan: snapshot, Action: action, CurrentArchived: currentArchived}
	return p.draft, p.err
}
func (p *fakeSessionPlanner) ListRecoveryDrafts(_ context.Context, principal authorization.Principal) ([]session.RecoveryDraftSummary, error) {
	p.principal = principal
	return nil, p.err
}
func (p *fakeSessionPlanner) RecoveryDraft(_ context.Context, principal authorization.Principal, id string) (session.RecoveryDraft, error) {
	p.principal, p.id = principal, id
	return p.draft, p.err
}
func (p *fakeSessionPlanner) DiscardRecoveryDraft(_ context.Context, principal authorization.Principal, id string) error {
	p.principal, p.id = principal, id
	return p.err
}

func newTestHandlerWithSessions(t *testing.T, planner sessionPlanner) http.Handler {
	return newTestHandlerWithSessionsAndLibrary(t, planner, &fakeActivityLibrary{})
}

func newTestHandlerWithSessionsAndLibrary(t *testing.T, planner sessionPlanner, library activityLibrary) http.Handler {
	t.Helper()
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"}, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), func() bool { return true }, fakeAuthenticator{}, policy, library, planner, BrowserConfig{PublicOrigin: "https://curu.example"})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func newTestHandlerWithTemplates(t *testing.T, planner *fakeSessionPlanner) http.Handler {
	return newTestHandlerWithTemplatesAndLibrary(t, planner, &fakeActivityLibrary{})
}

func newTestHandlerWithTemplatesAndLibrary(t *testing.T, planner *fakeSessionPlanner, library activityLibrary) http.Handler {
	t.Helper()
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"}, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), func() bool { return true }, fakeAuthenticator{}, policy, library, planner, BrowserConfig{PublicOrigin: "https://curu.example"}, planner)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func newTestHandler(t *testing.T, ready func() bool) http.Handler {
	t.Helper()
	return newTestHandlerWithLogger(t, ready, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func newTestHandlerWithLogger(t *testing.T, ready func() bool, logger *slog.Logger) http.Handler {
	t.Helper()
	policy, err := authorization.NewPolicy(
		authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"},
		"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
	)
	if err != nil {
		t.Fatalf("NewPolicy() error = %v", err)
	}
	handler, err := NewHandler(logger, ready, fakeAuthenticator{}, policy, &fakeActivityLibrary{}, &fakeSessionPlanner{}, BrowserConfig{PublicOrigin: "https://curu.example"})
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	return handler
}

func newTestHandlerWithLibrary(t *testing.T, library activityLibrary) http.Handler {
	t.Helper()
	policy, err := authorization.NewPolicy(
		authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"},
		"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
	)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), func() bool { return true }, fakeAuthenticator{}, policy, library, &fakeSessionPlanner{}, BrowserConfig{PublicOrigin: "https://curu.example"})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func csrfCookie(t *testing.T, handler http.Handler) *http.Cookie {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/edit", nil)
	request.Header.Set("Authorization", "Bearer owner")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == csrfCookieName {
			if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || cookie.Domain != "" {
				t.Fatalf("CSRF cookie attributes = %+v", cookie)
			}
			return cookie
		}
	}
	t.Fatal("CSRF cookie not issued")
	return nil
}

func mustCSRFToken(t *testing.T) string {
	t.Helper()
	token, err := newCSRFToken()
	if err != nil {
		t.Fatalf("newCSRFToken() error = %v", err)
	}
	return token
}

func newValidationFixtureHandler(t *testing.T) http.Handler {
	t.Helper()
	h := newFixtureBoundary(t, BrowserConfig{PublicOrigin: "https://curu.example"})
	fixture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`<input name="title" value="` + template.HTMLEscapeString(r.PostForm.Get("title")) + `">`))
	})
	return h.logRequests(h.authorizePrivateRequests(h.protectBrowserRequests(fixture)))
}

func newClientAddressFixtureHandler(t *testing.T) http.Handler {
	t.Helper()
	prefix := netip.MustParsePrefix("10.0.0.0/24")
	h := newFixtureBoundary(t, BrowserConfig{PublicOrigin: "https://curu.example", TrustedProxyCIDRs: []netip.Prefix{prefix}})
	fixture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		address, _ := ClientAddressFromRequest(r)
		_, _ = w.Write([]byte(address.String()))
	})
	return h.logRequests(h.authorizePrivateRequests(h.protectBrowserRequests(fixture)))
}

func newBodyReadingFixtureHandler(t *testing.T) http.Handler {
	t.Helper()
	h := newFixtureBoundary(t, BrowserConfig{PublicOrigin: "https://curu.example"})
	fixture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return h.logRequests(h.authorizePrivateRequests(h.protectBrowserRequests(fixture)))
}

func newFixtureBoundary(t *testing.T, browser BrowserConfig) *handler {
	t.Helper()
	policy, err := authorization.NewPolicy(
		authorization.ExternalIdentity{Issuer: "https://issuer.example/tenant", Subject: "coach-123"},
		"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
	)
	if err != nil {
		t.Fatal(err)
	}
	return &handler{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ready: func() bool { return true }, auth: fakeAuthenticator{}, policy: policy, browser: browser}
}
