package session

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gopher-launch/curu/internal/authorization"
)

const ownerID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

var owner = authorization.Principal{OwnerID: ownerID}

type fakeStore struct {
	item     Session
	input    Input
	revision int64
	archived bool
	err      error
	action   PlacementAction
}

func (s *fakeStore) List(context.Context, string, bool) ([]Summary, error) { return nil, s.err }
func (s *fakeStore) Find(context.Context, string, string, bool) (Session, error) {
	return s.item, s.err
}
func (s *fakeStore) Create(_ context.Context, _ string, input Input) (Session, error) {
	s.input = input
	return s.item, s.err
}
func (s *fakeStore) Duplicate(_ context.Context, _ string, _ string, revision int64, archived bool) (Session, error) {
	s.revision, s.archived = revision, archived
	return s.item, s.err
}
func (s *fakeStore) Update(_ context.Context, _, _ string, revision int64, input Input) (Session, error) {
	s.input, s.revision = input, revision
	return s.item, s.err
}
func (s *fakeStore) Archive(_ context.Context, _, _ string, revision int64, archived bool) (Session, error) {
	s.revision, s.archived = revision, archived
	return s.item, s.err
}
func (s *fakeStore) AddPlacement(_ context.Context, _, _, _ string, revision int64, _ string) (Session, error) {
	s.revision = revision
	return s.item, s.err
}
func (s *fakeStore) ApplyPlacementAction(_ context.Context, _, _ string, revision int64, input Input, action PlacementAction) (Session, error) {
	s.input, s.revision, s.action = input, revision, action
	return s.item, s.err
}
func (s *fakeStore) SaveRecoveryDraft(_ context.Context, owner, id string, revision int64, plan Session, action PlacementAction, currentArchived bool) (RecoveryDraft, error) {
	s.item, s.revision, s.action = plan, revision, action
	return RecoveryDraft{ID: "ffffffff-ffff-4fff-8fff-ffffffffffff", OwnerID: owner, SessionID: id, Plan: plan, Action: action, CurrentArchived: currentArchived}, s.err
}
func (s *fakeStore) ListRecoveryDrafts(context.Context, string) ([]RecoveryDraftSummary, error) {
	return nil, s.err
}
func (s *fakeStore) FindRecoveryDraft(context.Context, string, string) (RecoveryDraft, error) {
	return RecoveryDraft{OwnerID: ownerID}, s.err
}
func (s *fakeStore) DiscardRecoveryDraft(context.Context, string, string) error { return s.err }

func testPlanner(t *testing.T, store Store) *Planner {
	t.Helper()
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example", Subject: "coach"}, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	planner, err := NewPlanner(store, policy)
	if err != nil {
		t.Fatal(err)
	}
	return planner
}

