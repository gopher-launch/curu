---
version: 1
project: curu
updated: 2026-11-30
---

# Curu product roadmap

## Roadmap status and source

This is the approved initial product baseline and task backlog for the new Curu repository. It was prepared from `curu-product-roadmap-draft.md` (SHA-256 `e8d6131c6917840ae93e54c303057ce99bd9884b54ff2e8dda9a0ff31e2dc901`). CURU-001 and CURU-014 delivered the documentation and integration-contract baseline. CURU-002 delivered the minimal runnable application shell. CURU-019 delivered explicit PostgreSQL migrations, restricted runtime grants, and read-only startup compatibility. CURU-003 delivered the bounded coaching-library seed asset. CURU-004 delivered safe explicit seeded or intentionally empty dataset initialization. CURU-015 delivered standard-profile JWT validation and stable external-principal mapping. CURU-020 delivered the exact single-owner binding, deny-by-default use-case policy, and shared non-health request authorization. CURU-016 delivered the shared browser, CSRF, origin, proxy-trust, and HTMX-expiry boundary. CURU-013 delivered application-owned recovery manifests and an isolated PostgreSQL backup/restore exercise. CURU-005 delivered protected current-library browsing, literal title/text search, and complete activity detail pages. CURU-011 delivered combined phase, theme, tag and duration discovery with retained planning context. CURU-017 delivered protected activity creation/editing, optional classification, editable progressions, explicit save feedback, and atomic stale-write rejection. CURU-021 delivered non-destructive activity archive/restore. CURU-022 delivered bounded durable recovery drafts for conflicting activity submissions. CURU-006 delivered protected session planning with ordered named freeform blocks, aggregate revision checks, and session archive/restore. CURU-007 delivered independent plan-owned activity snapshots with copied progressions, recommendations and source provenance. CURU-023 delivered in-context multi-activity selection plus revision-checked replacement, cross-block movement and removal with plan-local property retention. CURU-024 delivered revision-checked block and placement move-up/down controls with deterministic boundaries and retained editor context. CURU-008 delivered optional whole-second session/block/placement timing, complete or partial totals, and non-blocking feedback. CURU-025 delivered bounded owner-scoped recovery copies for conflicting complete session edits and structural actions. CURU-018 delivered compact phone-oriented session reading with anchored navigation, expandable copied instructions, retained editing context, and an explicit real-device checklist. CURU-009 delivered independent undated session duplication from current or deliberately selected archived plans. CURU-026 delivered the accepted reusable/occurrence template field policy. CURU-010 delivered independent reusable-template authoring, lifecycle and conflict recovery. CURU-027 delivered revision-checked independent session instantiation from current or deliberately selected archived templates.

Chris and Chappie own product direction. The accepted baseline below incorporates the October 19 decisions, the CURU-014 authentication contract, and the reviewed CURU-026 template field policy.

The November 23 operator walkthrough and subsequent disposable investigation exposed a browser activity-save defect in the delivered authoring surface. The historical delivery statements record scope/provenance, not a claim that this defect is resolved. CURU-028 owns the repair; actual MVP acceptance remains pending.

Start from scratch. The old Curu prototype is an excluded thought experiment, not a compatibility target or source to mine. Reuse only the explicitly supplied library/seed reference inputs. No existing application repository needs an architectural salvage assessment.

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
- Live activity creation/editing is primary. Use metadata plus labeled Markdown fields and editable coaching content/progressions. Archive/restore activities, sessions and templates; permanent deletion is deferred.
- Use explicit saves with visible saved/unsaved/error feedback. Structural actions must not silently discard unsaved inputs.
- Detect stale edits atomically. Preserve submitted work, offer a separate recoverable copy, then reload current truth deliberately. No automatic merge, silent overwrite or full edit-history requirement.
- Store durations in integer seconds. Missing or inconsistent planning allocations warn without blocking valid saves or demanding repeated confirmation. A coach may plan without timeboxes.
- Dedicated phone reading is the target. Expand instructions within a compact outline and preserve context/place. Keep the growing plan visible during editing; direct editing is available anywhere. The supplied mockup is a reference, not a mandatory theme/stage wizard.
- Template conversion deep-copies reusable structure, intent, observation focus, timing defaults, owned activity snapshots and provenance. Date, group/context, block notes and placement-local notes are occurrence-specific and clear; `doc/template-field-policy.md` is authoritative.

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

