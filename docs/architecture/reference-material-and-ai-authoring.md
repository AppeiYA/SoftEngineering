# Reference material and AI authoring architecture

Status: design document. This is a planning artifact. No Go code, migration,
route, domain model or test was changed to create it.

Related roadmap: `docs/roadmap/backend-implementation-roadmap.md`.

## 1. Purpose and product context

The platform has three connected capabilities:

1. Structured, human-curated Software Engineering learning.
2. An embedded AI tutor that explains, demonstrates, questions, generates
   exercises and evaluates understanding, grounded in the official lesson.
3. AI-assisted lesson authoring that transforms reference materials into
   original, validated, human-reviewed curriculum.

This document specifies capability 3. Authoring is a separate application and
domain capability from tutoring. It shares only provider-independent AI
infrastructure with the tutor (language model port, prompt and model
versioning, usage metering, quotas, structured output handling, error
mapping). It does not read or write tutor conversations, and the tutor never
writes authoring data or curriculum.

The authoring workflow is fixed:

```
Original references
    -> Extraction
    -> Source Analysis
    -> Curriculum Mapping
    -> Lesson Generation
    -> Validation
    -> Human Review
    -> Existing Lesson version lifecycle
```

AI output is original educational material grounded in references. It is not
a copy of a textbook chapter. No AI output reaches students without human
review through the existing Lesson lifecycle.

## 2. What already exists in the repository

The design builds on existing aggregates and must not duplicate them:

- `domain/referencesource`: `ReferenceSource` aggregate with metadata, access
  policy (`public`, `private_upload`, `licensed_internal`, `restricted`),
  copyright policy fields (`allow_processing`, `allow_quotation`,
  `allow_redistribution`, `max_excerpt_chars`), rights holder, licence note,
  `owner_id` (text today), status (`active`, `archived`) and one or more
  `SourceAsset` records (storage key, filename, content type, size, checksum,
  status `active`/`superseded`/`quarantined`). Migration `000004`.
- `domain/sourceextraction`: `Extraction` aggregate: one immutable extraction
  attempt for one exact asset (`asset_checksum`), with extraction number,
  status (`pending`, `running`, `succeeded`, `failed`, `superseded`), parser
  name and version, `artifact_ref` for full text in object storage, failure
  reason, and ordered `Segment` records with locators (page, slide, paragraph,
  character ranges), labels, `order`, `text_hash` and a short `preview`.
  Migration `000005`. Segment primary key is `(extraction_id, id)`.
  An extraction succeeds at most once per `(source_id, asset_id,
  asset_checksum, parser_name, parser_version)`.
- `domain/lesson`: `Lesson` aggregate with `LessonVersion` history
  (`VersionNumber`), lifecycle `draft`, `in_review`, `approved`, `rejected`,
  `published`, current published version pointer, learning objectives,
  sections and content blocks. Migration `000003`.
- `usecases/source`, `usecases/sourceextraction`, a PostgreSQL `jobs` queue
  with unique `idempotency_key`, `FileStorage` and `DocumentExtractor` ports.

What does not exist yet: source and extraction HTTP handlers, a worker
command, PDF/slide extractors, any analysis/mapping/generation/validation/
application domain, and any AI code.

## 3. Vocabulary and ownership

| Concept | Meaning | Owner (planned) |
|---|---|---|
| Reference source | Bibliographic record and policy for source material | `domain/referencesource` (exists) |
| Source asset | Metadata of one exact uploaded file with checksum | `domain/referencesource` (exists) |
| Extraction | One immutable attempt to turn one asset into located segments | `domain/sourceextraction` (exists) |
| Extraction segment | Located unit inside one extraction, key `(extraction_id, segment_id)` | `domain/sourceextraction` (exists) |
| Source analysis | Structured notes on concepts, terminology, difficulty and prerequisites, tied to exact extraction segments | new `domain/sourceanalysis` |
| Evidence item | One claim reference that points at one exact segment of one analysed extraction | entity inside `domain/sourceanalysis` |
| Curriculum map | Plan that maps analyses to topics, lesson candidates, objectives and ordering for a course or chapter | new `domain/curriculum` |
| Generation run | One attempt to generate a lesson artifact from defined inputs | new `domain/authoring` (or `domain/generation`) |
| Artifact | Immutable generated content and its checksum | entity inside generation run |
| Validation report | Result of automated checks on one artifact | entity/value linked to run and artifact |
| Application receipt | Durable record that an artifact was written into one target Lesson draft version | new `domain/authoring` or `domain/application` |
| Lesson version | Official curriculum content version and its review state | `domain/lesson` (exists, unchanged) |

