# Session template field policy

This document records the delivered CURU-026 reusable versus occurrence-specific boundary. CURU-010 implements its session-to-template direction and template authoring behavior; CURU-027 implements template-to-session instantiation. Chris has since decided that active-MVP activity progressions belong in coaching Markdown rather than separate fields. The progression rows below describe the current implementation, not the revised target; CURU-036 in the application roadmap owns their reconciliation. The other reusable/occurrence boundaries remain accepted.

## Rule

A template keeps the coaching definition that should be useful on another day: structure, intent, observation focus, timing defaults, and the plan-owned activity snapshots. It does not keep facts or freeform notes about the particular group or delivery from which it was created.

Conversion is a deep copy, never a shared reference. Session, template, block, placement, and progression identities are newly generated at each ownership boundary. Owner scope is retained by the authorized use case, while revision, archive state, and recovery metadata start as new aggregate state rather than copied content.

The policy has three operations:

- **Copy** preserves reusable content in an independently owned record.
- **Clear** omits occurrence content or creates its empty equivalent.
- **New** creates persistence identity and lifecycle state for the destination aggregate.

Copied values are editable defaults. They are ordinary template or session fields after conversion, not inheritance and not a runtime prompt system.

## Field map

### Session and template aggregate

| Current session field | Session to template | Template to session | Reason |
| --- | --- | --- | --- |
| `Title` | Copy as the template title | Copy as the editable session title default | Names the reusable plan; the coach may rename either independent copy. |
| `Date` | Clear; templates do not store it | Clear; create an undated session | A date identifies one occurrence. Supplying a date later is an ordinary session edit, not an instantiation prompt. |
| `GroupContext` | Clear | Clear | Age group, attendance, venue, and similar context describe a particular delivery and must not silently carry forward. |
| `Intent` | Copy | Copy | The overall coaching purpose is part of the reusable definition. |
| `AllocationSeconds` | Copy | Copy | The overall time budget is a reusable, editable default. `nil` remains `nil`. |
| block order and membership | Copy | Copy | Ordered freeform structure is the template's central reusable definition. |
| `OwnerID` | Retain the authorized internal owner | Retain the authorized internal owner | Conversion remains inside the single-owner boundary; it does not derive ownership from copied content. |
| aggregate ID, `Revision`, `Archived` | New destination state | New destination state | Identity, revision 1, and current lifecycle belong to the new independent aggregate. |

### Block

| Current block field | Session to template | Template to session | Reason |
| --- | --- | --- | --- |
| `Name` | Copy | Copy | The named block is reusable structure. |
| `Intent` | Copy | Copy | The block's purpose is reusable coaching definition. |
| `Notes` | Clear | Clear | Freeform block notes are occurrence notes. Reusable direction belongs in intent, observation lens, or activity content instead of being carried silently from a past delivery. |
| `ObservationLens` | Copy | Copy | What the coach intends to observe is reusable guidance. |
| `AllocationSeconds` | Copy | Copy | The block budget is an editable timing default. `nil` remains `nil`. |
| position | Copy | Copy | Ordering is reusable structure. |
| block ID | New | New | Blocks are independently owned by their destination aggregate. |

### Activity placement and copied progression

| Current placement field | Session to template | Template to session | Reason |
| --- | --- | --- | --- |
| position | Copy | Copy | Activity order is reusable structure. |
| `Title`, `Summary`, `ContentMarkdown` | Deep-copy | Deep-copy | These are plan-owned usable activity content; conversion never refreshes them from the library. |
| `RecommendedDurationSeconds`, `Phase`, `Theme`, `Tags` | Deep-copy | Deep-copy | These fields belong to the owned snapshot and remain informational defaults. |
| copied progressions: `Title`, `ContentMarkdown`, `RecommendedDurationSeconds`, position | Deep-copy in order | Deep-copy in order | Progressions remain usable without a library lookup. |
| `SourceActivityID`, `SourceActivityRevision`, `SourceIdentity` | Copy as provenance | Copy as provenance | Provenance remains informational and is not a foreign-key dependency or refresh instruction. |
| `DurationSeconds` | Copy | Copy | The plan duration is a reusable, editable timing default. `nil` remains `nil`. |
| `LocalNotes` | Clear | Clear | Plan-local freeform notes are occurrence notes and must not silently describe a previous group or delivery. |
| placement and progression IDs | New | New | The destination owns independent snapshots and progression records. |

Template lifecycle fields introduced by CURU-010 follow the same rule: a newly created template is current at revision 1, and a newly instantiated session is current at revision 1. Archive state and recovery copies never cross conversion boundaries.

## Examples

### Session to template

An existing session is titled “U12 support lines — Tuesday,” dated 2026-11-17, with group/context “12 players; wet half pitch,” intent “Recognize and use the second support option,” and a 3,600-second allocation. Its “Main game” block has reusable intent and observation lens, the note “Jamie left early; use bibs next week,” a 1,200-second allocation, and two placements. One placement has a 480-second duration, the local note “Pair Chris with a quieter group,” copied instructions and progressions, and source provenance.

Saving it as a template produces an independent template with:

- the title, intent, 3,600-second allocation, ordered blocks, block intents and observation lenses, block allocations, placement durations, copied activity content/progressions, and provenance;
- no date field, empty group/context, empty block notes, and empty placement-local notes; and
- new template, block, placement, and progression identities with new template lifecycle state.

The old session remains unchanged. Later library edits cannot alter the template snapshot.

### Template to session

Instantiating that template produces an independent current session at revision 1. It starts undated with empty group/context and empty occurrence notes. Its title and intent, ordered blocks, observation lenses, allocations, placement durations, copied activity content/progressions, and provenance are editable copies of the template values. The owner can then enter “U13 festival squad; 18 players,” add a date, adjust timing, and write delivery notes through ordinary session editing.

Changing or archiving the source template afterward cannot change the session. Instantiation does not consult the current activity library, even if a source activity has been edited or archived.

### Empty and partial plans

An undated session with empty context, no allocations, an empty block, or untimed placements remains valid. Conversion preserves reusable empty structure and `nil` timing values; it does not invent dates, context, notes, timing, activities, or prompts.

## Review decision and implementation constraint

The review decision is the complete field map above, especially these deliberate boundaries:

1. group/context clears in both directions;
2. block notes and placement-local notes clear in both directions;
3. intent, observation lens, allocations, and placement durations copy as editable defaults; and
4. owned activity snapshots and provenance deep-copy without a library refresh.

There are no remaining material field-policy questions. CURU-010 implements template schema discrimination, session-to-template conversion, authoring, recovery, archive behavior, routes, and transactional copy isolation. CURU-027 implements the template-to-session direction directly without per-field prompting, inheritance, shared mutable records, or implicit library synchronization.