- Execute/review one bounded Task at a time. Epics and Features organize work; only Kind: task entries can be selected. A milestone captures delivery scope across parents, not permission to implement a whole range.
- CURU-001 made CURU-014 ready. Their documentation and reviewed integration-contract baselines made CURU-002 ready; subsequent delivered dependencies made CURU-006 ready. CURU-006 delivered session aggregates and made CURU-007 ready; CURU-007 delivered plan-owned activity snapshots and made CURU-023 ready; CURU-023 delivered structural placement editing and made CURU-024 and CURU-008 ready. CURU-024 delivered safe reordering, CURU-008 delivered optional timing, CURU-025 delivered conflict recovery, and CURU-018 delivered phone reading. CURU-009 then delivered independent duplication and made CURU-026 ready. CURU-026 delivered the reviewed field policy, CURU-010 delivered template authoring, and CURU-027 delivered independent template instantiation. CURU-011 delivered predictable activity filters. CURU-028 is the first application follow-up to select from the confirmed operator findings. CURU-012 remains ready for evidence preparation but is deferred behind the confirmed repair work. Promote the next eligible Task through reviewed candidate reconciliation when its concrete prerequisites and acceptance are satisfied; do not promote unresolved product choices automatically.
- Every candidate includes relevant documentation, focused verification, and concise roadmap reconciliation. Source is the truth of implemented behavior. Preserve existing IDs; no Task is delivered solely because it appears in this document.
- CURU-001 through CURU-018 retain their draft identities. CURU-019 through CURU-027 split broad scopes/add explicit authorization, recovery and template-boundary work. CURU-028 through CURU-036 are bounded operator follow-ups; detailed outcomes below are authoritative.
- Product choices remain with Chris/Chappie. Design Tasks may produce explicit proposals for operator review. Do not invent approvals, fabricate human field results or silently turn a design question into code.
- Keep later Tasks at useful planning depth. Before readiness, bound acceptance against the actual source. If a Task proves too large, revise/split it with traceable IDs rather than widening the selected scope.
- Go/build/router/migration/library choices are routine implementation decisions within the accepted architecture. Use maintained standard tooling and document the choice; no broad platform abstraction.
- Verify meaningful behavior with disposable fixtures/databases and local token fixtures. Validate pure domain rules without external services; database/auth/browser boundaries get focused integration checks. No paid provider calls, real-data reset or cloud deployment is required to validate routine changes.
- Initial Tasks must establish exact contributor/build/test instructions and mandatory checks. Follow those subsequently; do not invent command names from this planning document. Real phone/on-field and external-service checks remain honest operator evidence.
- Provisioning, CI/CD promotion and publication remain separate work. No automatic push/deploy is implied by a Task or milestone.
- Non-goals: microservices, event buses, GraphQL, SPA framework, athlete tracking, attendance/analytics, AI recommendations, public signup, collaboration/multi-tenancy, rich CMS, template inheritance, revision-history browsers, PDF service, calendar/media/native app, drag-and-drop, offline sync and automatic conflict merge.

## Delivery checkpoints

