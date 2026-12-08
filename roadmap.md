---
version: 1
project: curu
updated: 2026-12-08
---

# Curu product roadmap

## Roadmap status and source

This is the active MVP application backlog. The original roadmap was prepared from `curu-product-roadmap-draft.md` (SHA-256 `e8d6131c6917840ae93e54c303057ce99bd9884b54ff2e8dda9a0ff31e2dc901`). Delivered application scope and task provenance live in `capabilities.md` and repository history. Delivered CURU-001 through CURU-032, CURU-E001 through CURU-E003, and CURU-F001 through CURU-F008 are removed as backlog entries; their IDs remain reserved and must not be reused. Deployment work remains in `deploy/roadmap.md`.

Chris has decided during active MVP development that separate progression fields/rows are not the correct activity model. Progression guidance belongs in Coaching content (Markdown). CURU-036 implements this deviation from the delivered model. The operator reports no remaining deployment or persistent user data beyond seeding; source and disposable fixtures still need honest migration, seed, snapshot, and recovery verification. The implementation design, template field map, and capabilities record describe the current separate-progression behavior until CURU-036 reconciles them.

Actual coaching acceptance remains Chris's observed decision. Delivery of the earlier CURU-012 evidence package did not accept the MVP. The November 23 operator findings are retained verbatim below as historical observations from the stated revision, not as claims about the current source.

## Product purpose and accepted baseline

Curu helps a coach or individual maintain reusable activities, assemble/adapt a practical session, consult it on the field, and reuse the plan. Rugby is the first concrete use case. Broader applicability shapes terminology without adding sports plugins, recursive development hierarchies or speculative audiences.

- One Go modular monolith, one external Postgres database, GORM with explicit migrations, server-rendered HTML/HTMX and minimal JavaScript.
- The application runs behind a gateway over public internet access, probably on AWS initially. Hosting, TLS, network exposure, identity-provider/gateway provisioning, database service and operational scheduling belong to the delivery/platform effort. Curu owns its interface contracts and data meaning/compatibility.
- MVP serves one owner. Curu accepts a trusted JWT and maps it to an internal authN/authZ model. Login/provider details stay outside application/domain logic.
- Session → ordered named blocks → zero or more ordered activity placements. No stage enum, mandatory sequence or recursive groups.
- Sessions support title, optional date, intent and group/context text. Blocks hold intent, notes, observation lens and optional allocation. Placements own copied activity content, local notes, optional duration and source provenance.
- Adding an activity copies its usable content; saved plans do not depend on future library lookups or historical library revisions. Library edits/archive cannot rewrite a plan. Plan edit history is outside MVP.
- Replacing an activity retains placement duration and local notes. Make source-content replacement explicit and flag that old notes may need review.
- Placements move between blocks with their own properties retained; block-specific properties remain on the block.
- Cloning a session copies independent content and clears its date. Date remains optional; a date prompt is not required.
- Live activity creation/editing is primary. Use metadata plus labeled Markdown coaching content. The current separate progression fields are an implementation to replace under CURU-036, not the accepted MVP authoring model. Archive/restore activities, sessions and templates; permanent deletion is deferred.
- Use explicit saves with visible saved/unsaved/error feedback. Structural actions must not silently discard unsaved inputs.
- Detect stale edits atomically. Preserve submitted work, offer a separate recoverable copy, then reload current truth deliberately. No automatic merge, silent overwrite or full edit-history requirement.
- Store durations in integer seconds. Missing or inconsistent planning allocations warn without blocking valid saves or demanding repeated confirmation. A coach may plan without timeboxes.
- Dedicated phone reading is the target. Expand instructions within a compact outline and preserve context/place. Keep the growing plan visible during editing; direct editing is available anywhere. The supplied mockup is a reference, not a mandatory theme/stage wizard.
- Template conversion deep-copies reusable structure, intent, observation focus, timing defaults, owned activity snapshots and provenance. Date, group/context, block notes and placement-local notes are occurrence-specific and clear. `doc/template-field-policy.md` records the delivered field map; CURU-036 will reconcile its progression entries with the revised MVP model.

Reference session: arrival runway with two or three activities; dynamic warmup with roughly ten short activities; three to five main activity blocks; a game/constraint game; reflection and cheer; cooldown/stretch. Not every arrival activity must run sequentially.

Timing semantics: count a block once, using its explicit allocation if supplied, otherwise a complete/partial sum of placement durations. Untimed content remains visibly unknown, not zero. Warn on uncertainty or budget mismatch without turning it into an obstacle to planning.

## JWT and authorization boundary