Authoring domains never become owners of lesson content. Once content is
applied to a Lesson draft, the Lesson aggregate is the single owner of that
content.

## 4. Extraction, source analysis and exact provenance

### 4.1 Extraction rules

- Extraction is repeatable and versioned. A new parser version or a new asset
  creates a new `Extraction`. A succeeded extraction is never modified; a
  newer one supersedes it with status `superseded`.
- A source with `allow_processing = false` must not be extracted for analysis.
  The extraction use case or the analysis start use case checks the policy and
  refuses with a conflict/invalid error. Recheck at each stage that reads
  source content.
- Each extraction records the exact asset checksum it processed, parser name
  and version, and the artifact reference of the full extracted text. The
  artifact bytes are not copied into analysis records.
- Segments are identified only by the pair `(extraction_id, segment_id)`.
  A segment ID alone is not unique across extractions.
- Archiving a source stops new work. It does not delete sources, assets or
  extractions. Hard deletion of an analysed source must not be introduced
  because it would break provenance.

### 4.2 Source analysis aggregate

A source analysis is created for a defined set of inputs: one or more exact
extraction IDs, plus a prompt version and model version. It contains:

- identity and author/owner;
- the exact set of analysed extraction IDs and each extraction's
  `asset_checksum`, parser version and artifact reference;
- an input fingerprint (section 6.2 style hash over extraction IDs, asset
  checksums, parser versions, prompt ID/version, model provider/ID and
  parameters);
- status (`pending`, `running`, `succeeded`, `failed`, `superseded`);
- structured findings: concepts, terminology, difficulty, prerequisites,
  suggested topics, each with a stable local ID;
- evidence items, each with a stable local ID, a short claim summary in the
  author's own words, and an exact reference to one segment;
- prompt/model metadata and creation/finish times.

An analysis is immutable once `succeeded`. Corrections create a new analysis
that supersedes the old one. Reusing an analysis in several mappings or runs
is allowed and expected, because it is a reusable record of what was read.

### 4.3 Evidence relationships

Every evidence item must prove that the referenced segment belongs to the
extraction that was analysed:

- The evidence row stores `(extraction_id, segment_id)` together with a
  snapshot of `text_hash`, locator fields and a short preview at analysis
  time. The `text_hash` snapshot lets the system verify the referenced text
  still hashes to the same value.
- The evidence row has a database foreign key
  `(extraction_id, segment_id) -> source_extraction_segments(extraction_id, id)`
  (composite, matching the existing primary key). A segment ID from a
  different extraction cannot satisfy this key, so evidence cannot point
  outside its extraction.
- The evidence row also belongs to the analysis. An analysis records its
  analysed extraction set in an `analysis_extractions` relation (or an
  equivalent checked structure). An invariant, enforced in the use case and
  by a constraint/trigger or by a relational key, states:
  `evidence.extraction_id` is in the analysis's analysed extraction set.
  This prevents an analysis from silently attaching evidence from an
  extraction it did not declare.
- The FK from evidence to segments uses `ON DELETE RESTRICT`. Extractions are
  superseded, not deleted. This makes lost provenance visible as a constraint
  failure instead of a silent dangling reference.
- No evidence item may exist without a segment reference. "Model said so"
  without a segment is not evidence. A finding that is general knowledge of
  the model must be marked as such, not as source evidence, and must not be
  required for validation coverage.