| Checkpoint                               | Tasks                                                                                                        | Reviewable result                                                                                                                                                                                                |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| M0: product and integration contracts    | CURU-001, CURU-014                                                                                           | Repository baseline and explicit JWT/authZ/data-service contract; no runtime delivery claimed                                                                                                                    |
| M1: secure editable activity library     | CURU-002, CURU-019, CURU-003, CURU-004, CURU-015, CURU-020, CURU-016, CURU-013, CURU-005, CURU-017, CURU-022 | Protected live library authoring/archive, safe initialization, isolated recovery evidence and stale-edit recovery                                                                                                |
| M2: first complete session for field use | —                                                                                                            | Delivered protected planning, snapshot persistence, multi-activity editing, safe reordering, optional timing, recoverable conflicts and compact phone reading; actual field acceptance remains operator evidence |
| M3: repeat planning                      | —                                                                                                            | Delivered independent session copies, reviewed field policy, reusable-template authoring and independent instantiation                                                                                           |
| M4: MVP evidence and coaching acceptance | CURU-012                                                                                                     | Integrated evidence; Chris's actual-session acceptance remains a separate observed decision                                                                                                                      |

Milestones list the remaining original Tasks once; delivered task provenance remains in this status and `capabilities.md`. Concrete Task dependencies below determine eligibility; milestone labels are not dependency references. M1/M2 include foundation safety and their own verification. M4 was not intended as deferred security or testing; the later confirmed save defect and revised deployment sign-out requirement must be resolved before claiming current MVP acceptance. Actual coaching acceptance is an operator outcome and is not inferred from delivery of CURU-012.

## Backlog organization

Epic/Feature IDs below are grouping entries, never selectable execution units. Standalone Tasks have Parent: none. Parent-group status is reconciled conservatively from actual scope; this roadmap does not assume the runner automatically calculates it.

## CURU-E001 — Establish the application and data foundation

- Kind: epic
- Status: delivered
- Priority: high
- Parent: none
- Depends on: none

Deliver the runnable application, explicit data lifecycle, JWT boundary and application authorization without coupling Curu to a hosting provider.

## CURU-E002 — Maintain a living activity library

- Kind: epic
- Status: delivered
- Priority: high
- Parent: none
- Depends on: none

Make useful activities easy to find, create, adapt and archive through the protected UI.

## CURU-E003 — Plan, consult and reuse coaching sessions

- Kind: epic
- Status: delivered
- Priority: high
- Parent: none
- Depends on: none

Deliver flexible multi-activity plans, reliable saves, phone reading, duplication and reusable templates.

## CURU-F001 — Establish the runnable application and persistence

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E001
- Depends on: none

CURU-002 and CURU-019 establish the small greenfield runtime and explicit Postgres ownership.

## CURU-F002 — Initialize and recover application data safely

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E001
- Depends on: none

CURU-003, CURU-004 and CURU-013 adapt seed content and demonstrate initialization/recovery contracts.

## CURU-F003 — Enforce trusted identity and application permissions

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E001
- Depends on: none

CURU-015, CURU-020 and CURU-016 implement JWT verification, local policy and safe browser requests.

## CURU-F004 — Find relevant activities

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E002
- Depends on: none

CURU-005 delivered browsing and search; CURU-011 delivered useful predictable filters.

## CURU-F005 — Edit and retain the live library

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E002
- Depends on: none

CURU-017 delivered explicit authoring, CURU-021 delivered archive/restore, and CURU-022 delivered durable conflict recovery.

## CURU-F006 — Assemble and adapt a session plan

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E003
- Depends on: none

CURU-006 delivered freeform session blocks, CURU-007 delivered copied placements, CURU-023 delivered selection plus structural placement editing, CURU-024 delivered safe reordering, CURU-008 delivered optional timing, and CURU-025 delivered conflict recovery.

## CURU-F007 — Read the plan on the field

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E003
- Depends on: none

CURU-018 delivered the compact phone view with expandable instructions, anchored navigation, retained editing context and an explicit operator checklist.

## CURU-F008 — Reuse sessions and templates

- Kind: feature
- Status: delivered
- Priority: high
- Parent: CURU-E003
- Depends on: none

CURU-009 delivered independent duplication, CURU-026 delivered the accepted template field policy, CURU-010 delivered template authoring, and CURU-027 delivered independent instantiation.

## CURU-001 — Record the greenfield product baseline and application boundaries

- Kind: task
- Status: delivered
- Priority: high
- Parent: none
- Depends on: none

