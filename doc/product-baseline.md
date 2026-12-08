# Curu product baseline

This document records the accepted product boundaries for Curu. The detailed backlog and provenance remain in [`roadmap.md`](../roadmap.md); the architecture contract is in [`implementation-design.md`](implementation-design.md). The statements below describe intended post-integration behavior, not current application capability. Curu is a fresh implementation. The old prototype is an excluded thought experiment and is not an implementation or compatibility source.

## Purpose and users

Curu helps a coach or individual maintain reusable activities, assemble and adapt a practical session, consult it on the field, and reuse the result. Rugby is the first concrete use case, while neutral concepts keep the core useful beyond one sport. The MVP serves one owner; collaboration, public signup, organization administration, and multi-tenancy are outside this baseline.

## Core information model

- A session has a title, optional date, intent, and group/context text.
- A session contains ordered, named, freeform blocks. A block can have intent, notes, an observation lens, an optional time allocation, and zero or more ordered activity placements. There is no required stage sequence, stage enum, or recursive grouping.
- Adding an activity to a session copies its usable content, including progression guidance, recommendations, and source provenance into the placement. The saved plan does not depend on a later library lookup. Library edits or archive actions cannot rewrite or break a placement.
- A placement owns local notes and an optional duration. Replacing its source-derived content retains those fields and explicitly warns that the old notes may need review. Moving a placement keeps its properties; block properties stay with the block.
- Cloning a session creates independent content and clears its date. Dates remain optional and no date prompt is required.

Activities are maintained live through the application. They use metadata, optional classification, and labeled Markdown coaching content. Chris's active-MVP decision places progression guidance in that Markdown instead of separate progression fields. The current separate progression implementation is to be corrected under CURU-036; the decision does not claim that source or schema has already changed. Activities, sessions, and templates can be archived and restored; permanent deletion and revision-history browsers are not MVP features.

Templates reuse independent session content under the delivered [`template-field-policy.md`](template-field-policy.md). Reusable structure, intent, observation focus, timing defaults, copied activity content including progression guidance, and provenance copy independently. Date, group/context, block notes, and placement-local notes are occurrence-specific and clear. CURU-010 implements authoring-side conversion and CURU-027 implements instantiation without inheritance, prompting, or library refresh. CURU-036 will reconcile the field map with the revised progression model.

## Planning and editing behavior

Edits use explicit saves with visible saved, unsaved, validation, and error feedback. Structural actions must not silently discard entered form data. Atomic revision checks reject stale changes rather than overwriting newer work. Submitted stale content remains available, can be saved as a separate recoverable owner-scoped draft, and is never merged or applied automatically.

Durations are integer seconds. A block is counted once: use its explicit allocation when present, otherwise show the complete or partial sum of placement durations. Untimed content is unknown rather than zero. Missing or inconsistent allocations produce non-blocking warnings; a coach may save a valid plan without timeboxes or repeated confirmation.

## On-field experience

Phone reading is a primary experience, separate from editing. It presents a compact block outline, expands copied instructions while retaining position and context, and keeps direct access to any part of the plan. The growing plan remains visible during editing, and direct editing is reachable from anywhere in it. The supplied mockup informs compactness, context, and touch use but does not prescribe a theme, stage wizard, or exact visual design.

A representative plan may contain an arrival runway with two or three activities, a dynamic warmup with roughly ten short activities, three to five main blocks, a game or constraint game, reflection and cheer, and cooldown/stretch. This is an acceptance example, not a mandatory sequence; arrival activities need not all run sequentially.

## Product and delivery boundaries

Curu is a Go modular monolith using GORM with an external PostgreSQL database, explicit schema migrations, server-rendered HTML with HTMX, and minimal JavaScript. It is expected to run behind a gateway on the public internet, probably on AWS initially, without embedding a cloud provider into the application.

The gateway and delivery platform own TLS, network exposure, third-party login, browser session/logout behavior, infrastructure provisioning, database service operation, backup scheduling/retention, and restore execution. Curu owns its schema migrations, initialization, data meaning, compatibility requirements, and post-restore verification.

Curu accepts a signed JWT access token intended for it, validates that token under the deployment's configured access-token profile, maps a stable external identity to an internal principal, and applies application authorization. A suitable existing access token does not require a bespoke Curu type or gateway reissuance. Curu does not trust arbitrary identity headers, accept an ID token as an access token, or treat any cryptographically valid JWT as permission to access the owner dataset. The provider-neutral CURU-014 contract for token transport, profile validation, key rotation, owner binding, authorization, browser security, proxy trust, expiration, logout, and data-service operations is in [`integration-contract.md`](integration-contract.md). CURU-015 implements standard-profile authentication, CURU-020 implements exact single-owner mapping and deny-by-default authorization, and CURU-016 implements the shared browser/HTMX protection boundary.

Dataset initialization is explicit, atomic, versioned, and separate from startup, ordinary saves, recovery drafts, backup/restore, and disposable reset. The supplied `seedlib_main.go`, `seed_library.sql`, and `library-v2.md` are reference inputs, not prototype implementation. CURU-003 accounts for all 44 activities and 110 progressions in the bounded seed asset described in [`seed-library.md`](seed-library.md). Seed references may be adapted with bounded compatibility changes, but initialization never synchronizes later seed changes over a working library or performs blanket deletion.

Hosting, CI/CD promotion, operational scheduling, identity-provider provisioning, cloud database provisioning, rich CMS features, analytics, AI recommendations, media/calendar integrations, native apps, offline synchronization, automatic conflict merging, and the other non-goals listed in `roadmap.md` remain outside this baseline.