- Evidence stores references and short previews, not long copies of source
  text. The full segment text stays in the extraction artifact in object
  storage.

## 5. Curriculum mapping and historical behaviour

A curriculum map turns one or more analyses into a plan: topics, lesson
candidates, objectives, ordering, target course and target chapter. It is a
planning record, not a live structural object.

### 5.1 Mapping record

- Identity, author, revision number (a completed map is immutable; edits
  create a new revision or supersede the old one).
- References to the analysis IDs it uses and their input fingerprints.
- Target placement recorded as values, not restrictive foreign keys:
  `course_id`, `chapter_id` (optional), planned lesson candidate IDs/titles,
  planned positions/order, and optional `lesson_id` if mapping onto an
  existing lesson.
- A structure snapshot: the course aggregate version and the chapter IDs,
  positions, titles and published status at mapping time, plus the lesson IDs
  and positions in the affected chapters.
- A mapping input fingerprint over analyses, revisions, target structure
  snapshot, prompt version and model version.

### 5.2 When chapters change

Chapters have stable identity (Phase 0 reconciliation keeps chapter IDs
across renames, moves and publishes). Mappings therefore keep their
historical `chapter_id`.

- Rename, reorder, publish or unpublish of a chapter does not delete or
  rewrite mappings. The mapping stays a historical record of the plan.
- Moving or renaming a lesson, or adding lessons, changes the structure
  snapshot. Before a mapping is used for a new generation run, the system
  compares the recorded structure snapshot with the current course and
  chapter state. If they differ, the mapping is marked stale for new use.
  The author must explicitly revalidate or create a new mapping revision.
  Stale mappings are never used silently.
- Existing generation runs keep the input snapshot they started with. They
  are not invalidated retroactively, and their artifacts and reports stay
  readable.

### 5.3 When a chapter is removed

- Removing a chapter that still has lessons is blocked by the database
  constraint and reported as `409 chapter_has_lessons` (roadmap Phase 0). It
  does not happen through normal course mutations.
- Removing an empty chapter does not cascade into authoring tables. Mappings
  that target that chapter remain stored with their historical chapter ID and
  snapshot. They become stale and cannot be used for new generation, because
  the current structure no longer contains the target chapter.
- A later mapping can plan the same content into another chapter. Historical
  analyses, mappings and generation runs are kept for audit and reuse.
- Lesson moves between chapters (future or existing Lesson operations) are
  handled the same way: the mapping records the lesson and chapter IDs; a
  mismatch with the current structure makes the mapping stale for new runs.

## 6. Lesson generation runs

### 6.1 Run identity and lifecycle

A generation run is one immutable-input attempt to create a lesson artifact.
It has:

- a generated run ID (stable, never reused);
- an idempotency key, reused from the `jobs` table mechanism
  (`jobs.idempotency_key` unique). The key is derived from the full input
  identity and the requested target;
- a lifecycle status: `pending`, `running`, `succeeded`, `failed`,
  `cancelled`, `superseded`.

A retry with the same idempotency key returns the existing run and does not
create a second run or artifact. A different prompt version, model, analysis
revision, mapping revision or target creates a new run with a different
idempotency key. Runs are records; they are not edited in place after
finishing.

### 6.2 Inputs and input fingerprint

The run stores its exact inputs:

- analysis IDs and their revisions/input fingerprints;
- curriculum map ID and revision, plus its structure snapshot;
- target: existing `lesson_id` and target `lesson_version_number` (when the
  artifact is destined for an existing lesson), or a planned new lesson
  candidate in the map;
- prompt ID and prompt version;
- model provider, model ID and generation parameters (temperature, limits);
- relevant source policy snapshot: for each source involved, the
  `allow_processing`, `allow_quotation`, `allow_redistribution` and
  `max_excerpt_chars` values that governed the run;
- output schema version for structured generation.

The input fingerprint is a hash over all of these. It identifies the run's
inputs for idempotency, audit and stale-input detection. It is not proof that
anything was written to a Lesson (section 9.4).

### 6.3 Artifacts

