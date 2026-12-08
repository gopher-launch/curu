package web

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gopher-launch/curu/internal/activity"
	"github.com/gopher-launch/curu/internal/authorization"
	"github.com/gopher-launch/curu/internal/session"
)

func (h *handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	h.listTemplateState(w, r, false)
}
func (h *handler) listArchivedTemplates(w http.ResponseWriter, r *http.Request) {
	h.listTemplateState(w, r, true)
}

func (h *handler) listTemplateState(w http.ResponseWriter, r *http.Request, archived bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	items, err := h.sessionTemplates.List(r.Context(), principal, archived)
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "list templates", err)
		return
	}
	views := make([]sessionSummaryView, len(items))
	for i, item := range items {
		views[i] = sessionSummaryView{ID: item.ID, Title: item.Title}
	}
	title := "Templates · Curu"
	if archived {
		title = "Archived templates · Curu"
	}
	h.render(w, "template-list", sessionListData{pageData: h.page(r, title), Sessions: views, Archived: archived, Template: true})
}

func (h *handler) saveCurrentSessionAsTemplate(w http.ResponseWriter, r *http.Request) {
	h.saveSessionAsTemplate(w, r, false)
}
func (h *handler) saveArchivedSessionAsTemplate(w http.ResponseWriter, r *http.Request) {
	h.saveSessionAsTemplate(w, r, true)
}
func (h *handler) saveSessionAsTemplate(w http.ResponseWriter, r *http.Request, archived bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	revision, ok := h.parseActionRevision(w, r)
	if !ok {
		return
	}
	item, err := h.sessionTemplates.SaveSession(r.Context(), principal, r.PathValue("id"), revision, archived)
	if errors.Is(err, session.ErrConflict) {
		http.Error(w, "The session changed. Reload it before saving a template.", http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "save session as template", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/templates/"+item.ID+"/edit?created=1", http.StatusSeeOther)
}

func (h *handler) instantiateCurrentTemplate(w http.ResponseWriter, r *http.Request) {
	h.instantiateTemplate(w, r, false)
}

func (h *handler) instantiateArchivedTemplate(w http.ResponseWriter, r *http.Request) {
	h.instantiateTemplate(w, r, true)
}

func (h *handler) instantiateTemplate(w http.ResponseWriter, r *http.Request, archived bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	revision, ok := h.parseActionRevision(w, r)
	if !ok {
		return
	}
	item, err := h.sessionTemplates.Instantiate(r.Context(), principal, r.PathValue("id"), revision, archived)
	if errors.Is(err, session.ErrConflict) {
		http.Error(w, "The template changed. Reload it before creating a session.", http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "instantiate template", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/sessions/"+item.ID+"/edit?instantiated=1", http.StatusSeeOther)
}

func (h *handler) templateDetail(w http.ResponseWriter, r *http.Request) {
	h.templateDetailState(w, r, false)
}
func (h *handler) archivedTemplateDetail(w http.ResponseWriter, r *http.Request) {
	h.templateDetailState(w, r, true)
}
func (h *handler) templateDetailState(w http.ResponseWriter, r *http.Request, archived bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	item, err := h.sessionTemplates.Detail(r.Context(), principal, r.PathValue("id"), archived)
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "read template", err)
		return
	}
	data, err := h.sessionDetailDataFromItem(r, item, archived)
	if err != nil {
		h.serverError(w, "render template", err)
		return
	}
	data.Template = true
	h.render(w, "template-detail", data)
}

func (h *handler) editTemplate(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	item, err := h.sessionTemplates.Detail(r.Context(), principal, r.PathValue("id"), false)
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "read template editor", err)
		return
	}
	data := sessionFormFromItem(h.page(r, "Edit "+item.Title+" · Curu"), item)
	data.Template, data.BasePath, data.Heading, data.Action = true, "/templates", "Edit template", "/templates/"+item.ID
	activities, err := h.sessionEditorActivities(r.Context(), principal)
	if err != nil {
		h.serverError(w, "list activities for template editor", err)
		return
	}
	data.Activities, data.HasMore = pageActivityViews(activities)
	if data.HasMore {
		data.NextOffset = sessionActivityPageSize
	}
	if r.URL.Query().Get("created") == "1" {
		data.Status = "Template created as an independent reusable copy."
	}
	if r.URL.Query().Get("saved") == "1" {
		data.Status = "Saved."
	}
	if action := r.URL.Query().Get("placement"); action != "" {
		data.Status = "Template structure and reusable content saved."
	}
	h.render(w, "session-form", data)
}

func (h *handler) parseTemplateForm(w http.ResponseWriter, r *http.Request, heading, action string) (session.Input, sessionFormData, bool) {
	input, data, ok := h.parseSessionForm(w, r, heading, action, "Save changes")
	data.Template, data.BasePath = true, "/templates"
	input.Date, input.GroupContext = nil, ""
	for i := range input.Blocks {
		input.Blocks[i].Notes = ""
		for j := range input.Blocks[i].Placements {
			input.Blocks[i].Placements[j].LocalNotes = ""
		}
	}
	return input, data, ok
}

