ALTER TABLE curu.sessions
    ADD COLUMN aggregate_kind text NOT NULL DEFAULT 'session'
        CHECK (aggregate_kind IN ('session', 'template'));

DROP INDEX curu.sessions_owner_current_idx;
DROP INDEX curu.sessions_owner_archived_idx;

CREATE INDEX sessions_owner_current_idx
    ON curu.sessions (owner_id, aggregate_kind, session_date, title, id)
    WHERE archived_at IS NULL;
CREATE INDEX sessions_owner_archived_idx
    ON curu.sessions (owner_id, aggregate_kind, archived_at DESC, id)
    WHERE archived_at IS NOT NULL;

ALTER TABLE curu.session_recovery_drafts
    ADD COLUMN aggregate_kind text NOT NULL DEFAULT 'session'
        CHECK (aggregate_kind IN ('session', 'template'));

DROP INDEX curu.session_recovery_drafts_owner_updated_idx;
CREATE INDEX session_recovery_drafts_owner_updated_idx
    ON curu.session_recovery_drafts (owner_id, aggregate_kind, updated_at DESC, id);