**Objective:** Create the repository's concise product/architecture baseline from the accepted Curu direction and the supplied roadmap; do not reopen settled choices or reuse the prototype.

**Acceptance criteria:**

- Record Go, GORM/Postgres, explicit migrations, server-rendered HTML/HTMX, single-owner MVP, optional dates, named multi-activity blocks, copied activity content, live authoring, explicit saves, archive/restore, and phone reading.
- Record the public-access/data-service responsibility split and the agreed mockup principles. Identify detailed JWT integration defaults and template context conversion as design work below, not implementation-agent product authority.
- Define build/test/start/migrate/bootstrap interfaces and documentation locations at a useful contract level. Record that this is a fresh implementation; the prototype is not an implementation source.
- Preserve all roadmap IDs and input provenance. No application behavior, hosting deployment, credentials, or completed capability is claimed.

**Verification:** Review documentation against the accepted decisions and dependency graph. No model/provider or deployment trial is required.

## CURU-014 — Specify the JWT, authorization and data-service contracts

- Kind: task
- Status: delivered
- Priority: high
- Parent: none
- Depends on: CURU-001

**Objective:** Turn the accepted gateway boundary into a small reviewable integration contract, including explicit technical defaults and the data-service split.

**Acceptance criteria:**

- Gateway/ingress owns third-party login and browser session lifecycle; Curu validates its signed, intended JWT and maps identity to an internal principal. Specify token delivery, configured trust/key rotation, issuer/audience, accepted algorithms, time checks, stable identity, and failure behavior.
- Specify the minimal single-owner authorization policy at application use cases: a valid token alone does not authorize access. Proposed initial binding is a configured issuer/subject pair mapped to one internal owner. No public signup, arbitrary token-controlled roles, tenant platform, or external policy engine.
- Define responsibility for CSRF, origin/proxy trust, expiration responses and deployment-specific logout. Do not assume internal JWT transport removes browser CSRF exposure.
- Specify external Postgres/backup/restore responsibilities and Curu's migrations, initialization, compatibility, credentials, runtime privileges, and recovery obligations. No cloud provider is selected by application code.
- Make any material unresolved choice explicit for Chris; documentation may propose details, but must not report them as accepted or implemented. Accepted integration of this design candidate is the record of the chosen contract.

**Verification:** Review standard-profile access-token acceptance, wrong-kind/profile rejection, trust/rotation, challenge and access examples, data lifecycle scenarios, and clear responsibilities. Provider-specific profiles require explicit distinguishing rules and negative fixtures before use. No live identity provider or AWS resources are required.

## CURU-002 — Create the minimal runnable Go application

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F001
- Depends on: CURU-014

**Objective:** Establish a small buildable greenfield application shell.

**Acceptance criteria:**

- Add the Go module, cmd/curu, configuration validation, consistent layout/navigation and minimal health/logging/shutdown behavior.
- Use net/http with a small router and server-rendered templates. Leave activity/session/template behavior for their Tasks.
- Provide reproducible build/test/start commands and a minimal non-root application container interface without infrastructure provisioning.
- Do not serve placeholder private data through an unauthenticated bypass. Authentication is implemented below; missing required runtime security configuration cannot silently produce a remotely usable private app.

**Verification:** Focused startup/configuration/health checks, Go tests/build, and the documented local launch. Do not require a cloud deployment.

## CURU-019 — Establish Postgres migrations and restricted runtime access

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F001
- Depends on: CURU-002

**Objective:** Deliver explicit schema ownership and the initial library/data-lifecycle persistence boundary.

**Acceptance criteria:**

- Add explicit initial migrations for current activities, content/progressions as needed, bootstrap metadata and revision tokens. Do not invent the full future schema.
- Use GORM for persistence without runtime AutoMigrate. Keep migration credentials/ownership separate from runtime data permissions.
- Demonstrate fresh migration and forward application on an existing fixture with retained content. Startup verifies compatibility instead of resetting data.
- Document connection, credential and external database assumptions independent of AWS.