- The model output is stored as an immutable artifact with a content checksum
  (for example SHA-256), schema version, prompt/model metadata, token usage
  and creation time.
- The artifact holds the generated draft content in a structured shape that
  maps to the Lesson aggregate: title, introduction, objectives, sections and
  content blocks. It is not a Lesson row and it does not change any Lesson.
- Failed or invalid outputs may be stored as failed artifacts for debugging
  and evaluation, clearly marked as not applicable.
- Multiple attempts of the same run (provider retries, repair of invalid
  JSON) are recorded as attempts under one run ID. Only one attempt can
  become the successful artifact of the run.

### 6.4 Validation reports

Validation runs on an artifact before human review. The report is stored and
linked to the run, the artifact checksum, the validation rule version and the
prompt/model metadata.

Checks at minimum:

- structural validity through the Lesson domain constructors and value
  objects (titles, introductions, objective descriptions and cognitive
  levels, section titles, block types, metadata requirements for diagram,
  code and image blocks, content length limits);
- presence of required sections and learning objectives;
- block and length limits;
- language check against the configured lesson language;
- copyright policy checks (section 8);
- evidence coverage: which sections/blocks/objectives have supporting
  evidence, and whether required coverage is met;
- no unreferenced external text or copied passage.

Each report has an overall result (`passed`, `failed`, `warnings`) and item
results with codes, messages and references to the affected block or evidence.
A failed validation blocks application. A warning does not block unless the
rule is configured as blocking. The validation report does not approve a
draft; human review still happens in the Lesson lifecycle.

## 7. Copyright policy enforcement and evidence traceability

Policies already exist on `ReferenceSource`: `allow_processing`,
`allow_quotation`, `allow_redistribution`, `max_excerpt_chars`, plus
`access_policy`, `rights_holder` and `license_note`.

Enforcement points:

1. **Before extraction and analysis.** If `allow_processing` is false, the
   source must not be extracted for analysis or sent to a model. Archive
   status blocks new work.
2. **Before model calls.** Only segments from sources whose policy snapshot
   allows processing may be sent to the AI provider. The run records the
   policy snapshot that governed the call. A later policy change does not
   silently change the recorded run; a new run reads the new policy.
3. **During generation.** The prompt states that the model must produce
   original material and must not reproduce long passages. The model receives
   segment previews/text needed for the task, not whole restricted sources.
4. **During validation.** The validator checks generated content against
   source text:
   - any quoted passage longer than `max_excerpt_chars` fails;
   - any quoted or near-identical passage requires `allow_quotation = true`;
   - reproduced source text in content intended for publication requires
     `allow_redistribution = true`, or the validator flags it as blocking;
   - content must be original enough: long verbatim n-gram matches and
     copied section structures are flagged;
   - a passage with no source evidence must not be presented as sourced.
5. **Evidence traceability.** Every generated block or objective that relies
   on a source records evidence references in the artifact and in the
   validation report. Evidence references keep the chain:
   lesson draft block -> generated artifact -> evidence item ->
   `(extraction_id, segment_id)` -> extraction (asset checksum, parser
   version) -> source asset -> reference source and policy snapshot.
6. **Publication surface.** Student-facing lesson views show only the
   published Lesson content. They never show source files, extraction text or
   authoring evidence. Any short quote inside a published lesson must still
   obey the source policy recorded when it was generated; redistribution
   without permission is a blocking validation failure.

## 8. Human review and the existing Lesson lifecycle

The Lesson lifecycle is the review workflow:

- A generated artifact becomes Lesson content only through an explicit
  application into a target Lesson draft version (section 9).
- The author reviews the draft with its generation run, artifact, evidence
  and validation report visible next to it.
- Submit for review, approve, reject with reason, return rejected to draft and
  publish use the existing Lesson domain operations and Phase 4 API.
- Authoring never approves, submits or publishes automatically.
- A rejected draft can be revised by the author through normal Lesson
  operations, or a new generation run can produce a new artifact for a new
  explicit application.

