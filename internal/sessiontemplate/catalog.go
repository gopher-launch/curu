// Package sessiontemplate implements reusable session-template authoring.
package sessiontemplate

import (
	"context"
	"errors"

	"github.com/gopher-launch/curu/internal/authorization"
	"github.com/gopher-launch/curu/internal/session"
)

// Store combines the proven session-shaped aggregate store with the one
// policy-specific session-to-template conversion transaction.
type Store interface {
	session.Store
	CreateTemplateFromSession(context.Context, string, string, int64, bool) (session.Session, error)
	CreateSessionFromTemplate(context.Context, string, string, int64, bool) (session.Session, error)
}

// Catalog exposes reusable-template authoring and deliberate conversion at the
// application boundary while the session planner remains template-unaware.
type Catalog struct {
	store   Store
	planner *session.Planner
	policy  authorization.Policy
}

func NewCatalog(store Store, policy authorization.Policy) (*Catalog, error) {
	if store == nil {
		return nil, errors.New("template store is required")
	}
	planner, err := session.NewPlanner(store, policy)
	if err != nil {
		return nil, err
	}
	return &Catalog{store: store, planner: planner, policy: policy}, nil
}

func (c *Catalog) SaveSession(ctx context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	id, err := authorization.NormalizeUUID(id)
	if err != nil {
		return session.Session{}, session.ErrNotFound
	}
	if err := c.policy.Authorize(principal, authorization.Mutate, principal.OwnerID); err != nil {
		return session.Session{}, err
	}
	if revision < 1 {
		return session.Session{}, session.ValidationErrors{"revision": "Reload this session before saving it as a template."}
	}
	return c.store.CreateTemplateFromSession(ctx, principal.OwnerID, id, revision, archived)
}

// Instantiate creates a new occurrence from one deliberately selected current
// or archived template. The store owns the atomic deep-copy transaction.
func (c *Catalog) Instantiate(ctx context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	id, err := authorization.NormalizeUUID(id)
	if err != nil {
		return session.Session{}, session.ErrNotFound
	}
	if err := c.policy.Authorize(principal, authorization.Mutate, principal.OwnerID); err != nil {
		return session.Session{}, err
	}
	if revision < 1 {
		return session.Session{}, session.ValidationErrors{"revision": "Reload this template before creating a session."}
	}
	return c.store.CreateSessionFromTemplate(ctx, principal.OwnerID, id, revision, archived)
}

func (c *Catalog) List(ctx context.Context, principal authorization.Principal, archived bool) ([]session.Summary, error) {
	return c.planner.List(ctx, principal, archived)
}
func (c *Catalog) Detail(ctx context.Context, principal authorization.Principal, id string, archived bool) (session.Session, error) {
	return c.planner.Detail(ctx, principal, id, archived)
}
func (c *Catalog) Update(ctx context.Context, principal authorization.Principal, id string, revision int64, input session.Input) (session.Session, error) {
	return c.planner.Update(ctx, principal, id, revision, reusableInput(input))
}
func (c *Catalog) Archive(ctx context.Context, principal authorization.Principal, id string, revision int64, archived bool) (session.Session, error) {
	return c.planner.Archive(ctx, principal, id, revision, archived)
}
func (c *Catalog) ApplyPlacementAction(ctx context.Context, principal authorization.Principal, id string, revision int64, input session.Input, action session.PlacementAction) (session.Session, error) {
	return c.planner.ApplyPlacementAction(ctx, principal, id, revision, reusableInput(input), action)
}
func (c *Catalog) SaveRecoveryDraft(ctx context.Context, principal authorization.Principal, id string, revision int64, snapshot session.Session, input session.Input, action session.PlacementAction, archived bool) (session.RecoveryDraft, error) {
	return c.planner.SaveRecoveryDraft(ctx, principal, id, revision, snapshot, reusableInput(input), action, archived)
}
func (c *Catalog) ListRecoveryDrafts(ctx context.Context, principal authorization.Principal) ([]session.RecoveryDraftSummary, error) {
	return c.planner.ListRecoveryDrafts(ctx, principal)
}
func (c *Catalog) RecoveryDraft(ctx context.Context, principal authorization.Principal, id string) (session.RecoveryDraft, error) {
	return c.planner.RecoveryDraft(ctx, principal, id)
}
func (c *Catalog) DiscardRecoveryDraft(ctx context.Context, principal authorization.Principal, id string) error {
	return c.planner.DiscardRecoveryDraft(ctx, principal, id)
}

func reusableInput(input session.Input) session.Input {
	input.Date = nil
	input.GroupContext = ""
	for i := range input.Blocks {
		input.Blocks[i].Notes = ""
		for j := range input.Blocks[i].Placements {
			input.Blocks[i].Placements[j].LocalNotes = ""
		}
	}
	return input
}
