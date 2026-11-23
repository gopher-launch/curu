package sessiontemplate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gopher-launch/curu/internal/authorization"
	"github.com/gopher-launch/curu/internal/session"
)

const ownerID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

type fakeStore struct {
	session.Store
	input     session.Input
	item      session.Session
	id        string
	revision  int64
	archived  bool
	operation string
}

func (s *fakeStore) CreateTemplateFromSession(_ context.Context, _ string, id string, revision int64, archived bool) (session.Session, error) {
	s.operation, s.id, s.revision, s.archived = "save", id, revision, archived
	return s.item, nil
}
func (s *fakeStore) CreateSessionFromTemplate(_ context.Context, _ string, id string, revision int64, archived bool) (session.Session, error) {
	s.operation, s.id, s.revision, s.archived = "instantiate", id, revision, archived
	return s.item, nil
}
func (s *fakeStore) Update(_ context.Context, _, _ string, _ int64, input session.Input) (session.Session, error) {
	s.input = input
	return s.item, nil
}

func TestInstantiateIsOwnerAuthorizedAndRevisionChecked(t *testing.T) {
	store := &fakeStore{item: session.Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	catalog := testCatalog(t, store)
	principal := authorization.Principal{OwnerID: ownerID}
	id := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err := catalog.Instantiate(context.Background(), principal, id, 7, true); err != nil || store.operation != "instantiate" || store.id != id || store.revision != 7 || !store.archived {
		t.Fatalf("Instantiate() error=%v store=%+v", err, store)
	}
	if _, err := catalog.Instantiate(context.Background(), principal, id, 0, false); !errors.Is(err, session.ErrInvalidInput) {
		t.Fatalf("invalid revision error = %v", err)
	}
	if _, err := catalog.Instantiate(context.Background(), authorization.Principal{OwnerID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd"}, id, 7, false); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("other owner error = %v", err)
	}
}

func testCatalog(t *testing.T, store Store) *Catalog {
	t.Helper()
	policy, err := authorization.NewPolicy(authorization.ExternalIdentity{Issuer: "https://issuer.example", Subject: "coach"}, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := NewCatalog(store, policy)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestSaveSessionIsOwnerAuthorizedAndRevisionChecked(t *testing.T) {
	store := &fakeStore{item: session.Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	catalog := testCatalog(t, store)
	principal := authorization.Principal{OwnerID: ownerID}
	id := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err := catalog.SaveSession(context.Background(), principal, id, 7, true); err != nil || store.id != id || store.revision != 7 || !store.archived {
		t.Fatalf("SaveSession() error=%v store=%+v", err, store)
	}
	if _, err := catalog.SaveSession(context.Background(), principal, id, 0, false); !errors.Is(err, session.ErrInvalidInput) {
		t.Fatalf("invalid revision error = %v", err)
	}
	if _, err := catalog.SaveSession(context.Background(), authorization.Principal{OwnerID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd"}, id, 7, false); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("other owner error = %v", err)
	}
}

func TestUpdateClearsOccurrenceFields(t *testing.T) {
	store := &fakeStore{item: session.Session{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}
	catalog := testCatalog(t, store)
	date := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	input := session.Input{Title: "Reusable", Date: &date, GroupContext: "U12", Blocks: []session.BlockInput{{ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Name: "Main", Notes: "Wet pitch", Placements: []session.PlacementInput{{ID: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", LocalNotes: "Pair Jamie"}}}}}
	_, err := catalog.Update(context.Background(), authorization.Principal{OwnerID: ownerID}, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", 1, input)
	if err != nil {
		t.Fatal(err)
	}
	if store.input.Date != nil || store.input.GroupContext != "" || store.input.Blocks[0].Notes != "" || store.input.Blocks[0].Placements[0].LocalNotes != "" {
		t.Fatalf("occurrence fields retained: %+v", store.input)
	}
}