**Verification:** Disposable Postgres integration checks for schema, retained data, and runtime-role restrictions; verify migrations do not run as a side effect of ordinary startup.

## CURU-003 — Adapt the existing seed without rebuilding the importer

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F002
- Depends on: CURU-019

**Objective:** Salvage the useful supplied activity seed for the new schema.

**Acceptance criteria:**

- Use supplied seedlib_main.go/seed_library.sql/library-v2.md as reference inputs only. Retain useful content and source identities; keep UI correction the normal future maintenance path.
- Convert nanosecond duration values to integer seconds and remove blanket deletion/replacement from normal seed application.
- Produce a deterministic bounded seed asset compatible with migrations. Account for the known 44 activity and 110 progression inputs, explaining any deliberate differences.
- Do not rebuild a high-fidelity Markdown pipeline or spend scope on perfect inferred classification.

**Verification:** Load the adapted asset against the migrated disposable database; inspect representative extra sections, short/ranged durations, and repeatable generated or committed content.

## CURU-004 — Implement safe explicit dataset initialization

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F002
- Depends on: CURU-003

**Objective:** Initialize a new application dataset safely without synchronizing over live content.

**Acceptance criteria:**

- Apply seed content and its seed identifier/version atomically; completed retries are no-ops and partial failures roll back.
- Handle concurrent initializers without double application. Refuse an unrecognized non-empty dataset; support a recorded intentionally empty installation.
- Keep ordinary startup and UI editing separate from initialization. Changed seed assets never silently update existing activities.
- Document disposable reset as a separate explicit operator operation against a named isolated target, absent from the web app. Do not implement infrastructure lifecycle orchestration.

**Verification:** Disposable Postgres checks for fresh, empty, repeated, concurrent, failed and non-empty-target cases; prove edited content survives retries/startup.

## CURU-015 — Validate trusted JWTs and map an internal principal

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F003
- Depends on: CURU-002, CURU-014

**Objective:** Implement the accepted authentication adapter with standard maintained libraries.

**Acceptance criteria:**

- Implement the standard OAuth JWT access-token profile and validate its type/required claims, cryptographic signature, configured issuer/resource audience, allowed algorithms and required temporal claims before mapping a principal. No bespoke Curu token type or gateway reissuance is required for a suitable existing access token.
- Make the supported validation profile an explicit deployment setting, never selected by an unverified token or weakened by fallback. Do not build a generic profile framework; provider-specific support is added only for a concrete reviewed integration need, with wrong-kind rejection fixtures.
- Resolve signing keys only through configured trusted material/endpoints with bounded rotation/failure behavior. Reject unsigned, substituted, wrong-purpose, wrong-profile, malformed, expired and untrusted tokens.
- Keep raw JWTs/provider claim names outside application/domain behavior. Use stable external identity rather than editable email/display names.
- Do not implement login, JWT issuance, token exchange, a production signer, or an identity-provider integration inside Curu.

**Verification:** Local signing fixtures prove standard-profile success for both access-token media-type forms and their case-insensitive equivalents; missing/wrong type or required claims; rejection of same-issuer ID tokens, wrong-purpose tokens, unsupported profiles and fallback attempts; wrong issuer/audience/key/algorithm; expiry; and rotation-overlap behavior. No real login, gateway token issuer or cloud resource is needed.

## CURU-020 — Enforce Curu's single-owner authorization policy

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F003
- Depends on: CURU-015, CURU-014

**Objective:** Authorize use of the application's private data independently of authentication success.

**Acceptance criteria:**

- Map the accepted owner binding to a small internal policy and apply it consistently at application use-case boundaries.
- Unknown authenticated subjects cannot read or mutate Curu data, including guessed object URLs, HTMX routes, archives and recovery drafts.
- Treat token role/group claims as inputs only where the agreed contract explicitly maps them; deny by default.
- Provide explicit unauthenticated/unauthorized behavior and the minimal safe health exception defined by the contract. Do not add RBAC administration or multi-tenancy.

**Verification:** Principal/policy and handler tests distinguish missing/invalid credentials, valid but unauthorized identity, and the authorized owner; prove no alternate route bypass.