func (h *handler) updateTemplate(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	id := r.PathValue("id")
	input, data, ok := h.parseTemplateForm(w, r, "Edit template", "/templates/"+id)
	if !ok {
		return
	}
	data.ID = id
	revision, err := strconv.ParseInt(data.Revision, 10, 64)
	if err != nil || revision < 1 {
		data.ErrorSummary = "This editor has an invalid revision. Reload the template before saving."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	item, err := h.sessionTemplates.Update(r.Context(), principal, id, revision, input)
	if errors.Is(err, session.ErrInvalidInput) {
		data.ErrorSummary = "Fix the invalid values and save again."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	if errors.Is(err, session.ErrArchivedConflict) {
		data.ErrorSummary = "This template was archived after you opened the editor. Your submitted reusable content remains below."
		data.Conflict, data.CurrentURL, data.RecoveryArchived = true, "/templates/"+id+"/archived", true
		h.renderStatus(w, "session-form", data, http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrConflict) {
		data.ErrorSummary = "A newer revision exists. Your submitted reusable content remains below."
		data.Conflict, data.CurrentURL = true, "/templates/"+id+"/edit"
		h.renderStatus(w, "session-form", data, http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "update template", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/templates/"+item.ID+"/edit?saved=1", http.StatusSeeOther)
}

func (h *handler) changeTemplatePlacements(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	id := r.PathValue("id")
	input, data, ok := h.parseTemplateForm(w, r, "Edit template", "/templates/"+id)
	if !ok {
		return
	}
	data.ID = id
	activities, listErr := h.sessionEditorActivities(r.Context(), principal)
	if listErr != nil {
		h.serverError(w, "list activities for submitted template editor", listErr)
		return
	}
	data.Activities, data.HasMore = pageActivityViews(activities)
	if data.HasMore {
		data.NextOffset = sessionActivityPageSize
	}
	revision, err := strconv.ParseInt(data.Revision, 10, 64)
	if err != nil || revision < 1 {
		data.ErrorSummary = "Reload the template before changing reusable content."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	action := placementActionFromRequest(r)
	if action.Kind == session.AddBlockPlacementAction {
		data.ErrorSummary = "Save a new reusable block before adding an activity to it."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	item, err := h.sessionTemplates.ApplyPlacementAction(r.Context(), principal, id, revision, input, action)
	if errors.Is(err, session.ErrInvalidInput) {
		data.ErrorSummary = "Choose a valid action. Your entered template remains below."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	if errors.Is(err, session.ErrArchivedConflict) || errors.Is(err, session.ErrConflict) {
		data.ErrorSummary = "The template changed. Your entered reusable content remains below; no structural action was applied."
		data.Conflict, data.CurrentURL = true, "/templates/"+id+"/edit"
		if errors.Is(err, session.ErrArchivedConflict) {
			data.CurrentURL, data.RecoveryArchived = "/templates/"+id+"/archived", true
		}
		setRecoveryAction(&data, action)
		h.renderStatus(w, "session-form", data, http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrNotFound) || errors.Is(err, activity.ErrNotFound) {
		data.ErrorSummary = "The selected activity or template item is no longer available."
		h.renderStatus(w, "session-form", data, http.StatusConflict)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "change template placements", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/templates/"+item.ID+"/edit?placement=saved", http.StatusSeeOther)
}

func placementActionFromRequest(r *http.Request) session.PlacementAction {
	action := session.PlacementAction{Kind: session.PlacementActionKind(r.PostForm.Get("placement_action")), PlacementID: r.PostForm.Get("placement_id"), TargetBlockID: r.PostForm.Get("target_block_id"), ActivityID: r.PostForm.Get("activity_id")}
	fields := []struct {
		name   string
		kind   session.PlacementActionKind
		target string
	}{{"add_to_block", session.AddPlacementAction, "target"}, {"add_to_new_block", session.AddBlockPlacementAction, "new-block"}, {"replace_placement", session.ReplacePlacementAction, "placement"}, {"move_placement", session.MovePlacementAction, "move"}, {"remove_placement", session.RemovePlacementAction, "placement"}, {"move_block_up", session.MoveBlockUpAction, "block"}, {"move_block_down", session.MoveBlockDownAction, "block"}, {"move_placement_up", session.MovePlacementUpAction, "placement"}, {"move_placement_down", session.MovePlacementDownAction, "placement"}}
	set := action.Kind != ""
	for _, field := range fields {
		if id := r.PostForm.Get(field.name); id != "" {
			if set {
				action.Kind = "multiple"
				continue
			}
			set = true
			action.Kind = field.kind
			switch field.target {
			case "block":
				action.BlockID = id
			case "target":
				action.TargetBlockID = id
			case "move":
				action.PlacementID = id
				action.TargetBlockID = r.PostForm.Get("move_target_" + id)
			case "new-block":
				if position, err := strconv.Atoi(id); err == nil {
					action.NewBlockPosition = &position
				}
			default:
				action.PlacementID = id
			}
		}
	}
	return action
}

func (h *handler) archiveTemplate(w http.ResponseWriter, r *http.Request) {
	h.changeTemplateArchiveState(w, r, true)
}
func (h *handler) restoreTemplate(w http.ResponseWriter, r *http.Request) {
	h.changeTemplateArchiveState(w, r, false)
}
func (h *handler) changeTemplateArchiveState(w http.ResponseWriter, r *http.Request, archived bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	revision, ok := h.parseActionRevision(w, r)
	if !ok {
		return
	}
	item, err := h.sessionTemplates.Archive(r.Context(), principal, r.PathValue("id"), revision, archived)
	if errors.Is(err, session.ErrConflict) {
		http.Error(w, "The template changed. Reload it before trying again.", http.StatusConflict)
		return
	}
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "change template archive state", err)
		return
	}
	target := "/templates/" + item.ID
	if archived {
		target += "/archived"
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *handler) saveTemplateRecoveryDraft(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	id := r.PathValue("id")
	input, data, ok := h.parseTemplateForm(w, r, "Conflicting template", "/templates/"+id+"/recovery-draft")
	if !ok {
		return
	}
	data.ID, data.Conflict = id, true
	archived := r.PostForm.Get("recovery_archived") == "true"
	data.RecoveryArchived = archived
	data.CurrentURL = "/templates/" + id + "/edit"
	if archived {
		data.CurrentURL = "/templates/" + id + "/archived"
	}
	revision, revErr := strconv.ParseInt(data.Revision, 10, 64)
	decoded, decodeErr := base64.RawURLEncoding.DecodeString(r.PostForm.Get("recovery_snapshot"))
	var snapshot session.Session
	if revErr != nil || revision < 1 || decodeErr != nil || len(decoded) > 1<<20 || json.Unmarshal(decoded, &snapshot) != nil {
		data.ErrorSummary = "This recovery copy cannot be verified. Your entered reusable content remains below."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	action := recoveryActionFromForm(r)
	setRecoveryAction(&data, action)
	draft, err := h.sessionTemplates.SaveRecoveryDraft(r.Context(), principal, id, revision, snapshot, input, action, archived)
	if errors.Is(err, session.ErrInvalidInput) {
		data.ErrorSummary = "The recovery copy is invalid or too large. Your entered reusable content remains below."
		h.renderStatus(w, "session-form", data, http.StatusUnprocessableEntity)
		return
	}
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		data.ErrorSummary = "The recovery copy was not saved. Your entered reusable content remains below."
		h.renderStatus(w, "session-form", data, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/template-recovery-drafts/"+draft.ID+"?saved=1", http.StatusSeeOther)
}

func (h *handler) listTemplateRecoveryDrafts(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	items, err := h.sessionTemplates.ListRecoveryDrafts(r.Context(), principal)
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "list template recovery drafts", err)
		return
	}
	views := make([]sessionRecoveryDraftSummaryView, len(items))
	for i, item := range items {
		views[i] = sessionRecoveryDraftSummaryView{ID: item.ID, Title: item.Title, Updated: item.UpdatedAt.Format("2006-01-02 15:04 UTC")}
	}
	h.render(w, "template-recovery-draft-list", sessionRecoveryDraftListData{pageData: h.page(r, "Template recovery copies · Curu"), Drafts: views})
}

func (h *handler) templateRecoveryDraft(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	draft, err := h.sessionTemplates.RecoveryDraft(r.Context(), principal, r.PathValue("id"))
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "read template recovery draft", err)
		return
	}
	detail, err := h.sessionDetailDataFromItem(r, draft.Plan, false)
	if err != nil {
		h.serverError(w, "render template recovery draft", err)
		return
	}
	detail.Template = true
	current := "/templates/" + draft.SessionID + "/edit"
	if draft.CurrentArchived {
		current = "/templates/" + draft.SessionID + "/archived"
	}
	h.render(w, "template-recovery-draft", sessionRecoveryDraftData{sessionDetailData: detail, DraftID: draft.ID, ActionDescription: describeRecoveryAction(draft), CurrentURL: current})
}

func (h *handler) discardTemplateRecoveryDraft(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.rejectInput(w, http.StatusBadRequest)
		return
	}
	err := h.sessionTemplates.DiscardRecoveryDraft(r.Context(), principal, r.PathValue("id"))
	if errors.Is(err, session.ErrNotFound) {
		h.notFound(w, r)
		return
	}
	if errors.Is(err, authorization.ErrDenied) {
		h.deny(w, r, http.StatusForbidden, "authorization_denied")
		return
	}
	if err != nil {
		h.serverError(w, "discard template recovery draft", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/template-recovery-drafts", http.StatusSeeOther)
}