func TestCreateAllowsUndatedSessionWithEmptyBlock(t *testing.T) {
	store := &fakeStore{item: Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	planner := testPlanner(t, store)
	_, err := planner.Create(context.Background(), owner, Input{Title: " Future plan ", Blocks: []BlockInput{{Name: " Arrival ", Notes: "Players choose an activity"}}})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if store.input.Title != "Future plan" || store.input.Date != nil || len(store.input.Blocks) != 1 || store.input.Blocks[0].Name != "Arrival" {
		t.Fatalf("stored input = %+v", store.input)
	}
}

func TestDuplicateAuthorizesRevisionCheckedCurrentAndArchivedSources(t *testing.T) {
	store := &fakeStore{item: Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	planner := testPlanner(t, store)
	if _, err := planner.Duplicate(context.Background(), owner, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 7, true); err != nil || store.revision != 7 || !store.archived {
		t.Fatalf("Duplicate() error=%v store=%+v", err, store)
	}
	if _, err := planner.Duplicate(context.Background(), owner, "bad", 7, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Duplicate() malformed identity error = %v", err)
	}
	if _, err := planner.Duplicate(context.Background(), owner, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 0, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Duplicate() invalid revision error = %v", err)
	}
	stranger := authorization.Principal{OwnerID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd"}
	if _, err := planner.Duplicate(context.Background(), stranger, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 7, false); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("Duplicate() other-owner error = %v", err)
	}
}

func TestDuplicateTitleIsClearAndBoundedUTF8(t *testing.T) {
	if got := DuplicateTitle("Tuesday practice"); got != "Copy of Tuesday practice" {
		t.Fatalf("DuplicateTitle() = %q", got)
	}
	got := DuplicateTitle(strings.Repeat("é", MaxTitleBytes))
	if len(got) > MaxTitleBytes || !utf8.ValidString(got) || !strings.HasPrefix(got, "Copy of ") {
		t.Fatalf("bounded DuplicateTitle() bytes=%d valid=%t value=%q", len(got), utf8.ValidString(got), got)
	}
}

func TestUpdateRejectsInvalidAndPreservesAtomicStoreBoundary(t *testing.T) {
	store := &fakeStore{}
	planner := testPlanner(t, store)
	_, err := planner.Update(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 3, Input{Title: "Draft", Blocks: []BlockInput{{Name: ""}}})
	if !errors.Is(err, ErrInvalidInput) || store.revision != 0 {
		t.Fatalf("Update() = %v, store revision = %d", err, store.revision)
	}
	store.err = ErrConflict
	input := Input{Title: "Submitted", Blocks: []BlockInput{{Name: "Warmup", ObservationLens: "Spacing"}}}
	_, err = planner.Update(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 3, input)
	if !errors.Is(err, ErrConflict) || store.revision != 3 || store.input.Blocks[0].ObservationLens != "Spacing" {
		t.Fatalf("Update conflict = %v; store = %+v", err, store)
	}
}

func TestArchiveRequiresPositiveRevision(t *testing.T) {
	planner := testPlanner(t, &fakeStore{})
	if _, err := planner.Archive(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 0, true); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Archive() error = %v", err)
	}
}

func TestAddPlacementValidatesIdentityRevisionAndOwnerPolicy(t *testing.T) {
	store := &fakeStore{item: Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	planner := testPlanner(t, store)
	_, err := planner.AddPlacement(context.Background(), owner,
		"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 4,
		"dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	if err != nil || store.revision != 4 {
		t.Fatalf("AddPlacement() error = %v, revision = %d", err, store.revision)
	}
	if _, err := planner.AddPlacement(context.Background(), owner, "bad", "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 4, "dddddddd-dddd-4ddd-8ddd-dddddddddddd"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("AddPlacement() malformed identity error = %v", err)
	}
	if _, err := planner.AddPlacement(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 0, "dddddddd-dddd-4ddd-8ddd-dddddddddddd"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("AddPlacement() invalid revision error = %v", err)
	}
	stranger := authorization.Principal{OwnerID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"}
	if _, err := planner.AddPlacement(context.Background(), stranger, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 4, "dddddddd-dddd-4ddd-8ddd-dddddddddddd"); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("AddPlacement() other-owner error = %v", err)
	}
}

func TestPlacementActionsValidateAndPreserveSubmittedAggregate(t *testing.T) {
	store := &fakeStore{item: Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	planner := testPlanner(t, store)
	input := Input{Title: " Edited plan ", Blocks: []BlockInput{{
		ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", Name: " Warmup ",
		Placements: []PlacementInput{{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", LocalNotes: " Review spacing "}},
	}}}
	_, err := planner.ApplyPlacementAction(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 7, input, PlacementAction{
		Kind: ReplacePlacementAction, PlacementID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", ActivityID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee",
	})
	if err != nil || store.revision != 7 || store.input.Title != "Edited plan" || store.input.Blocks[0].Placements[0].LocalNotes != "Review spacing" || store.action.Kind != ReplacePlacementAction {
		t.Fatalf("ApplyPlacementAction() error=%v store=%+v", err, store)
	}
	for _, test := range []PlacementAction{
		{Kind: AddPlacementAction, TargetBlockID: "bad", ActivityID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"},
		{Kind: ReplacePlacementAction, PlacementID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd"},
		{Kind: MovePlacementAction, PlacementID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", TargetBlockID: "bad"},
		{Kind: RemovePlacementAction},
		{Kind: MoveBlockUpAction, BlockID: "bad"},
		{Kind: MovePlacementDownAction, PlacementID: "bad"},
		{Kind: "unknown"},
	} {
		if _, err := planner.ApplyPlacementAction(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 7, input, test); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("action %+v error=%v, want invalid input", test, err)
		}
	}
	_, err = planner.ApplyPlacementAction(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 7, input, PlacementAction{
		Kind: MoveBlockDownAction, BlockID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
	})
	if err != nil || store.action.Kind != MoveBlockDownAction || store.action.BlockID != "cccccccc-cccc-4ccc-8ccc-cccccccccccc" {
		t.Fatalf("block reorder action error=%v store=%+v", err, store)
	}
	_, err = planner.ApplyPlacementAction(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 7, input, PlacementAction{
		Kind: MovePlacementUpAction, PlacementID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
	})
	if err != nil || store.action.Kind != MovePlacementUpAction || store.action.PlacementID != "dddddddd-dddd-4ddd-8ddd-dddddddddddd" {
		t.Fatalf("placement reorder action error=%v store=%+v", err, store)
	}
}

func TestAddBlockPlacementActionTargetsOnlyANewSubmittedBlock(t *testing.T) {
	store := &fakeStore{item: Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	planner := testPlanner(t, store)
	position := 1
	input := Input{Title: "Entered plan", Blocks: []BlockInput{
		{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", Name: "Saved block"},
		{Name: " New activity block ", Notes: " Retained attempt "},
	}}
	action := PlacementAction{Kind: AddBlockPlacementAction, ActivityID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", NewBlockPosition: &position}
	if _, err := planner.ApplyPlacementAction(context.Background(), owner, store.item.ID, 4, input, action); err != nil {
		t.Fatalf("ApplyPlacementAction() error = %v", err)
	}
	if store.action.NewBlockPosition == nil || *store.action.NewBlockPosition != 1 || store.input.Blocks[1].Name != "New activity block" || store.input.Blocks[1].Notes != "Retained attempt" {
		t.Fatalf("stored action/input = %+v / %+v", store.action, store.input)
	}
	for _, invalid := range []PlacementAction{
		{Kind: AddBlockPlacementAction, ActivityID: action.ActivityID},
		{Kind: AddBlockPlacementAction, ActivityID: action.ActivityID, NewBlockPosition: intPointerForPlannerTest(0)},
		{Kind: AddBlockPlacementAction, NewBlockPosition: &position},
		{Kind: AddBlockPlacementAction, ActivityID: action.ActivityID, NewBlockPosition: intPointerForPlannerTest(2)},
	} {
		if _, err := planner.ApplyPlacementAction(context.Background(), owner, store.item.ID, 4, input, invalid); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("action %+v error = %v, want invalid input", invalid, err)
		}
	}
}

func TestRecoveryDraftRetainsCombinedBlockAndActivityAttempt(t *testing.T) {
	store := &fakeStore{}
	planner := testPlanner(t, store)
	position := 1
	snapshot := Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", OwnerID: ownerID, Revision: 3, Title: "Current", Blocks: []Block{{ID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", Name: "Arrival"}}}
	input := Input{Title: "Entered", Blocks: []BlockInput{{ID: snapshot.Blocks[0].ID, Name: "Arrival edited"}, {Name: "Main game", Notes: "Keep this"}}}
	action := PlacementAction{Kind: AddBlockPlacementAction, ActivityID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", NewBlockPosition: &position}
	draft, err := planner.SaveRecoveryDraft(context.Background(), owner, snapshot.ID, snapshot.Revision, snapshot, input, action, false)
	if err != nil || draft.Action.NewBlockPosition == nil || *draft.Action.NewBlockPosition != 1 || draft.Action.ActivityID != action.ActivityID || len(draft.Plan.Blocks) != 2 || draft.Plan.Blocks[1].Name != "Main game" || draft.Plan.Blocks[1].Notes != "Keep this" {
		t.Fatalf("SaveRecoveryDraft() = %+v, error = %v", draft, err)
	}
}

func intPointerForPlannerTest(value int) *int { return &value }

func TestArchivedConflictIsAStaleConflict(t *testing.T) {
	if !errors.Is(ErrArchivedConflict, ErrConflict) {
		t.Fatal("ErrArchivedConflict does not preserve the stale-conflict classification")
	}
}

func TestRecoveryDraftPreservesSnapshotsAndAppliesSubmittedMove(t *testing.T) {
	store := &fakeStore{}
	planner := testPlanner(t, store)
	blockOne, blockTwo := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	placementID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	snapshot := Session{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", OwnerID: ownerID, Revision: 4, Title: "Original", Blocks: []Block{
		{ID: blockOne, Name: "Arrival", Placements: []Placement{{ID: placementID, Title: "Copied title", ContentMarkdown: "Exact copied instructions", Progressions: []PlacementProgression{{Title: "Harder", ContentMarkdown: "Exact progression"}}}}},
		{ID: blockTwo, Name: "Warmup"},
	}}
	duration := 75
	input := Input{Title: "Submitted title", Blocks: []BlockInput{
		{ID: blockOne, Name: "Arrival edited", Placements: []PlacementInput{{ID: placementID, LocalNotes: "Submitted note", DurationSeconds: &duration}}},
		{ID: blockTwo, Name: "Warmup edited"},
	}}
	draft, err := planner.SaveRecoveryDraft(context.Background(), owner, snapshot.ID, 4, snapshot, input, PlacementAction{Kind: MovePlacementAction, PlacementID: placementID, TargetBlockID: blockTwo}, false)
	if err != nil {
		t.Fatalf("SaveRecoveryDraft() error = %v", err)
	}
	if draft.ID == "" || store.item.Title != "Submitted title" || len(store.item.Blocks[0].Placements) != 0 || len(store.item.Blocks[1].Placements) != 1 {
		t.Fatalf("recovered plan = %+v", store.item)
	}
	got := store.item.Blocks[1].Placements[0]
	if got.Title != "Copied title" || got.ContentMarkdown != "Exact copied instructions" || got.LocalNotes != "Submitted note" || got.DurationSeconds == nil || *got.DurationSeconds != 75 || len(got.Progressions) != 1 || got.Progressions[0].ContentMarkdown != "Exact progression" {
		t.Fatalf("recovered placement = %+v", got)
	}
}

func TestRecoveryDraftMoveToRemovedTargetRetainsPlacement(t *testing.T) {
	store := &fakeStore{err: ErrConflict}
	planner := testPlanner(t, store)
	blockOne, removedTarget := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	placementID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	snapshot := Session{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", OwnerID: ownerID, Revision: 8, Title: "Original", Blocks: []Block{
		{ID: blockOne, Name: "Arrival", Placements: []Placement{{ID: placementID, Title: "Copied title", ContentMarkdown: "Exact copied instructions", LocalNotes: "Original note", Progressions: []PlacementProgression{{Title: "Harder", ContentMarkdown: "Exact progression"}}}}},
		{ID: removedTarget, Name: "Removed target"},
	}}
	duration := 45
	input := Input{Title: "Submitted title", Blocks: []BlockInput{{ID: blockOne, Name: "Arrival", Placements: []PlacementInput{{ID: placementID, LocalNotes: "Submitted note", DurationSeconds: &duration}}}}}
	action := PlacementAction{Kind: MovePlacementAction, PlacementID: placementID, TargetBlockID: removedTarget}
	if _, err := planner.ApplyPlacementAction(context.Background(), owner, snapshot.ID, 8, input, action); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale move error = %v, want conflict", err)
	}
	store.err = nil
	_, err := planner.SaveRecoveryDraft(context.Background(), owner, snapshot.ID, 8, snapshot, input, action, false)
	if err != nil {
		t.Fatalf("SaveRecoveryDraft() error = %v", err)
	}
	if len(store.item.Blocks) != 1 || len(store.item.Blocks[0].Placements) != 1 {
		t.Fatalf("recovered plan lost placement: %+v", store.item)
	}
	got := store.item.Blocks[0].Placements[0]
	if got.ID != placementID || got.ContentMarkdown != "Exact copied instructions" || got.LocalNotes != "Submitted note" || got.DurationSeconds == nil || *got.DurationSeconds != 45 || len(got.Progressions) != 1 {
		t.Fatalf("retained placement = %+v", got)
	}
}

func TestSummarizeTimingExamples(t *testing.T) {
	seconds := func(value int) *int { return &value }
	tenShort := make([]Placement, 10)
	for i := range tenShort {
		tenShort[i].DurationSeconds = seconds(30)
	}
	tests := []struct {
		name            string
		item            Session
		has, complete   bool
		total, warnings int
	}{
		{name: "untimed session", item: Session{Blocks: []Block{{Name: "Open"}}}, complete: false},
		{name: "ten short activities", item: Session{Blocks: []Block{{Placements: tenShort}}}, has: true, complete: true, total: 300},
		{name: "block budget counted once", item: Session{Blocks: []Block{{AllocationSeconds: seconds(600), Placements: []Placement{{DurationSeconds: seconds(200)}, {DurationSeconds: seconds(400)}}}}}, has: true, complete: true, total: 600},
		{name: "block mismatch warns but uses budget", item: Session{Blocks: []Block{{AllocationSeconds: seconds(300), Placements: []Placement{{DurationSeconds: seconds(200)}, {DurationSeconds: seconds(200)}}}}}, has: true, complete: true, total: 300, warnings: 1},
		{name: "partial total", item: Session{AllocationSeconds: seconds(900), Blocks: []Block{{Placements: []Placement{{DurationSeconds: seconds(120)}, {}}}}}, has: true, complete: false, total: 120, warnings: 2},
		{name: "session mismatch", item: Session{AllocationSeconds: seconds(900), Blocks: []Block{{AllocationSeconds: seconds(600)}}}, has: true, complete: true, total: 600, warnings: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := SummarizeTiming(test.item)
			if got.HasTiming != test.has || got.Complete != test.complete || got.TotalSeconds != test.total || len(got.Warnings) != test.warnings {
				t.Fatalf("SummarizeTiming() = %+v", got)
			}
		})
	}
}

func TestTimingValidationAllowsInconsistentPlansAndRejectsMalformedRanges(t *testing.T) {
	store := &fakeStore{}
	planner := testPlanner(t, store)
	sessionBudget, blockBudget, placementDuration := 300, 200, 180
	input := Input{Title: "Valid mismatch", AllocationSeconds: &sessionBudget, Blocks: []BlockInput{{Name: "Warmup", AllocationSeconds: &blockBudget}}}
	if _, err := planner.Create(context.Background(), owner, input); err != nil {
		t.Fatalf("valid inconsistent timing was rejected: %v", err)
	}
	input.Blocks[0].Placements = []PlacementInput{{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", DurationSeconds: &placementDuration}}
	input.Blocks[0].ID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err := planner.Update(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 1, input); err != nil {
		t.Fatalf("valid placement seconds were rejected: %v", err)
	}
	bad := MaxTimingSeconds + 1
	input.AllocationSeconds = &bad
	if _, err := planner.Update(context.Background(), owner, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", 1, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("out-of-range timing error = %v", err)
	}
}