## CURU-016 — Establish protected browser and HTMX request handling

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F003
- Depends on: CURU-020

**Objective:** Deliver the shared request protections used by every data-backed page and mutation.

**Acceptance criteria:**

- Implement the accepted CSRF/origin/proxy-trust contract for browser traffic, including when the gateway injects Authorization. GET is read-only.
- Use escaped templates and safely rendered Markdown, bounded validated inputs, parameterized queries, and secret-safe logging/errors.
- Handle missing, invalid and expired authentication with the contract status and Bearer challenge, without disguising an expired-token save as successful or silently discarding an open editor.
- Document gateway responsibilities for TLS, cookies, login/logout, identity-token forwarding and stripping conflicting client headers; no provider-specific gateway deployment.

**Verification:** Normal and HTMX request tests cover rejected cross-origin/invalid mutations, safe content rendering, input errors, missing/invalid/expired authentication with the required challenge, preserved editor input, and secret-free output.

## CURU-013 — Demonstrate the application data recovery contract

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F002
- Depends on: CURU-004, CURU-015

**Objective:** Verify that Curu can recover using the external database service's backup/restore capability.

**Acceptance criteria:**

- Document supported schema/application compatibility, included datasets, credential handling, trust reconfiguration, and post-restore validation.
- Exercise a backup/restore into an isolated disposable target, retaining edited content and bootstrap metadata. Extend fixtures when later Tasks introduce plans/templates/recovery drafts.
- Keep backup scheduling, retention/storage provisioning and managed-service operation with the delivery/data service; Curu supplies its recovery requirements and checks.
- No unattended operation on real retained data, cloud infrastructure creation, or restore over an operator's existing dataset.

**Verification:** A reproducible isolated Postgres restore exercise and assertions against original application content; report what was actually tested.

## CURU-005 — Browse and search the current activity library

- Kind: task
- Status: delivered
- Priority: high
- Parent: CURU-F004
- Depends on: CURU-004, CURU-016

**Objective:** Expose protected library list/detail pages and basic discovery.

**Acceptance criteria:**

- Show current seed or user content clearly, including instructions/progressions and meaningful extra content.
- Provide basic title/text search, useful empty states and stable links independent of title renaming.
- Do not require rugby classification for an activity or treat source-file grouping as a session stage.
- Use the shared authentication, authorization, rendering and request protections.

**Verification:** Repository/query and browser/handler checks for known items, empty library, search, complete detail content and denied access.

## CURU-012 — Prepare MVP acceptance evidence and the operator field walkthrough

- Kind: task
- Status: ready
- Priority: high
- Parent: none
- Depends on: none

**Objective:** Assemble the practical release evidence after the confirmed operator-blocking repair work, without fabricating operator acceptance or bundling unknown fixes.

**Acceptance criteria:**

- Run the documented integrated checks for protected CRUD, bootstrap repeatability, snapshot/copy isolation, conflict recovery, migrations/restore compatibility and phone reading.
- Provide a concise walkthrough for several actual sessions and record which results are automated, actually observed by an operator, or still pending.
- Gather any real feedback already supplied. Material fixes become bounded follow-up Tasks with new IDs; do not silently expand this Task into open-ended product work.
- Do not mark a milestone or the MVP accepted solely because this evidence Task was delivered. Actual coaching acceptance remains Chris's decision.

**Verification:** Normal application checks plus source-bound evidence/report and an honest operator checklist. No live deployment, real-data reset or manufactured adverse event is required.

## CURU-028 — Repair browser activity saves

- Kind: task
- Status: ready
- Priority: high
- Parent: none
- Depends on: none

**Objective:** Make the activity form submit to its declared create, edit, or recovery-draft action. Operator finding #5 was reproduced on a disposable installation built from `de29e440`: the browser posted create to `/activities/new` and edit to `/activities/{id}/edit`, received `422`/`405`, and retained neither a changed tag nor changed coaching content. Posting to the intended handlers persisted both fields.