Accepted direction: the gateway handles third-party authentication and presents a signed token intended for Curu. Curu verifies it, maps a principal, then applies its own permissions. It does not accept arbitrary identity headers or treat any valid JWT as authority over the dataset.

The accepted CURU-014 contract in `doc/integration-contract.md` specifies:

- A deployment-selected access-token validation profile and dedicated Curu resource audience, plus configured trust for signing keys/rotation, issuer, algorithms and required lifetime checks. Prefer the standard OAuth JWT access-token profile; a suitable existing token may be forwarded without a custom Curu type or reissuance. Never select trust or validation profiles from an unverified token, and never fall back to accepting generic signed JWTs.
- Stable external identity based on issuer/subject, mapped to an internal principal. A configured single-owner binding is enough for MVP; changing provider bindings should not require changing application content identity.
- A small application policy authorizes read/mutate/archive/recovery actions. Keep raw JWT claims and third-party role names outside domain behavior.
- Gateway owns login, refresh and browser session/logout mechanics. Curu enforces the presented token's validity and handles expiry safely. The browser CSRF/origin/proxy contract must be explicit even if the gateway injects Authorization.
- Values such as deployment issuer URL, audience and keys are configuration, not reasons to bake AWS or one identity provider into the model. No new token issuer, password database or policy engine is required in Curu.