## 9. Generation-to-Lesson application

Application is the only step that writes generated content into a Lesson. It
is a recoverable workflow with an atomic receipt.

### 9.1 Preconditions

Application is allowed only when all of these hold:

- the generation run is `succeeded` and has one chosen artifact;
- the artifact has a current validation report with a non-blocking result;
- the caller is an authorised author for the target course/lesson;
- the target Lesson exists and belongs to the expected course/chapter;
- the target Lesson version exists, is the active candidate version and is
  in status `draft`;
- the target Lesson version number equals the expected target version number
  supplied by the caller;
- the expected aggregate version (`lessons.version` / ETag) supplied by the
  caller equals the stored aggregate version;
- the artifact checksum matches the chosen artifact;
- no application receipt already exists for the same idempotency key, and
  the target-version rule below allows the write (open decision in the
  roadmap: one receipt per target version or explicit replace with a newer
  expected version).

### 9.2 No automatic draft creation, submission or publication

- Application never creates a `Lesson` and never creates a `LessonVersion`.
  The target draft version must already exist. Creating the draft (new
  lesson, or `CreateDraftFromPublishedVersion`) is a separate explicit author
  action in its own transaction, before application. A future convenience
  use case "create draft from run" must be a distinct use case with its own
  explicit call, not a side effect of application.
- Application does not submit for review, approve, reject or publish.
- Application never changes the published version: `current_published_version`
  stays the same, and published `lesson_versions`, objectives, sections and
  content blocks are not modified or deleted.
- Application never changes lesson position or chapter placement unless the
  artifact is explicitly applied to an existing draft version and the draft
  operation allows title/content changes only. Placement stays under normal
  Lesson operations.

### 9.3 Transaction boundary and receipt

The Lesson content write and the application receipt must commit in one
database transaction:

1. Begin a read-write transaction.
2. Load the target Lesson aggregate with its stored version (guarded, as the
   repository does today). Verify target version number and draft state,
   aggregate expected version, artifact checksum and validation state again
   inside the transaction, so concurrent changes cannot slip between check
   and write.
3. Apply the artifact content to the target draft version in the domain
   aggregate (title, introduction, objectives, sections, content blocks).
   The domain validates all rules through its constructors.
4. Perform the same guarded aggregate write `LessonRepository.Update` does
   today: `UPDATE lessons ... SET ... version = version + 1 WHERE id = $1 AND
   version = $expected`, then replace the Lesson's child rows (versions,
   objectives, sections, content blocks). This stays compatible with the
   current whole-aggregate replace strategy.
5. Insert the application receipt in the same transaction.
6. Insert or update evidence links for the applied draft version in the same
   transaction, or store them by value in the receipt/artifact relation
   without foreign keys to child rows (section 9.5).
7. Commit. Only after a successful commit is the response success.

The application receipt records at minimum:

- application ID and idempotency key (unique);
- generation run ID and artifact checksum;
- validation report ID/result;
- target `lesson_id`, target `lesson_version_number`;
- expected aggregate version before the write and the resulting aggregate
  version after the write;
- actor (author user ID);
- prompt ID/version, provider, model ID;
- applied timestamp and a result summary.

A unique constraint on the idempotency key guarantees one receipt per
application attempt. A unique constraint on `(target_lesson_id,
target_lesson_version, artifact_checksum)` or a stronger per-target rule
prevents the same artifact from being applied twice through different keys
under the chosen policy.

### 9.4 Why a checksum alone is not proof that an application occurred

A checksum proves only content identity. It does not prove that a write
happened, that it committed, where it was written, when, by whom, or against
which target version:

- The checksum can be computed before any database write. A crash before the
  transaction commits leaves the checksum known but no Lesson change.
- The same content could be generated by another run, or typed by an author,
  and produce the same checksum without any application.
- After a crash following a commit, the client or worker cannot tell from the
  checksum whether the transaction committed or rolled back. Reading Lesson
  rows and comparing content is not proof either: a draft could coincidentally
  match, or be edited by a human immediately after.
