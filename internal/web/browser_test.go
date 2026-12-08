package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/gopher-launch/curu/internal/activity"
	"github.com/gopher-launch/curu/internal/session"
)

type browserRequestResult struct {
	path   string
	status int
}

type browserStatusWriter struct {
	http.ResponseWriter
	status int
}

func acceptDeliberateBrowserNavigations(ctx context.Context) {
	chromedp.ListenTarget(ctx, func(event interface{}) {
		if _, ok := event.(*page.EventJavascriptDialogOpening); ok {
			go func() { _ = chromedp.Run(ctx, page.HandleJavaScriptDialog(true)) }()
		}
	})
}

func TestBrowserCreatesBlockWithInitialActivity(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID  = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID    = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		activityID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	planner := &fakeSessionPlanner{persistCombined: true, item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 4, Blocks: []session.Block{{ID: blockID, Name: "Arrival"}}}}
	library := &fakeActivityLibrary{items: []activity.Summary{{ID: activityID, Title: "Passing game"}}}
	application := newTestHandlerWithSessionsAndLibrary(t, planner, library)
	posted := make(chan browserRequestResult, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 30*time.Second)
	defer cancel()
	acceptDeliberateBrowserNavigations(ctx)

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.Click(`#add-block`, chromedp.ByQuery),
		chromedp.SetValue(`.session-block-editor:last-child input[name="block_name"]`, "Main game", chromedp.ByQuery),
		chromedp.SetValue(`.session-block-editor:last-child textarea[name="block_notes"]`, "Retained note", chromedp.ByQuery),
		chromedp.Click(`.session-block-editor:last-child button[data-picker-action="add-new"]`, chromedp.ByQuery),
		chromedp.WaitVisible(`#activity-action-panel`, chromedp.ByQuery),
		chromedp.Click(`input[name="activity_id"][value="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("create block with initial activity through rendered editor: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if err := waitForBrowserQuery(ctx, "?placement=added"); err != nil {
		t.Fatalf("wait for combined action navigation: %v", err)
	}
	var pageText string
	if err := chromedp.Run(ctx, chromedp.Text(`body`, &pageText, chromedp.ByQuery)); err != nil {
		t.Fatalf("read combined action result: %v", err)
	}
	if planner.action.Kind != session.AddBlockPlacementAction || planner.action.NewBlockPosition == nil || *planner.action.NewBlockPosition != 1 || planner.input.Blocks[1].Name != "Main game" || planner.input.Blocks[1].Notes != "Retained note" || !strings.Contains(pageText, "Main game") || !strings.Contains(pageText, "Passing game") || !strings.Contains(pageText, "Activity added and session changes saved.") {
		t.Fatalf("combined action=%+v input=%+v page=%q", planner.action, planner.input, pageText)
	}
}

func TestBrowserShowsAndSelectsLaterActivityDiscoveryPage(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	items := make([]activity.Summary, 51)
	for index := range items {
		items[index] = activity.Summary{ID: fmt.Sprintf("%08d-0000-4000-8000-%012d", index+1, index+1), OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: fmt.Sprintf("Browser activity %03d", index)}
	}
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 1, Blocks: []session.Block{{ID: blockID, Name: "Main"}}}}
	application := newTestHandlerWithSessionsAndLibrary(t, planner, &fakeActivityLibrary{items: items, honorQueryBounds: true})
	posted := make(chan browserRequestResult, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 30*time.Second)
	defer cancel()

	laterID := items[50].ID
	var initialCount, expandedCount int
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.Click(`button[data-picker-action="add"][data-picker-target="`+blockID+`"]`, chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll('#activity-discovery-results input[type="radio"]').length`, &initialCount),
		chromedp.Click(`#activity-discovery-more`, chromedp.ByQuery),
		chromedp.WaitVisible(`input[name="activity_id"][value="`+laterID+`"]`, chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelectorAll('#activity-discovery-results input[type="radio"]').length`, &expandedCount),
		chromedp.Click(`input[name="activity_id"][value="`+laterID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("show and select later discovery page through browser: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if planner.action.Kind != session.AddPlacementAction || planner.action.ActivityID != laterID || initialCount != 50 || expandedCount != 51 {
		t.Fatalf("browser discovery initial=%d expanded=%d action=%+v", initialCount, expandedCount, planner.action)
	}
}

func TestBrowserRetainsUnavailableInitialActivityForRecovery(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID       = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		activityID    = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		replacementID = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	)
	planner := &fakeSessionPlanner{
		item:         session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Plan", Revision: 4, Blocks: []session.Block{{ID: blockID, Name: "Arrival"}}},
		placementErr: activity.ErrNotFound,
	}
	library := &fakeActivityLibrary{items: []activity.Summary{{ID: activityID, Title: "Passing game"}, {ID: replacementID, Title: "Replacement game"}}}
	application := newTestHandlerWithSessionsAndLibrary(t, planner, library)
	posted := make(chan browserRequestResult, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
			if r.URL.Path == "/sessions/"+sessionID+"/placements" {
				library.items = []activity.Summary{{ID: replacementID, Title: "Replacement game"}}
			}
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 30*time.Second)
	defer cancel()
	acceptDeliberateBrowserNavigations(ctx)

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.Click(`#add-block`, chromedp.ByQuery),
		chromedp.SetValue(`.session-block-editor:last-child input[name="block_name"]`, "Main game", chromedp.ByQuery),
		chromedp.SetValue(`.session-block-editor:last-child textarea[name="block_notes"]`, "Retained unavailable attempt", chromedp.ByQuery),
		chromedp.Click(`.session-block-editor:last-child button[data-picker-action="add-new"]`, chromedp.ByQuery),
		chromedp.Click(`input[name="activity_id"][value="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
		chromedp.WaitVisible(`#activity-action-panel .warning`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("submit unavailable initial activity through rendered editor: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusConflict)

	var blockName, blockNotes, recoveryAction, recoveryActivity, recoveryPosition, warning, retryActionName, retryActionValue string
	if err := chromedp.Run(ctx,
		chromedp.Value(`.session-block-editor:last-child input[name="block_name"]`, &blockName, chromedp.ByQuery),
		chromedp.Value(`.session-block-editor:last-child textarea[name="block_notes"]`, &blockNotes, chromedp.ByQuery),
		chromedp.Value(`input[name="recovery_action"]`, &recoveryAction, chromedp.ByQuery),
		chromedp.Value(`input[name="recovery_activity_id"]`, &recoveryActivity, chromedp.ByQuery),
		chromedp.Value(`input[name="recovery_new_block_position"]`, &recoveryPosition, chromedp.ByQuery),
		chromedp.Text(`#activity-action-panel .warning`, &warning, chromedp.ByQuery),
		chromedp.AttributeValue(`#activity-action-submit`, "name", &retryActionName, nil, chromedp.ByQuery),
		chromedp.AttributeValue(`#activity-action-submit`, "value", &retryActionValue, nil, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("inspect unavailable combined attempt: %v", err)
	}
	if blockName != "Main game" || blockNotes != "Retained unavailable attempt" || recoveryAction != string(session.AddBlockPlacementAction) || recoveryActivity != activityID || recoveryPosition != "1" || retryActionName != "add_to_new_block" || retryActionValue != "1" || !strings.Contains(warning, activityID) {
		t.Fatalf("retained block=%q notes=%q action=%q activity=%q position=%q retry=%q/%q warning=%q", blockName, blockNotes, recoveryAction, recoveryActivity, recoveryPosition, retryActionName, retryActionValue, warning)
	}

	if err := chromedp.Run(ctx,
		chromedp.Click(`button[formaction="/sessions/`+sessionID+`/recovery-draft"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("save unavailable combined attempt as recovery copy: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/recovery-draft", http.StatusSeeOther)
	if planner.operation != "save-session-draft" || planner.action.Kind != session.AddBlockPlacementAction || planner.action.ActivityID != activityID || planner.action.NewBlockPosition == nil || *planner.action.NewBlockPosition != 1 || planner.input.Blocks[1].Name != "Main game" {
		t.Fatalf("recovery action/input = %+v / %+v", planner.action, planner.input)
	}
	if err := waitForBrowserQuery(ctx, "?saved=1"); err != nil {
		t.Fatalf("wait for recovery-copy navigation: %v", err)
	}

	// Recreate the rejected edit and choose a still-current replacement. The
	// rerendered picker is no longer nested inside the target block, so its
	// preserved position must not be replaced with an invalid sentinel.
	library.items = []activity.Summary{{ID: activityID, Title: "Passing game"}, {ID: replacementID, Title: "Replacement game"}}
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.Click(`#add-block`, chromedp.ByQuery),
		chromedp.SetValue(`.session-block-editor:last-child input[name="block_name"]`, "Retry block", chromedp.ByQuery),
		chromedp.Click(`.session-block-editor:last-child button[data-picker-action="add-new"]`, chromedp.ByQuery),
		chromedp.Click(`input[name="activity_id"][value="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
		chromedp.WaitVisible(`#activity-action-panel .warning`, chromedp.ByQuery),
		chromedp.Click(`input[name="activity_id"][value="`+replacementID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("retry unavailable combined attempt with current activity: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusConflict)
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusConflict)
	if planner.action.ActivityID != replacementID || planner.action.NewBlockPosition == nil || *planner.action.NewBlockPosition != 1 {
		t.Fatalf("replacement retry action = %+v", planner.action)
	}
}

func (w *browserStatusWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *browserStatusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(body)
}

func TestBrowserActivityButtonsSubmitDeclaredActionsAndPersistFreshReads(t *testing.T) {
	browserPath := findChrome(t)
	const (
		activityID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		draftID    = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	library := &fakeActivityLibrary{persist: true, conflictRevision: 3}
	application := newTestHandlerWithLibrary(t, library)
	posted := make(chan browserRequestResult, 8)
	var rejectAuth, rejectCSRF atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
			if rejectAuth.Swap(false) {
				r.Header.Set("Authorization", "Bearer expired")
			}
			if rejectCSRF.Swap(false) {
				r.Header.Set("X-CSRF-Token", "invalid")
			}
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 30*time.Second)
	defer cancel()

	var suggestedContent string
	var structureDisabled bool
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/new"),
		chromedp.WaitVisible(`#activity-form`, chromedp.ByQuery),
		chromedp.WaitEnabled(`#insert-suggested-structure`, chromedp.ByQuery),
		chromedp.Click(`#insert-suggested-structure`, chromedp.ByQuery),
		chromedp.Evaluate(`document.getElementById("insert-suggested-structure").disabled`, &structureDisabled),
		chromedp.Evaluate(`document.getElementById("content-markdown").value`, &suggestedContent),
		chromedp.SendKeys(`#title`, "Browser route regression", chromedp.ByQuery),
		chromedp.SendKeys(`#tags`, "Initial", chromedp.ByQuery),
		chromedp.SendKeys(`#content-markdown`, "\n# Original coaching", chromedp.ByQuery),
		chromedp.SetValue(`#duration-hours`, "1", chromedp.ByQuery),
		chromedp.SetValue(`#duration-minutes`, "02", chromedp.ByQuery),
		chromedp.SetValue(`#duration-seconds-remainder`, "05", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.WaitVisible(`article[data-activity-id="`+activityID+`"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("create activity through rendered form: %v", err)
	}
	if !structureDisabled || suggestedContent != "## Objective\n\n## Setup\n\n## Game Play\n\n## Performance Factors\n\n## Progressions" {
		t.Fatalf("suggested coaching structure = %q", suggestedContent)
	}
	assertBrowserRequest(t, posted, "/activities", http.StatusSeeOther)
	if library.input.DurationSeconds == nil || *library.input.DurationSeconds != 3725 {
		t.Fatalf("submitted durations = %+v", library.input)
	}
	acceptDeliberateBrowserNavigations(ctx)
	var savedDetailText string
	if err := chromedp.Run(ctx, chromedp.Text(`article[data-activity-id="`+activityID+`"]`, &savedDetailText, chromedp.ByQuery)); err != nil {
		t.Fatalf("read saved activity detail: %v", err)
	}
	if !strings.Contains(savedDetailText, "Browser route regression") || !strings.Contains(savedDetailText, "Original coaching") {
		t.Fatalf("saved activity detail = %q", savedDetailText)
	}
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/"+activityID+"/edit"),
		chromedp.WaitReady(`input[name="revision"][value="1"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("open saved activity editor deliberately: %v", err)
	}

	var activityHours, activityMinutes, activityRemainder string
	if err := chromedp.Run(ctx,
		chromedp.Value(`#duration-hours`, &activityHours, chromedp.ByQuery),
		chromedp.Value(`#duration-minutes`, &activityMinutes, chromedp.ByQuery),
		chromedp.Value(`#duration-seconds-remainder`, &activityRemainder, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("read persisted duration controls: %v", err)
	}
	if activityHours != "01" || activityMinutes != "02" || activityRemainder != "05" {
		t.Fatalf("rendered duration controls = %q:%q:%q", activityHours, activityMinutes, activityRemainder)
	}

	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`(function(){var field=document.getElementById("duration-minutes");field.removeAttribute("max");field.value="60"})()`, nil),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.WaitVisible(`p.error[role="alert"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("render invalid duration feedback: %v", err)
	}
	var invalidDurationFeedback string
	if err := chromedp.Run(ctx, chromedp.Text(`p.error[role="alert"]`, &invalidDurationFeedback, chromedp.ByQuery)); err != nil {
		t.Fatalf("read invalid duration feedback: %v", err)
	}
	if !strings.Contains(invalidDurationFeedback, "Duration") {
		t.Fatalf("invalid duration feedback = %q", invalidDurationFeedback)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusUnprocessableEntity)
	if err := chromedp.Run(ctx, chromedp.Evaluate(`(function(){var field=document.getElementById("duration-minutes");field.setAttribute("max","59");field.value="02";document.getElementById("duration-hours").value="01";document.getElementById("duration-seconds-remainder").value="05"})()`, nil)); err != nil {
		t.Fatalf("restore valid duration after validation feedback: %v", err)
	}

	rejectAuth.Store(true)
	var retainedTag, saveState string
	if err := chromedp.Run(ctx,
		chromedp.SetValue(`#tags`, "Retained after authentication rejection", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Value(`#tags`, &retainedTag, chromedp.ByQuery),
		chromedp.Text(`#save-state`, &saveState, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("exercise rejected authentication save: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusUnauthorized)
	if retainedTag != "Retained after authentication rejection" || saveState != "Save not completed. Your unsaved changes remain." {
		t.Fatalf("authentication rejection retained tag=%q feedback=%q", retainedTag, saveState)
	}
	var failedSaveGuarded bool
	if err := chromedp.Run(ctx, chromedp.Evaluate(`(function(){var event=new Event("beforeunload",{cancelable:true});window.dispatchEvent(event);return event.defaultPrevented})()`, &failedSaveGuarded)); err != nil {
		t.Fatalf("check failed-save navigation guard: %v", err)
	}
	if !failedSaveGuarded {
		t.Fatal("failed activity save did not retain beforeunload protection")
	}

	rejectCSRF.Store(true)
	if err := chromedp.Run(ctx,
		chromedp.SetValue(`#tags`, "Retained after CSRF rejection", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Value(`#tags`, &retainedTag, chromedp.ByQuery),
		chromedp.Text(`#save-state`, &saveState, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("exercise rejected CSRF save: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusForbidden)
	if retainedTag != "Retained after CSRF rejection" || saveState != "Save rejected. Your unsaved changes remain." {
		t.Fatalf("CSRF rejection retained tag=%q feedback=%q", retainedTag, saveState)
	}

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/"+activityID+"/edit"),
		chromedp.WaitReady(`input[name="revision"][value="1"]`, chromedp.ByQuery),
		chromedp.SetValue(`#title`, "Browser route regression", chromedp.ByQuery),
		chromedp.SetValue(`#tags`, "Space", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.WaitReady(`input[name="revision"][value="2"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("edit tags through rendered form: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusSeeOther)

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/"+activityID+"/edit"),
		chromedp.WaitReady(`input[name="revision"][value="2"]`, chromedp.ByQuery),
		chromedp.SetValue(`#content-markdown`, "## Changed coaching content", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.WaitVisible(`article[data-activity-id="`+activityID+`"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("edit Markdown through rendered form: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusSeeOther)

	var detailText string
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/"+activityID),
		chromedp.WaitVisible(`article[data-activity-id="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Text(`article[data-activity-id="`+activityID+`"]`, &detailText, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("read persisted activity detail: %v", err)
	}
	if !strings.Contains(detailText, "Space") || !strings.Contains(detailText, "Changed coaching content") {
		t.Fatalf("fresh detail omitted persisted tag or Markdown: %q", detailText)
	}

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/activities/"+activityID+"/edit"),
		chromedp.WaitReady(`input[name="revision"][value="3"]`, chromedp.ByQuery),
		chromedp.SetValue(`#content-markdown`, "Conflicting recovery content", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.WaitVisible(`button[formaction="/activities/`+activityID+`/recovery-draft"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("render conflicting activity submission: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID, http.StatusConflict)

	if err := chromedp.Run(ctx,
		chromedp.Click(`button[formaction="/activities/`+activityID+`/recovery-draft"]`, chromedp.ByQuery),
		chromedp.WaitVisible(`form[action="/recovery-drafts/`+draftID+`/discard"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("save conflict through explicit recovery-draft button: %v", err)
	}
	assertBrowserRequest(t, posted, "/activities/"+activityID+"/recovery-draft", http.StatusSeeOther)

	var recoveryText, recoveryContent string
	if err := chromedp.Run(ctx,
		chromedp.Text(`body`, &recoveryText, chromedp.ByQuery),
		chromedp.Value(`#content-markdown`, &recoveryContent, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("read persisted recovery draft: %v", err)
	}
	if recoveryContent != "Conflicting recovery content" || !strings.Contains(recoveryText, "Recovery draft saved") {
		t.Fatalf("fresh recovery read content=%q body=%q", recoveryContent, recoveryText)
	}

	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.getElementById("activity-form").action="https://127.0.0.1:1/transport-failure"`, nil),
		chromedp.SetValue(`#content-markdown`, "Retained through transport failure", chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.Sleep(500*time.Millisecond),
		chromedp.Value(`#content-markdown`, &recoveryContent, chromedp.ByQuery),
		chromedp.Text(`#save-state`, &saveState, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("exercise transport failure: %v", err)
	}
	if recoveryContent != "Retained through transport failure" || saveState != "Save failed. Your unsaved changes remain; retry deliberately." {
		t.Fatalf("transport failure retained content=%q feedback=%q", recoveryContent, saveState)
	}
}

func assertBrowserRequest(t *testing.T, posted <-chan browserRequestResult, path string, status int) {
	t.Helper()
	select {
	case got := <-posted:
		if got.path != path || got.status != status {
			t.Fatalf("browser POST = %s %d, want %s %d", got.path, got.status, path, status)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("browser did not POST %s", path)
	}
}

func TestBrowserRejectedPlacementActionRetainsBothPlacedTitles(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockOne  = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		blockTwo  = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		placeOne  = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		placeTwo  = "ffffffff-ffff-4fff-8fff-ffffffffffff"
	)
	planner := &fakeSessionPlanner{
		item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Two copies", Revision: 7, Blocks: []session.Block{
			{ID: blockOne, Name: "Arrival", Placements: []session.Placement{{ID: placeOne, SourceActivityID: "11111111-1111-4111-8111-111111111111", Title: "Shared source", LocalNotes: "First note"}}},
			{ID: blockTwo, Name: "Warmup", Placements: []session.Placement{{ID: placeTwo, SourceActivityID: "11111111-1111-4111-8111-111111111111", Title: "Shared source", LocalNotes: "Second note"}}},
		}},
		placementErr: session.ErrConflict,
	}
	application := newTestHandlerWithSessions(t, planner)
	posted := make(chan browserRequestResult, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()
	acceptDeliberateBrowserNavigations(ctx)

	var errorText, enteredTitle string
	var placedTitles, fallbackTitles int
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(`#session-form`, chromedp.ByQuery),
		chromedp.SetValue(`#session-title`, "Entered title", chromedp.ByQuery),
		chromedp.Click(`button[name="remove_placement"][value="`+placeOne+`"]`, chromedp.ByQuery),
		chromedp.WaitVisible(`p.error[role="alert"]`, chromedp.ByQuery),
		chromedp.Text(`p.error[role="alert"]`, &errorText, chromedp.ByQuery),
		chromedp.Value(`#session-title`, &enteredTitle, chromedp.ByQuery),
		chromedp.Evaluate(`Array.from(document.querySelectorAll(".session-block-editor strong")).filter(function(node){return node.textContent==="Shared source"}).length`, &placedTitles),
		chromedp.Evaluate(`Array.from(document.querySelectorAll(".session-block-editor strong")).filter(function(node){return node.textContent==="Placed activity"}).length`, &fallbackTitles),
	); err != nil {
		t.Fatalf("reject placement action through rendered form: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusConflict)
	if errorText != "A newer revision exists. Your entered session, blocks, and activity notes remain below; no structural action was applied." || enteredTitle != "Entered title" || placedTitles != 2 || fallbackTitles != 0 || planner.action.Kind != session.RemovePlacementAction || planner.action.PlacementID != placeOne {
		t.Fatalf("rejected browser state error=%q title=%q placed=%d fallback=%d", errorText, enteredTitle, placedTitles, fallbackTitles)
	}
	var recoverySaveState string
	var oversizedRecoveryGuarded bool
	var oversizedRecoveryDirty string
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.getElementById("recovery-snapshot").value="x".repeat(1500000)`, nil),
		chromedp.Click(`button[formaction="/sessions/`+sessionID+`/recovery-draft"]`, chromedp.ByQuery),
		chromedp.Sleep(200*time.Millisecond),
		chromedp.Text(`#save-state`, &recoverySaveState, chromedp.ByQuery),
		chromedp.Evaluate(`document.getElementById("session-form").dataset.dirty`, &oversizedRecoveryDirty),
		chromedp.Evaluate(`(function(){var event=new Event("beforeunload",{cancelable:true});window.dispatchEvent(event);return event.defaultPrevented})()`, &oversizedRecoveryGuarded),
	); err != nil {
		t.Fatalf("exercise oversized recovery navigation guard: %v", err)
	}
	if recoverySaveState != "Recovery copy is too large to save. Your entered work remains available below." || oversizedRecoveryDirty != "true" || !oversizedRecoveryGuarded {
		t.Fatalf("oversized recovery state=%q dirty=%q guarded=%v", recoverySaveState, oversizedRecoveryDirty, oversizedRecoveryGuarded)
	}

	var revision string
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(`#session-form`, chromedp.ByQuery),
		chromedp.Value(`input[name="revision"]`, &revision, chromedp.ByQuery),
		chromedp.Evaluate(`Array.from(document.querySelectorAll(".session-block-editor strong")).filter(function(node){return node.textContent==="Shared source"}).length`, &placedTitles),
	); err != nil {
		t.Fatalf("read fresh authoritative editor: %v", err)
	}
	if revision != "7" || placedTitles != 2 {
		t.Fatalf("fresh editor revision=%q placements=%d", revision, placedTitles)
	}
}

func TestPhoneEditorTargetsInContextPlacementActions(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID  = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockOne   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		blockTwo   = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
		placeOne   = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		placeTwo   = "ffffffff-ffff-4fff-8fff-ffffffffffff"
		activityID = "11111111-1111-4111-8111-111111111111"
	)
	planner := &fakeSessionPlanner{item: session.Session{
		ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Phone plan", Revision: 8,
		Blocks: []session.Block{
			{ID: blockOne, Name: "Arrival", Placements: []session.Placement{{ID: placeOne, SourceActivityID: activityID, Title: "Shared source", LocalNotes: "First note"}}},
			{ID: blockTwo, Name: "Warmup", Placements: []session.Placement{{ID: placeTwo, SourceActivityID: activityID, Title: "Shared source", LocalNotes: "Second note"}}},
		},
	}}
	library := &fakeActivityLibrary{items: []activity.Summary{{ID: activityID, Title: "Shared source", Summary: "Find space"}}}
	application := newTestHandlerWithSessionsAndLibrary(t, planner, library)
	posted := make(chan browserRequestResult, 4)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		capture := &browserStatusWriter{ResponseWriter: w}
		application.ServeHTTP(capture, r)
		if r.Method == http.MethodPost {
			posted <- browserRequestResult{path: r.URL.Path, status: capture.status}
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true), chromedp.WindowSize(390, 844))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 30*time.Second)
	defer cancel()

	addButton := `button[data-picker-action="add"][data-picker-target="` + blockOne + `"]`
	var noHorizontalOverflow, pickerInBlock bool
	if err := chromedp.Run(ctx,
		chromedp.EmulateViewport(390, 844),
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(addButton, chromedp.ByQuery),
		chromedp.SetValue(`#session-title`, "Entered phone title", chromedp.ByQuery),
		chromedp.Focus(addButton, chromedp.ByQuery),
		chromedp.KeyEvent("\r"),
		chromedp.WaitVisible(`#activity-action-panel`, chromedp.ByQuery),
		chromedp.Evaluate(`document.getElementById("activity-action-panel").closest(".session-block-editor").id==="item-`+blockOne+`"`, &pickerInBlock),
		chromedp.Evaluate(`document.documentElement.scrollWidth <= window.innerWidth`, &noHorizontalOverflow),
		chromedp.Click(`input[name="activity_id"][value="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("keyboard add from phone-width block: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if err := waitForBrowserQuery(ctx, "?placement=added"); err != nil {
		t.Fatalf("wait for add navigation: %v", err)
	}
	if !pickerInBlock || !noHorizontalOverflow || planner.action.Kind != session.AddPlacementAction || planner.action.TargetBlockID != blockOne || planner.action.ActivityID != activityID || planner.input.Title != "Entered phone title" {
		t.Fatalf("add context inBlock=%t noOverflow=%t action=%+v input=%+v", pickerInBlock, noHorizontalOverflow, planner.action, planner.input)
	}

	if err := chromedp.Run(ctx,
		chromedp.WaitVisible(`button[data-picker-action="replace"][data-picker-target="`+placeTwo+`"]`, chromedp.ByQuery),
		chromedp.SetValue(`textarea[name="placement_notes_`+blockTwo+`"]`, "Retained replacement note", chromedp.ByQuery),
		chromedp.Click(`button[data-picker-action="replace"][data-picker-target="`+placeTwo+`"]`, chromedp.ByQuery),
		chromedp.Click(`input[name="activity_id"][value="`+activityID+`"]`, chromedp.ByQuery),
		chromedp.Click(`#activity-action-submit`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("replace second repeated-source placement: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if err := waitForBrowserQuery(ctx, "?placement=replaced"); err != nil {
		t.Fatalf("wait for replace navigation: %v", err)
	}
	if planner.action.Kind != session.ReplacePlacementAction || planner.action.PlacementID != placeTwo || planner.input.Blocks[1].Placements[0].LocalNotes != "Retained replacement note" {
		t.Fatalf("replace action/input = %+v / %+v", planner.action, planner.input)
	}

	if err := chromedp.Run(ctx,
		chromedp.WaitVisible(`select[name="move_target_`+placeOne+`"]`, chromedp.ByQuery),
		chromedp.SetValue(`select[name="move_target_`+placeOne+`"]`, blockTwo, chromedp.ByQuery),
		chromedp.Click(`button[name="move_placement"][value="`+placeOne+`"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("move exact placement between blocks: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if err := waitForBrowserQuery(ctx, "?placement=moved"); err != nil {
		t.Fatalf("wait for move navigation: %v", err)
	}
	if planner.action.Kind != session.MovePlacementAction || planner.action.PlacementID != placeOne || planner.action.TargetBlockID != blockTwo {
		t.Fatalf("move action = %+v", planner.action)
	}

	if err := chromedp.Run(ctx,
		chromedp.WaitVisible(`button[name="remove_placement"][value="`+placeTwo+`"]`, chromedp.ByQuery),
		chromedp.Click(`button[name="remove_placement"][value="`+placeTwo+`"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("remove exact repeated-source placement: %v", err)
	}
	assertBrowserRequest(t, posted, "/sessions/"+sessionID+"/placements", http.StatusSeeOther)
	if planner.action.Kind != session.RemovePlacementAction || planner.action.PlacementID != placeTwo {
		t.Fatalf("remove action = %+v", planner.action)
	}
}

func TestSessionReorderRetainsBrowserFocusAndViewport(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		targetID  = "88888888-8888-4888-8888-888888888888"
	)
	placements := []session.Placement{
		{ID: "11111111-1111-4111-8111-111111111111", Title: "Activity 1"},
		{ID: "22222222-2222-4222-8222-222222222222", Title: "Activity 2"},
		{ID: "33333333-3333-4333-8333-333333333333", Title: "Activity 3"},
		{ID: "44444444-4444-4444-8444-444444444444", Title: "Activity 4"},
		{ID: "55555555-5555-4555-8555-555555555555", Title: "Activity 5"},
		{ID: "66666666-6666-4666-8666-666666666666", Title: "Activity 6"},
		{ID: "77777777-7777-4777-8777-777777777777", Title: "Activity 7"},
		{ID: targetID, Title: "Activity 8"},
		{ID: "99999999-9999-4999-8999-999999999999", Title: "Activity 9"},
		{ID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", Title: "Activity 10"},
	}
	planner := &fakeSessionPlanner{item: session.Session{
		ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Long phone plan", Revision: 9,
		Blocks: []session.Block{{ID: blockID, Name: "Ten-activity warmup", Placements: placements}},
	}}
	application := newTestHandlerWithSessions(t, planner)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		application.ServeHTTP(w, r)
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.Flag("ignore-certificate-errors", true),
		chromedp.WindowSize(390, 844),
	)
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()

	selector := `button[name="move_placement_up"][value="` + targetID + `"]`
	var hash, activeID string
	var targetInViewport bool
	if err := chromedp.Run(ctx,
		chromedp.EmulateViewport(390, 844),
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(selector, chromedp.ByQuery),
		chromedp.Click(selector, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("submit phone-width reorder: %v", err)
	}
	if err := waitForBrowserHash(ctx, "#item-"+targetID); err != nil {
		t.Fatalf("wait for reorder navigation: %v", err)
	}
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`window.location.hash`, &hash),
		chromedp.Evaluate(`document.activeElement && document.activeElement.id`, &activeID),
		chromedp.Evaluate(`(function(){var r=document.getElementById("item-`+targetID+`").getBoundingClientRect();return r.bottom>0&&r.top<window.innerHeight})()`, &targetInViewport),
	); err != nil {
		t.Fatalf("inspect phone-width reorder context: %v", err)
	}
	if hash != "#item-"+targetID || activeID != "item-"+targetID || !targetInViewport {
		t.Fatalf("reorder context hash=%q active=%q inViewport=%t", hash, activeID, targetInViewport)
	}
	if planner.action.Kind != session.MovePlacementUpAction || planner.action.PlacementID != targetID {
		t.Fatalf("reorder action = %+v", planner.action)
	}
}

func TestSessionDiscoveryFiltersDoNotDirtyOrBlockPlanSave(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	planner := &fakeSessionPlanner{item: session.Session{
		ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Filter-safe plan", Revision: 4,
		Blocks: []session.Block{{ID: blockID, Name: "Warmup"}},
	}}
	application := newTestHandlerWithSessions(t, planner)
	posted := make(chan string, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		application.ServeHTTP(w, r)
		if r.Method == http.MethodPost {
			posted <- planner.operation
		}
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()

	const saveButton = `button[type="submit"]:not([formaction])`
	var saveState string
	var sessionValid, discoveryValid bool
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.Click(`button[data-picker-action="add"][data-picker-target="`+blockID+`"]`, chromedp.ByQuery),
		chromedp.WaitVisible(`#activity-min-duration-filter`, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var input=document.getElementById("activity-min-duration-filter");input.value="86401";input.dispatchEvent(new Event("input",{bubbles:true}))})()`, nil),
		chromedp.Text(`#save-state`, &saveState, chromedp.ByQuery),
		chromedp.Evaluate(`document.getElementById("session-form").checkValidity()`, &sessionValid),
		chromedp.Evaluate(`document.getElementById("activity-discovery-form").checkValidity()`, &discoveryValid),
		chromedp.Click(saveButton, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("exercise invalid discovery filter and save plan: %v", err)
	}
	var postedOperation string
	select {
	case postedOperation = <-posted:
	case <-time.After(5 * time.Second):
		t.Fatal("valid plan save was suppressed by the invalid discovery filter")
	}
	if saveState != "No unsaved changes." || !sessionValid || discoveryValid {
		t.Fatalf("discovery isolation saveState=%q sessionValid=%t discoveryValid=%t", saveState, sessionValid, discoveryValid)
	}
	if postedOperation != "update" || planner.input.Title != "Filter-safe plan" {
		t.Fatalf("plan save operation/input = %q/%+v", postedOperation, planner.input)
	}
}

func TestPhoneSessionReaderPreservesExpansionAndNavigationContext(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID   = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		targetID  = "88888888-8888-4888-8888-888888888888"
	)
	placements := make([]session.Placement, 10)
	for i := range placements {
		id := fmt.Sprintf("dddddddd-dddd-4ddd-8ddd-%012d", i+1)
		if i == 7 {
			id = targetID
		}
		duration := 60
		placements[i] = session.Placement{ID: id, Title: fmt.Sprintf("Warmup activity %d", i+1), Summary: "Short field cue", ContentMarkdown: strings.Repeat("Readable copied instructions. ", 12), DurationSeconds: &duration}
	}
	planner := &fakeSessionPlanner{item: session.Session{
		ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Phone field plan", Revision: 3,
		Blocks: []session.Block{{ID: blockID, Name: "Ten-activity warmup", Intent: "Keep everyone moving", Placements: placements}},
	}}
	application := newTestHandlerWithSessions(t, planner)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		application.ServeHTTP(w, r)
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.Flag("ignore-certificate-errors", true),
		chromedp.WindowSize(390, 844),
	)
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()

	targetSelector := `#activity-` + targetID
	var noHorizontalOverflow, targetVisible, actionsVisible bool
	var summaryHeight, summaryTopBefore, summaryTopAfter float64
	if err := chromedp.Run(ctx,
		chromedp.EmulateViewport(390, 844),
		chromedp.Navigate(server.URL+"/sessions/"+sessionID),
		chromedp.WaitVisible(`#plan-outline`, chromedp.ByQuery),
		chromedp.Evaluate(`document.documentElement.scrollWidth <= window.innerWidth`, &noHorizontalOverflow),
		chromedp.Click(`a[href="#activity-`+targetID+`"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("open phone reader and navigate outline: %v", err)
	}
	if err := waitForBrowserHash(ctx, "#activity-"+targetID); err != nil {
		t.Fatalf("wait for activity navigation: %v", err)
	}
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`(function(){var r=document.querySelector("`+targetSelector+`").getBoundingClientRect();return r.bottom>0&&r.top<window.innerHeight})()`, &targetVisible),
		chromedp.Evaluate(`(function(){var r=document.querySelector(".reader-actions").getBoundingClientRect();return r.bottom>0&&r.top<window.innerHeight})()`, &actionsVisible),
		chromedp.Evaluate(`document.querySelector("`+targetSelector+` > summary").getBoundingClientRect().height`, &summaryHeight),
		chromedp.Evaluate(`document.querySelector("`+targetSelector+` > summary").getBoundingClientRect().top`, &summaryTopBefore),
		chromedp.Click(targetSelector+` > summary`, chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelector("`+targetSelector+` > summary").getBoundingClientRect().top`, &summaryTopAfter),
	); err != nil {
		t.Fatalf("expand phone reader activity: %v", err)
	}
	var expanded bool
	var returnLinkHeight float64
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.querySelector("`+targetSelector+`").open`, &expanded),
		chromedp.Evaluate(`document.querySelector('`+targetSelector+` a[href="#plan-outline"]').getBoundingClientRect().height`, &returnLinkHeight),
		chromedp.Click(targetSelector+` a[href="#plan-outline"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("return to phone plan outline: %v", err)
	}
	if err := waitForBrowserHash(ctx, "#plan-outline"); err != nil {
		t.Fatalf("wait for plan-outline navigation: %v", err)
	}
	var stillExpanded, outlineVisible bool
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.querySelector("`+targetSelector+`").open`, &stillExpanded),
		chromedp.Evaluate(`(function(){var r=document.getElementById("plan-outline").getBoundingClientRect();return r.bottom>0&&r.top<window.innerHeight})()`, &outlineVisible),
	); err != nil {
		t.Fatalf("inspect retained phone reader context: %v", err)
	}
	if !noHorizontalOverflow || !targetVisible || !actionsVisible || summaryHeight < 44 || returnLinkHeight < 44 || !expanded || !stillExpanded || !outlineVisible {
		t.Fatalf("phone reader overflow=%t target=%t actions=%t summaryHeight=%.1f returnLinkHeight=%.1f expanded=%t retained=%t outline=%t", noHorizontalOverflow, targetVisible, actionsVisible, summaryHeight, returnLinkHeight, expanded, stillExpanded, outlineVisible)
	}
	if delta := summaryTopAfter - summaryTopBefore; delta < -1 || delta > 1 {
		t.Fatalf("expansion moved the activity summary by %.1fpx", delta)
	}
}

func TestLargeSessionConflictTransfersRecoverySnapshotWithoutPostingItOrdinarily(t *testing.T) {
	browserPath := findChrome(t)
	const sessionID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const blockID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	placements := make([]session.Placement, 8)
	for i := range placements {
		placements[i] = session.Placement{ID: fmt.Sprintf("dddddddd-dddd-4ddd-8ddd-%012d", i), Title: fmt.Sprintf("Large snapshot %d", i), ContentMarkdown: strings.Repeat("x", 100000)}
	}
	planner := &fakeSessionPlanner{item: session.Session{ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Large conflict plan", Revision: 7, Blocks: []session.Block{{ID: blockID, Name: "Warmup", Placements: placements}}}, updateErr: session.ErrConflict}
	application := newTestHandlerWithSessions(t, planner)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		application.ServeHTTP(w, r)
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()

	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.Click(`button[type="submit"]:not([formaction])`, chromedp.ByQuery),
		chromedp.Sleep(3*time.Second),
	); err != nil {
		t.Fatalf("submit large stale editor: %v", err)
	}
	var name string
	var valueLength int
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.getElementById("recovery-snapshot").name`, &name),
		chromedp.Evaluate(`document.getElementById("recovery-snapshot").value.length`, &valueLength),
	); err != nil {
		t.Fatalf("inspect transferred recovery snapshot: %v", err)
	}
	if planner.operation != "update" || name != "recovery_snapshot" || valueLength <= maxRequestBody {
		t.Fatalf("large conflict transfer operation=%q name=%q length=%d", planner.operation, name, valueLength)
	}
}

func TestSessionValidationThenConflictSavesCompleteRecoveryCopy(t *testing.T) {
	browserPath := findChrome(t)
	const (
		sessionID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		blockID     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		placementID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	duration := 75
	planner := &fakeSessionPlanner{
		item: session.Session{
			ID: sessionID, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Title: "Validation race", Revision: 7,
			Blocks: []session.Block{{ID: blockID, Name: "Warmup", Placements: []session.Placement{{
				ID: placementID, Title: "Copied activity", ContentMarkdown: "Exact copied instructions", DurationSeconds: &duration, LocalNotes: "Original note",
			}}}},
		},
		updateErr: session.ErrConflict,
	}
	application := newTestHandlerWithSessions(t, planner)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer owner")
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "https://curu.example")
		}
		application.ServeHTTP(w, r)
	}))
	defer server.Close()

	allocatorOptions := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath), chromedp.Flag("ignore-certificate-errors", true))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), allocatorOptions...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	ctx, cancel := context.WithTimeout(browser, 20*time.Second)
	defer cancel()

	const saveButton = `button[type="submit"]:not([formaction])`
	if err := chromedp.Run(ctx,
		chromedp.Navigate(server.URL+"/sessions/"+sessionID+"/edit"),
		chromedp.WaitVisible(saveButton, chromedp.ByQuery),
		chromedp.Evaluate(`(function(){var input=document.getElementById("session-allocation");input.removeAttribute("max");input.value="86401"})()`, nil),
		chromedp.Click(saveButton, chromedp.ByQuery),
		chromedp.WaitVisible(`p.error`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("submit invalid editor: %v", err)
	}
	var validationSnapshotName, validationSnapshotValue string
	if err := chromedp.Run(ctx,
		chromedp.Evaluate(`document.getElementById("recovery-snapshot").name`, &validationSnapshotName),
		chromedp.Evaluate(`document.getElementById("recovery-snapshot").value`, &validationSnapshotValue),
		chromedp.SetValue(`#session-allocation`, "900", chromedp.ByQuery),
		chromedp.Click(saveButton, chromedp.ByQuery),
		chromedp.WaitVisible(`button[formaction$="/recovery-draft"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("correct invalid editor and submit stale revision: %v", err)
	}
	if validationSnapshotName != "" || validationSnapshotValue == "" {
		t.Fatalf("validation editor snapshot name=%q empty=%t", validationSnapshotName, validationSnapshotValue == "")
	}
	if err := chromedp.Run(ctx,
		chromedp.Click(`button[formaction$="/recovery-draft"]`, chromedp.ByQuery),
		chromedp.WaitVisible(`form[action^="/session-recovery-drafts/"]`, chromedp.ByQuery),
	); err != nil {
		t.Fatalf("save recovery after validation and conflict: %v", err)
	}
	if planner.operation != "save-session-draft" || len(planner.savedSnapshot.Blocks) != 1 || len(planner.savedSnapshot.Blocks[0].Placements) != 1 {
		t.Fatalf("saved recovery operation=%q snapshot=%+v", planner.operation, planner.savedSnapshot)
	}
	if planner.input.AllocationSeconds == nil || *planner.input.AllocationSeconds != 900 {
		t.Fatalf("saved recovery allocation = %v", planner.input.AllocationSeconds)
	}
	got := planner.savedSnapshot.Blocks[0].Placements[0]
	if got.ContentMarkdown != "Exact copied instructions" || got.DurationSeconds == nil || *got.DurationSeconds != duration {
		t.Fatalf("saved recovery placement = %+v", got)
	}
}

func waitForBrowserHash(ctx context.Context, wanted string) error {
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		var hash string
		if err := chromedp.Run(ctx, chromedp.Evaluate(`window.location.hash`, &hash)); err == nil && hash == wanted {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return context.DeadlineExceeded
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func waitForBrowserQuery(ctx context.Context, wanted string) error {
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		var query string
		if err := chromedp.Run(ctx, chromedp.Evaluate(`window.location.search`, &query)); err == nil && query == wanted {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return context.DeadlineExceeded
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func findChrome(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("Chrome or Chromium is required for the browser regression")
	return ""
}