**Acceptance criteria:**

- Resolve the submit target from an explicit button `formaction` only when present; otherwise use the form's action. Cover create, ordinary edit, and conflict recovery-draft buttons without redirecting or replaying rejected unsafe requests.
- Preserve entered content and clear failure feedback on authentication, CSRF, validation, conflict, and transport failures. Navigate to the confirmed saved target only after successful persistence.
- Verify separate tag and Markdown edits survive fresh detail/editor reads with advanced revision. Do not change the database schema, activity field policy, or gateway authentication to mask the route error.

**Verification:** Mandatory Go suite and build, focused handler checks, and a browser regression that submits the rendered form through its actual buttons against disposable data. Record the request path/status and fresh-read result; a static assertion about JavaScript text alone is insufficient.

## CURU-029 — Preserve placed activity identity after a rejected action

- Kind: task
- Status: planned
- Priority: high
- Parent: none
- Depends on: none

**Objective:** Fix the misleading session editor returned after an invalid placement action in operator findings #11–12. The current rejected-form reconstruction retains placement IDs but omits their titles and shows `Placed activity`, which can look like a destructive change even when no transaction committed.

**Acceptance criteria:**

- A missing or invalid selection returns specific feedback without introducing a blank placement, obscuring existing titles, or suggesting a save succeeded. Preserve all submitted session fields, block order, placement IDs, local notes, and timing.
- Fresh authoritative detail/editor reads after the rejected action show unchanged placement membership and revision. If a genuinely destructive path is found during verification, address it within this Task and report the evidence.
- Retain revision-checked, owner-scoped, plan-local removal semantics; an invalid action cannot remove all instances of the same source activity.

**Verification:** Focused handler/browser and disposable repository checks for missing selection, same source placed in two blocks, rejected response, and fresh authoritative reads; mandatory Go suite and build.

## CURU-030 — Put placement actions next to their blocks

- Kind: task
- Status: planned
- Priority: high
- Parent: none
- Depends on: CURU-029

**Objective:** Address operator findings #8, #11, and #13 by making add, replace, move, and remove available where the placed activity and target block are shown, without requiring repeated travel to the bottom action panel.

**Acceptance criteria:**

- Each saved block exposes an in-context way to find and add an activity; each placement exposes its own replace, move, and remove controls with an unambiguous target. The action cannot silently apply to another placement or all copies of a source activity.
- Keep the growing plan visible, preserve entered session/block/placement fields across actions and errors, and retain atomic aggregate revision checks, copied snapshots, and plan-local properties.
- Verify keyboard and phone-width operation on a representative multi-block plan. Do not turn the editor into a stage wizard or change the independent activity library.

**Verification:** Focused browser interaction and disposable database scenarios for two copies of one activity in different blocks, target selection, local removal, stale revision, and retained unsaved fields; mandatory Go suite and build.

## CURU-031 — Add an activity while creating its block

- Kind: task
- Status: planned
- Priority: medium
- Parent: none
- Depends on: CURU-030

**Objective:** Remove the forced create-blocks-first step described in operator finding #8 while retaining stable block identity and plan-owned activity snapshots.

**Acceptance criteria:**

- From a session editor, the owner can add a new named block and choose its initial activity without a separate save-and-reopen cycle. One revision-checked transaction creates the block and copies the selected current activity; a failed copy leaves neither a partial block nor a partial placement.
- Existing blocks, placements, unsaved fields, ordering, recovery behavior, and owner scope remain intact. Empty blocks continue to be valid.
- The UI makes the new block and initial activity visible in the growing plan after success; validation preserves the attempted input.

**Verification:** Browser and disposable database checks for combined success, invalid/archived activity, stale session revision, and rollback; mandatory Go suite and build.

## CURU-032 — Enter activity durations in hours and minutes

- Kind: task
- Status: planned
- Priority: high
- Parent: none
- Depends on: none

**Objective:** Address operator finding #4 by letting coaches enter recommended activity and progression durations in a readable hours/minutes form such as `00h:15m`, without manual seconds conversion.