- A checksum carries no target version, no aggregate version guard and no
  actor, so it cannot detect a stale write or an application to the wrong
  version.

The receipt is durable evidence written by the same transaction as the
Lesson write. If the transaction committed, the receipt exists. If it did
not commit, the receipt does not exist. Recovery uses the receipt, not the
checksum.

### 9.5 Compatibility with `LessonRepository` strategy

Current `LessonRepository.Update` opens its own transaction and deletes and
reinserts all child rows of the lesson. Requirements that follow:

- **Shared transaction boundary.** The current repository port
  (`Create`, `Update`, `FindByID`, `ListByChapter`) cannot join an outer
  transaction. Phase A3 must introduce a transaction boundary that lets the
  application use case run the Lesson update, the receipt insert and the
  evidence-link write in one transaction. Options: a unit-of-work/transaction
  manager port that hands a transaction to repository methods, or an
  application-specific outbound port/method (for example
  `ApplyArtifact(ctx, storedLesson, receipt, evidenceLinks)` implemented by a
  PostgreSQL adapter that runs the existing update statements and the receipt
  insert in one `pgx.Tx`). This is a code change for Phase A3, not part of
  this documentation task.
- **Receipts and evidence links must survive Lesson replacement.** Because
  `Update` deletes and reinserts `lesson_versions`, `learning_objectives`,
  `lesson_sections` and `content_blocks`, authoring tables must not depend on
  those child rows with restrictive foreign keys. Store `lesson_id` and
  `lesson_version_number` as plain values in the receipt and evidence-link
  tables, with no FK to child rows (or `ON DELETE CASCADE` only if loss on
  Lesson delete is acceptable; receipts are audit records and should not be
  cascade-deleted by content updates). The only stable FK is to `lessons(id)`
  if a lesson FK is desired, and it must not block the replace, which only
  updates the parent row.
- **Evidence links remain tied to the artifact and receipt.** They point to
  immutable segments by `(extraction_id, segment_id)` and to the receipt/run,
  and to lesson content by stable values (lesson ID, version number, block
  ID). This keeps deletion/reinsertion of `content_blocks` from breaking
  provenance.
- **Published rows stay untouched.** The guarded update replaces child rows
  for all versions as it does today, but the aggregate content of the
  published version is not changed by the application. The use case checks
  that only the target draft version was changed. A verification step before
  commit compares published-version content with the loaded snapshot and
  refuses with a conflict if it differs.

### 9.6 Recovery after a crash

Scenarios:

| Scenario | State after crash | Recovery |
|---|---|---|
| Crash before transaction commit | No Lesson change, no receipt | Retry with the same idempotency key. Execution starts again, checks preconditions and applies once. |
| Crash after transaction commit, before HTTP/worker response | Lesson draft updated, aggregate version incremented, receipt exists | Retry with the same idempotency key. The use case looks up the receipt first and returns its stored result (applied, target version, new aggregate version) without writing again. |
| Crash after Lesson write but before receipt (impossible by design) | Not possible if both are in one transaction | If this ever occurred, it would be a design failure and must be fixed. Do not try to recover by comparing checksums. |
| Client retries with a different idempotency key | Receipt exists for the target/artifact | Return conflict `application_already_exists`; do not overwrite. |
| Concurrent author edits the draft while application runs | One transaction commits first, the other sees stale aggregate version conflict | The loser gets `409 lesson_conflict`, no partial write, and can reload and retry. |
| Crash during LessonRepository child replacement | Transaction rolls back, including receipt | Retry safely. |
| Validation report missing/expired or artifact invalid | Application refused before write | No recovery needed; author requests new validation or new run. |
| Target draft was submitted/published before retry | Preconditions fail | Return conflict; do not modify non-draft versions. |

Recovery rule: always look up the receipt by idempotency key first. If it
exists, return its recorded outcome. If it does not, run the single
transaction again under the same guarded checks. Never infer success from
content checksums.

## 10. Failure scenarios across the workflow

