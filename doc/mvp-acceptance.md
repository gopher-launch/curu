# MVP acceptance evidence

This report is the source-bound evidence package for CURU-012. It distinguishes automated repository checks, previously supplied operator observations, and outcomes that still require Chris's coaching decision. Delivery of this report does not accept the MVP.

## Automated evidence from this candidate

Run from the repository root at candidate base `102a48c4e94ecb9d12f2120b120ba473cf10efde`:

| Area | Command/check | Result | Evidence boundary |
| --- | --- | --- | --- |
| Application and security | `go test ./...` | Passed, including Chrome-backed browser regressions in `internal/web` | Local automated evidence; browser tests use a local fixture, not the deployment gateway or a phone |
| Server build | `go build ./cmd/curu` | Passed | The server builds from this source revision |
| Chart/configuration | `./deploy/helm/curu/tests/validate.sh` | Passed | Helm lint/render and configuration assertions only |
| Deployment static checks | `./deploy/scripts/validate-deployment.sh --static-only` | Passed | Shell syntax, chart checks, and kind bootstrap static checks; no cluster was created |
| Protected CRUD and browser saves | `internal/web` handler/browser tests | Passed as part of `go test ./...` | Covers protected activity/session/template flows, explicit saves, rejection preservation, structural actions, timing fields, recovery, and phone-oriented rendering in local fixtures |
| Snapshot/copy isolation and conflict recovery | session/sessiontemplate/domain, handler, and database fixture tests | Passed as part of `go test ./...` | Local and fixture evidence; no live PostgreSQL result is claimed |
| Migrations/restore | `CURU_TEST_DATABASE_URL` integration commands documented in `doc/database-operations.md` | Not run: `CURU_TEST_DATABASE_URL` was unset | Requires an explicitly disposable PostgreSQL target; no retained data was touched |
| Full deployment integration | `deploy/scripts/validate-deployment.sh` | Not run | Requires a disposable kind environment and its external inputs; static validation passed |

The repository currently has `docker`, `kind`, `kubectl`, `helm`, and Chrome available, but no disposable database URL. This report therefore makes no claim about a live PostgreSQL migration/restore, Keycloak, gateway, HTTPS, persistence, or target-laptop result.

## Concise operator walkthrough

Use a disposable initialized installation or the documented local deployment. Do not use retained production data or reset an existing operator target.

1. Sign in as the configured owner, open the Activities library, search and filter for a known activity, and open its stable detail page.
2. Create or edit an activity. Enter readable hours/minutes/seconds for the recommended duration and progression guidance in Coaching Markdown, save, then reopen the saved detail. Confirm the values persist. If authentication expires, confirm the editor remains intact and the save is not reported as successful.
3. Create an undated session with named blocks. Add an initial activity while creating a block, then use the in-context saved-block/placement controls to add, replace, move, reorder, and remove content. Confirm submitted titles and notes remain visible after a rejected or stale action.
4. Add optional block and placement timing, save, and inspect complete/partial/unknown totals and non-blocking warnings. Open the compact reader, use outline anchors and expandable copied instructions, and confirm the place/context remains usable on a narrow viewport.
5. Duplicate a current or deliberately opened archived session, then convert a session to a reusable template and instantiate a current or deliberately opened archived template. Confirm the destination has fresh identities, no date, and the reviewed occurrence fields cleared; edit the source and destination independently.
6. Exercise archive/restore and conflict recovery deliberately in the disposable target. Keep any recovery copy separate from authoritative content and discard it explicitly when no longer needed.

The walkthrough is a procedure, not a claim that this candidate was manually executed on Chris's device. The 2026-11-23 operator findings recorded in `roadmap.md` are the supplied human feedback. CURU-028 through CURU-032 address the confirmed save, rejected-action, in-context action, combined block/activity creation, and duration-entry findings. At the time of this evidence package, CURU-033 through CURU-036 were planned follow-ups; CURU-036 is now delivered. Chris has since decided that progressions belong in coaching Markdown for the active MVP; the current roadmap makes CURU-036 an implementation Task. Navigation, scalable discovery, and new-activity guidance remain planned separately.

## Pending acceptance

- Chris's actual coaching-session and field-use acceptance remains pending.
- Target-laptop/browser, phone/on-field, live gateway logout, and retained-data continuity outcomes require actual operator execution and are not inferred from local tests.
- NetworkPolicy enforcement and hosted deployment remain outside this application evidence package.