**Acceptance criteria:**

- Render and parse clear hours/minutes controls for activity and progression recommendations. Preserve optional and zero values, existing stored second values, validation feedback, and the current maximum range; define how pre-existing non-minute-aligned values remain exact and editable.
- Keep integer seconds as the persistence and domain unit. Do not silently round, rewrite stored durations on an unrelated save, or widen this Task into session timing controls.

**Verification:** Round-trip and browser tests for blank, zero, 15 minutes, hour-plus-minute, bounds, invalid input, and existing second-precision data; mandatory Go suite and build.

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
- Depends on: none

**Objective:** Respond to operator finding #19 that the empty coaching Markdown field provides too little guidance for a new activity.

**Acceptance criteria:**

- Agree a small set of suggested headings and instructions with the product owner within this Task, then show them as editable guidance or a deliberate insert action. Do not silently persist example text as authored content.
- Keep the existing metadata, optional classification, Markdown safety boundary, and progressions intact until their separate field-policy decision. Existing activities and drafts must not be rewritten.

**Verification:** Focused new/edit/recovery form checks plus a human review of the proposed starter wording; mandatory Go suite and build if code changes.

## CURU-036 — Decide the role of separate activity progressions

- Kind: task
- Status: planned
- Priority: medium
- Parent: none
- Depends on: none

**Objective:** Resolve operator finding #20's objection to special progression fields. Separate progression rows are an implemented and accepted part of activities, copied placement snapshots, templates, seed data, and recovery manifests; removing them is a material product/data decision.

**Acceptance criteria:**

- Present a bounded choice between keeping structured progressions with improved authoring and folding them into coaching Markdown. Show consequences for existing seed/user content, order/duration semantics, saved session/template snapshots, recovery drafts, imports, migrations, and export/restore.
- Record Chris's explicit decision and reconcile the affected product/field contracts. Do not alter stored progressions or silently migrate retained content in this decision Task; any approved implementation receives a separately bounded Task.

**Verification:** Source-bound field inventory and representative before/after examples reviewed by the product owner. No runtime behavior is claimed by the decision Task.

## Next task boundary

CURU-001 through CURU-006 and their security/data prerequisites delivered the documented application foundation, protected library, and owner-scoped freeform session aggregates. CURU-007 delivered ordinary placement and copied-progression records, atomic owner-scoped copying of current activity content/recommendations/provenance, stable block identity across session saves, library-independent rendering, restricted runtime grants, and complete recovery-manifest coverage. CURU-023 delivered in-context selection, revision-checked add/replace/move/remove actions, plan-local notes, property-preserving source replacement and library-isolated removal. CURU-024 delivered transactional move-up/down ordering for blocks and placements with boundary-safe controls and retained editor context. CURU-008 delivered optional plan-local durations, session/block allocations, complete/partial totals, and non-blocking timing feedback. CURU-025 delivered bounded durable recovery copies for stale complete-session saves and structural actions. CURU-018 delivered the phone-oriented reading surface and operator checklist. CURU-009 delivered revision-checked deep duplication of current and deliberately selected archived sessions into independent undated plans. CURU-026 delivered the reviewed reusable/occurrence field map. CURU-010 delivered independent reusable-template conversion, editing, archive/restore and conflict recovery. CURU-027 delivered revision-checked independent sessions from current or deliberately selected archived templates with occurrence fields cleared and stored snapshots copied without library refresh. CURU-011 delivered predictable current/archive library filters and in-place planning discovery. CURU-028 is ready and is the first application repair to select. CURU-029 through CURU-036 are planned follow-ups; CURU-012 remains ready for evidence preparation but is deferred until the confirmed repairs are addressed.

CURU-001 records accepted product boundaries; CURU-014's accepted design contract is recorded in `doc/integration-contract.md`; CURU-026's accepted template conversion policy is recorded in `doc/template-field-policy.md`. CURU-010 and CURU-027 implement both conversion directions without reopening the field policy.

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