| Stage | Failure | Behaviour |
|---|---|---|
| Source upload | checksum duplicate, unsupported type, storage error | No source/asset change or clear error; no extraction start. |
| Extraction | parser failure, timeout, worker crash | Extraction marked failed with reason (or stays pending/running with lease expiry and retry); no analysis can reference an unfinished extraction. |
| Source analysis | provider unavailable, invalid structured output, policy disallowed | Run fails with mapped error; no succeeded analysis; retry with same idempotency key reuses run identity. |
| Curriculum mapping | stale structure snapshot, missing analysis | Mapping refused or marked stale for new runs; no silent use. |
| Lesson generation | provider error, schema-invalid output, duplicate job | Failed/retry attempts under one run; no duplicate runs or artifacts; no Lesson write. |
| Validation | copyright violation, structural failure, missing evidence | Blocking report; application refused. |
| Application | stale aggregate version, wrong target version, non-draft target, duplicate receipt, crash | Conflict or idempotent recovery per section 9.6; never partial. |
| Human review | rejection, return to draft | Normal Lesson lifecycle; no authoring data deleted. |

## 11. Planned persistence outline (supporting the invariants above)

This is an outline of planned tables, not a simplification of the workflow:

- `source_analyses`: analysis identity, owner, status, input fingerprint,
  prompt/model metadata, timestamps.
- `analysis_extractions`: analysis ID -> exact extraction IDs (composite key),
  plus extraction checksum/parser snapshot.
- `source_analysis_evidence`: analysis ID, evidence ID, `extraction_id`,
  `segment_id`, text hash and locator snapshot; FK
  `(extraction_id, segment_id)` to segments; invariant that evidence
  extraction belongs to the analysis's extraction set.
- `source_analysis_findings`: structured findings in the author's words.
- `curriculum_maps`: identity, author, revision, analysis refs, target
  course/chapter/lesson IDs as values, structure snapshot, input fingerprint,
  status.
- `generation_runs`: run ID, idempotency key, inputs, input fingerprint,
  prompt/model versions, policy snapshot, status, timestamps.
- `generation_attempts` / `generation_artifacts`: attempt history, artifact
  content/checksum, schema version, token usage, metadata.
- `validation_reports`: run/artifact references, rule version, result and
  item results.
- `application_receipts`: application ID, idempotency key, run/artifact
  references, target lesson ID and version number, expected and resulting
  aggregate versions, actor, result, timestamp. No restrictive FK to Lesson
  child rows.
- `lesson_content_evidence_links`: lesson ID, version number, block/objective
  ID, receipt ID, evidence item and segment reference by value; survives
  LessonRepository child replacement.
- Reuse existing `source_extractions`, `source_extraction_segments`,
  `reference_sources`, `reference_source_assets`, `jobs`, `lessons`.

Transaction boundaries:

- source/asset registration and upload metadata: one transaction;
- extraction lifecycle transitions: existing repository transactions;
- analysis creation and evidence inserts: one transaction (immutable once
  succeeded);
- mapping creation and revision: one transaction;
- generation run creation + job enqueue: one transaction or idempotent job
  key (existing queue pattern);
- artifact and validation report: separate immutable writes linked by IDs;
- application: Lesson aggregate update + receipt + evidence links in one
  transaction (section 9.3).

## 12. Open decisions linked to this design

The roadmap keeps the full list. Authoring-specific open points are:

1. How the target draft is created before application: explicit author
   "create empty draft" step, or a separate explicit "create draft from
   generation run" use case (never inside application).
2. Whether archiving a source after a successful run blocks later application
   of that run's existing artifact (recommended: only blocks new analyses and
   runs).
3. Whether more than one artifact may be applied to the same draft version
   with a new expected aggregate version, or one receipt per target version
   is final.
4. Retention policy for failed, cancelled or superseded runs and artifacts.
5. Extraction formats needed for the first authoring pilot (text, PDF,
   slides).
6. Data processing and privacy terms for source content sent to an AI
   provider, especially for `licensed_internal` and `restricted` sources.