Technical references: the standard [OAuth JWT access-token profile, RFC 9068](https://www.rfc-editor.org/rfc/rfc9068.html), JWT explicit typing and mutually exclusive profiles in RFC 8725 [§3.11](https://www.rfc-editor.org/rfc/rfc8725.html#section-3.11) and [§3.12](https://www.rfc-editor.org/rfc/rfc8725.html#section-3.12), [HTTP authentication challenges, RFC 9110 §15.5.2](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.5.2), [Bearer challenges, RFC 6750 §3](https://www.rfc-editor.org/rfc/rfc6750.html#section-3), and [conditional updates, RFC 9110 §13.1.1](https://www.rfc-editor.org/rfc/rfc9110.html#section-13.1.1). HTTP conditional requests are one transport option; database compare-and-update is still required to prevent a lost update.

## Data-service contract

The external service supplies storage, backup retention/scheduling, restore execution and infrastructure security. Curu owns schema migrations, dataset initialization, semantic validity, compatibility expectations and application verification after restore. No cloud SDK or provisioner is necessary merely to consume Postgres.

Separate migrations, initial seed/bootstrap, ordinary UI saves, recovery drafts, backup/restore and disposable reset. Runtime credentials do not own the schema. Startup never resets data or runs ORM-inferred migrations.

Reuse useful content from seedlib_main.go/seed_library.sql/library-v2.md with bounded compatibility changes: seconds, explicit schema mapping and no blanket deletes. Prior inspection found 44 activity and 110 progression inputs; account for any deliberate changes. High-fidelity import/inference is not a product milestone.

Initialization is explicit, atomic and recorded with a seed identity/version. Completed repeats are no-ops, partial failures roll back and concurrent invocations do not duplicate content. Refuse an unrecognized non-empty dataset instead of merging over live edits. Support a recorded intentionally empty installation. Later seed changes do not synchronize over the working library.

Recovery drafts preserve attempted user content separately from authoritative records. The delivered activity pattern stores a versioned payload capped at 1 MiB, authorizes and scopes every operation to the owner, and retains at most one draft per owner/source activity. A deliberate later draft save replaces it; no automatic expiry applies, and explicit owner discard is its removal path. It is not an automatic conflict merge or an offline working-copy system.

## Delivery rules

- Select one bounded `Kind: task` from this application roadmap at a time. Deployment work uses `deploy/roadmap.md` and its CDP IDs; do not combine the two backlogs or infer that a runner discovers the deployment roadmap.
- Preserve all existing IDs. Source is the truth of implemented behavior; `capabilities.md` records delivered scope and provenance. A ready task is planned work, not delivered behavior or operator acceptance.
- Each candidate includes affected contracts/documentation, focused verification, and roadmap reconciliation. Keep migrations, initialization, ordinary saves, recovery, and deployment authority separate. Do not use the old Curu prototype as an implementation source.
- Chris owns material product choices. The progression-model choice is settled for CURU-036 in this roadmap; implementation details within that choice are routine task work. New material choices must be recorded explicitly.
- No paid provider call, real retained-data reset, fabricated field trial, or automatic push/deploy is implied by a Task. The documented Go suite and server build remain mandatory for Go changes. Actual phone/on-field and deployment outcomes remain separate operator evidence.
- Non-goals remain microservices, event buses, GraphQL, SPA framework, athlete tracking, attendance/analytics, AI recommendations, public signup, collaboration/multi-tenancy, rich CMS, template inheritance, revision-history browsers, PDF service, calendar/media/native app, drag-and-drop, offline sync, and automatic conflict merge.

## Active tasks

## CURU-033 — Make edit and library navigation explicit

- Kind: task
- Status: planned
- Priority: medium
- Parent: none
- Depends on: none

**Objective:** Address operator findings #6, #15, and #22 with direct edit-to-saved-detail navigation and a correctly named Activities navigation entry.

**Acceptance criteria:**

- Current activity and session editors link directly to their saved detail pages; the primary navigation labels the `/activities` destination `Activities`. A new unsaved item does not advertise a nonexistent detail page.
- Navigation away from an editor with unsaved changes gives clear feedback and does not imply that a preview or an unsaved draft has been persisted. Archived and recovery views retain their correct destinations.
- Keep live preview of unsaved content outside this small navigation Task; it remains an optional later design choice.

**Verification:** Focused rendered-page and browser navigation checks for current/new/archived contexts and unsaved state; mandatory Go suite and build.

## CURU-034 — Keep session activity discovery usable as the library grows

- Kind: task
- Status: planned
- Priority: medium
- Parent: none
- Depends on: none

**Objective:** Address operator finding #10: the session editor currently renders every current activity and hides nonmatches in the DOM, which becomes unwieldy with hundreds of activities.

**Acceptance criteria:**

- Provide bounded, accessible in-context discovery that does not render the whole library into every editor response. Retain the established literal/title/summary and exact classification/duration filter meanings, visible empty results, and selected target/plan context.
- Keep server-side owner authorization and query bounds; discovery never changes a plan until an explicit revision-checked placement action. Define stable paging or result limits and make additional results reachable.

**Verification:** Focused query, handler, and browser checks with a several-hundred-activity disposable library, including result limits, later-page selection, empty state, owner isolation, and preserved editor context; mandatory Go suite and build.

## CURU-035 — Give new activities a coaching-content starting structure

- Kind: task
- Status: planned
- Priority: medium
- Parent: none
- Depends on: CURU-036

**Objective:** Respond to operator finding #19 that the empty coaching Markdown field provides too little guidance for a new activity.

**Acceptance criteria:**

- Agree a small set of suggested headings and instructions with the product owner within this Task, then show them as editable guidance or a deliberate insert action. Do not silently persist example text as authored content.
- Keep the existing metadata, optional classification, and Markdown safety boundary intact. Coordinate the starter guidance with CURU-036's settled progression model; existing activities and drafts must not be rewritten by this Task.

**Verification:** Focused new/edit/recovery form checks plus a human review of the proposed starter wording; mandatory Go suite and build if code changes.

## CURU-036 — Fold activity progressions into coaching Markdown

- Kind: task
- Status: ready
- Priority: high
- Parent: none
- Depends on: none

**Decision and objective:** Chris has decided that separate activity progression fields and rows are the wrong model for the active MVP. Progressions belong in the activity's Coaching content (Markdown). This supersedes the earlier accepted structured-progression design; this Task implements the correction rather than seeking another product decision. No deployment or persistent user data remains beyond the seeded library, so compatibility with hypothetical retained user records is not an acceptance gate. Preserve the useful seed content and the repository's explicit data lifecycle.

**Acceptance criteria:**

- Make Coaching content the single editable source for progression instructions in an activity. Remove separate progression authoring and presentation controls, and represent progression order, titles, and any useful duration guidance in readable Markdown without silently dropping information from the 110 seeded progression inputs.
- Reconcile activity, plan-owned placement, template, recovery-draft, seed, migration, repository, and recovery-manifest behavior with that model. Saved plans and templates remain independent snapshots of usable activity content; library edits must not rewrite them. Do not introduce a hidden library lookup or a provider dependency.
- Use explicit forward schema and seed changes with appropriate version/grant/restore checks. Do not rewrite applied migration history, reset an operator dataset, or retain obsolete progression tables/API fields merely for a deployed-data compatibility scenario that does not exist. Handle any disposable fixtures and seeded installations deliberately.
- Reconcile `doc/product-baseline.md`, `doc/implementation-design.md`, `doc/template-field-policy.md`, `doc/seed-library.md`, `capabilities.md`, README/operator commands if affected, and this roadmap. Distinguish the previously implemented model from the new MVP contract until this Task is delivered.

**Verification:** Mandatory `go test ./...` and `go build ./cmd/curu`; focused browser, seed-content, snapshot/template isolation, migration/grant, recovery-draft, and disposable PostgreSQL restore checks. Demonstrate that all seeded progression instructions remain usable in activity details and copied plans. No live deployment or persistent user-data migration outcome is claimed.

## Next task boundary

CURU-036 is ready as the first application task to select because Chris has settled the progression-model decision during active MVP development. CURU-033 through CURU-035 remain planned follow-ups for navigation, scalable session activity discovery, and new-activity guidance. Do not mark MVP coaching acceptance from delivery of any one Task; preserve the operator findings below as historical input.

## 2026-11-23 Operator Findings

These findings are from running and manually testing the Curu integration from commit `de29e44090b91c2e870051233a5daeb1134189be`.

1. Observation: Running `./deploy/scripts/curu.sh start` worked as expected to launch the entire Curu ecosystem on `krypton`.
2. High: Navigating to https://curu.test:8443 from an unauthenticated browser displays link to "Sign in deliberately". This should be an automatic redirect to login.
   1. Future: I think the long term vision would be for anonymous sessions to browse public libraries, while providing an explicit login for registered users. I envision something like the `github.com` model. This is a future Epic-level roadmap item so no action needed yet.
4. High: Edit Activity -> Recommended duration is listed in seconds. That is a data convenience, a user should operation in hours and minutes. I have to convert everything from minutes to seconds (e.g., 15m -> 900) I would like to see something like `00h:15m`
5. Blocker: Edit Activity -> Save doesn't seem to work. I added a Tag `Space` to `Coaching content (Markdown)`, clicked save, and when I returned to view/edit the activity, I still saw the old activity tags. I repeated the test for Coaching content and experienced the same result.
6. Medium: The Edit Activity page should have a direct link to view the activity. Future: An additional nice to have would be a "Preview Activity" view.
7. Future: We need to support images and videos. Eventually I would like each activity to have zero or more images and videos. A starting place would be to support an `href` to the media.
8. Observation: Overall the UI is very unintuitive and a bit hard to use. We will need to work on the presentation and flow. I found myself going back to my original UI mock-up to understand how to build a session - the goal is for this to be obvious from the UI.
   1. Example: I must create all the blocks first, before assigning them activities to them. Generally the flow is too linear: Create Session -> Create Blocks -> Assign activities. It would be more intuitive to assign activities directly inside the blocks, rather than assigning them out of band at the bottom of the page. Fine for a PoC but needs work.
10. Medium: Session activity search seems to work. But it just hides the unmatched activities in their current location in the DOM. This is fine for a PoC but will be unmanageable when there are hundreds of activities.
11. High: I can't remove an activity directly from a block. I have to go to the activity section, select the activity, and "Remove selected placement". Confirmed that this removes the activity from all blocks it belongs to if no block is selected. An error appears `Choose a valid action for this saved block or activity, then try again. Your entered changes remain below.` but the activity was removed from both blocks and replaced with "Placed activity".
12. High: Clicking "Remove selected Placement" without a selected activity added an empty "Placed activity" item to the last block.
13. Observation: I think I am starting to understand the model. The activity seems to be primary subject, and selecting its radio button performs whatever action on it. This sort of makes sense, but this is a clunky UX. Ultimately I find myself scrolling constantly between the blocks and the activities and it is very input-intensive.
14. Observation: The Session Plan view is a really good start. The vertical layout works. The Plan outline is exactly as desired. The block view is great. The expandable/collapsable activities views are perfect. Link to "Edit this session" is great.
15. Medium: Edit session page needs a direct link to view the saved session. Future: An additional nice to have would be a "Preview Session" view.
16. Observation: Session archive works.
17. Future: Delete session is required eventually. Users are certainly going to want to be able to clean up and purge unused session and activities. From a data management/storage perspective, this makes sense too.
18. Observation: Archive and restore of sessions and activities works.
19. Observation: Create activity -> Coaching content is probably too open. At very least, we should put an activity template in there with the recommended headings (metadata, objective, ...) and instructions.
20. Medium: Activity progressions are given special treatment in the UI (and I suspect data model). I don't agree with this. Progressions should just be part of the Coaching content. This simplifies the data model and UX.
21. Medium: There are some markdown rendering errors in Coaching content. For example, separate lists get collapsed and rendered together under the first list (whitespace is likely not being preserved whilst it has syntactic significance in markdown).
22. Low: `Curu` header link points to `/activities` and should be named `Activities` accordingly. I was going to raise a bug that activities was missing from the nav menu, but it is just mis-named.
23. Critical: Clicking Sign-out redirects to the landing page `https://curu.test:8443` with the "Sign in deliberately" link. Subsequently entering `https://curu.test:8443/activities` directly into the browser URL took me straight to the activities page and I have full edit permissions again. Clicking "Sign out", followed by "Sign in deliberately" has the same result. That is, Signed out is ineffective.
