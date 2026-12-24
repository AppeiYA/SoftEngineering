# Backend implementation roadmap

Status: updated after the Phase 3, A1, 4 and the first part of A3 landed.
The review base of sections 1 to 8 is still commit `8aa985c`; the sections
below are the plan and their wording is kept, except where a note names the
newer state.

Completed phases, in code on the implementation branch:

- **Phase 0** - chapter reconciliation, `ErrChapterHasLessons` and the
  `chapter_has_lessons` conflict.
- **Phase 1** - database wiring in `cmd/api`, `/ready`, aggregate versions and
  `ETag` on the Course routes.
- **Phase 2A** - public discovery: `/public/courses` and
  `/public/courses/:courseID`.
- **Phase 2B** - author management under `/me/courses`, with owner checks.
- **Phase 3** - users, authentication, roles and course ownership.
- **Phase A1** - provider-independent AI foundation: language-model port, the
  OpenAI-compatible adapter and the `ai_usage` table.
- **Phase 4** - the author Lesson API (content, objectives, sections, blocks,
  review lifecycle) and the public lesson reads.
- **Phase 7A** - CI with a Docker-free unit job and a Postgres integration
  job.
- **Phase A3, first part** - the reference source and extraction HTTP API,
the generic job worker command, and the source analysis stage (domain,
migration `000008`, repository, use cases, routes and its worker job).

Next: curriculum mapping and lesson generation with validation and the
application receipt (the rest of Phase A3). Phase A2 (tutor), Phase 5
(progress), Phase 7B (Docker and deployment) and Phase 6 (PWA) follow.

This document replaces the earlier roadmap draft. The previous draft assumed
that the repository held only Course and Chapter work. That is no longer true.
Lesson, Reference Source and Source Extraction now exist in code.

Related document: `docs/architecture/reference-material-and-ai-authoring.md`
(the full AI authoring design, created with this revision).

## 1. Product vision and capabilities

This is not a learning management system with a chatbot. It is an AI-powered
Software Engineering learning platform with three connected capabilities:

1. **Structured, human-curated learning.** Courses, chapters, lessons,
   sections and content blocks, with a human review and publication
   lifecycle.
2. **An embedded AI tutor.** It explains, demonstrates, asks questions,
   generates exercises and evaluates understanding. It stays grounded in the
   official published lesson.
3. **AI-assisted lesson authoring.** It turns reference material into
   original, validated, human-reviewed curriculum through the existing Lesson
   version lifecycle.

Architecture rules that follow from the vision:

- AI tutoring and AI authoring are separate application and domain
  capabilities. They have their own domains, ports, use cases and data. They
  do not call each other's domains directly.
- They share provider-independent AI infrastructure from Phase A1: the
  language-model port, prompt and model versioning, usage metering, quotas,
  structured output handling and error mapping.
- The AI tutor never writes curriculum. The AI authoring flow never publishes
  without human review.
- Student progress is a separate domain and is not part of Course or Lesson.
- AI authoring output enters the existing Lesson version lifecycle
  (`draft -> in_review -> approved -> published`) and does not replace it.

## 2. Actual repository status

Inspection base: working branch fast-forwarded from `29accf4` to `origin/main`
`8aa985c`.

| Component | What exists | What is missing |
|---|---|---|
| Course domain | `internal/domain/course`: `Course` aggregate root, ID, title, summary, status, chapters, publish/unpublish rules, chapter operations. Unit tests. The aggregate holds no version field. | Nothing for this phase. |
| Chapter domain | `internal/domain/chapter`: chapter entity inside the Course aggregate, position, status, title. Unit tests. | Nothing. Chapter has no content by design. |
| Course ports | `internal/ports/inbound/course_ports.go` (12 interfaces), `course_models.go` (plain models), `internal/ports/outbound/course_repository.go` (`StoredCourse`, `CourseFilter`, `ErrCourseConflict`). | No aggregate version in inbound models or mutation inputs. No `ErrChapterHasLessons`. |
| Course use cases | `internal/usecases/course`: 12 use cases, optimistic locking inside one request, error mapping, tests. | No client-supplied expected version. No mapping for a chapter-with-lessons conflict. |
| Course persistence | `internal/adapters/outbound/postgres/course_repository.go` (guarded `UPDATE`, version bump, read-only REPEATABLE READ reads), migrations `000001`, `000002`. | No stable-identity chapter reconciliation. `Update` deletes all chapter rows and reinserts them. |
| Lesson domain | `internal/domain/lesson`: `Lesson` aggregate root, version history (`LessonVersion`, `VersionNumber`), status lifecycle (`draft`, `in_review`, `approved`, `rejected`, `published`), `learning_objectives`, `lesson_sections`, `content_blocks` (text, example, callout, diagram, image, code, comparison, reflection, exercise, summary), operations for all of them, unit tests. The aggregate holds no persistence version field. | Nothing at domain level. |
| Lesson persistence | `internal/adapters/outbound/postgres/lesson_repository.go` (guarded update, whole-aggregate replace in one transaction, read-only reads), migration `000003_create_lessons`, `tests/integration/lesson_repository_test.go`. `StoredLesson.Version` is the aggregate row version; `LessonVersion.Number()` is the content version number. | No reconciliation on update. The repository opens and commits its own transaction, so another write cannot join that transaction through the current port. |
| Lesson inbound side | Only `internal/ports/outbound/lesson_repository.go`. | No inbound ports or models, no `usecases/lesson`, no HTTP handlers, no wiring, no client-facing version or ETag. |
| Reference material | `internal/domain/referencesource` (source, assets metadata, access and copyright policy fields `allow_processing`, `allow_quotation`, `allow_redistribution`, `max_excerpt_chars`, status), repository, migration `000004`, inbound ports and models, `usecases/source` (8 use cases), use-case tests. | No HTTP handlers, no wiring, no production file storage. |
| Source extraction | `internal/domain/sourceextraction` (extraction attempts with `asset_checksum`, parser name/version, artifact reference, ordered segments with locators and text hashes), repository, migration `000005`, `usecases/sourceextraction` (start, get, list, process, worker), text extractor adapter, local filestore adapter, PostgreSQL `jobs` queue adapter with `idempotency_key`, tests. Segment primary key is `(extraction_id, id)`. | No HTTP handlers, no worker command, no PDF or other format adapter, no wiring. |
| HTTP adapter | `internal/adapters/inbound/http`: health handler, middleware, router, server, response envelope, error mapping, handler tests. | No course, lesson, source or extraction routes. `/ready` is missing. No response `ETag` or version fields. |
| API entrypoint | `cmd/api/main.go` builds config, logger, health use case and HTTP server. | Does not open the database, does not build any repository, id generator or domain use case, does not close a pool. |
| Configuration, DB pool, ID generation | `internal/config` (HTTP, log, database settings; `APP_ENV` is `development`, `production` or `test`), `postgres.OpenPool` (pings the database and returns an error when it is unreachable), `idgen` UUID v4 generator with tests. `DATABASE_URL` is optional today. | Nothing blocking. Config has no test file. `cmd/api` does not enforce a database URL. |
| Migrations runner | `cmd/migrate` (`up`, `down N`, `version`), embedded SQL via `migrations.FS`. | Nothing. |
| Integration tests | `tests/integration`: `TestMain` starts PostgreSQL `16-alpine` through testcontainers, applies embedded migrations, tests every repository, the job queue and migration up/down. | Depends on Docker. **Done:** the suite skips with a clear message when Docker is missing, and `REQUIRE_DOCKER_TESTS=1` makes CI fail instead of skipping. |
| `docs/architecture/reference-material-and-ai-authoring.md` | Created by this revision. | Follow-up code work is in Phase A3. |
| AI code | None. The `jobs` queue, worker pattern, logging, error model and source extraction model can support AI work. | All AI ports, domains, use cases, adapters, tables and tests. |
| CI | No `.github/workflows` or other CI configuration. | Basic CI workflow and Docker-enabled integration job. |

Verification done during the first review: `go build ./...` and `go vet ./...`
pass. Unit tests under `internal/...` and `migrations/...` pass at `8aa985c`.
Integration tests under `tests/integration` were not run, because this
environment has no Docker. This revision changes documentation only; no Go
check was needed.

Repository facts that conflict with or constrain the decisions in this
revision:

- `DATABASE_URL` is optional in `internal/config` and `.env.example` says to
  leave it empty while no database is wired. The Phase 1 recommendation below
  makes it mandatory for `cmd/api`; `cmd/migrate` already rejects an empty
  URL. Code must enforce this in `cmd/api` later. The comment in
  `.env.example` must be updated at the same time.
- `StoredCourse.Version` and `StoredLesson.Version` exist only in outbound
  ports. The inbound models `CourseDetailView` and `CourseListItem` do not
  expose a version, and no mutation input accepts one. Client-visible
  concurrency needs a port and model change in Phase 1 (Course) and Phase 4
  (Lesson), not only an HTTP header.
- `Course` has no knowledge of lessons, by design. It cannot check whether a
  chapter has lessons. The database foreign key is the final protection, and
  the repository translates it to a named error (section 5).
- `LessonRepository.Update` deletes and reinserts all versions, objectives,
  sections and content blocks, and it owns its transaction internally. An
  atomic authoring application receipt needs one transaction boundary shared
  by the Lesson write and the receipt write. The architecture document gives
  the design and the Phase A3 work item; no code is changed now.
- `Course` has no owner column. `reference_sources.owner_id` is plain text
  with no user table. Ownership work in Phase 3 must align both.
- `tests/integration` exits with code 1 when Docker is missing. The unit test
  command must exclude that package until the harness is changed to skip
  without Docker (section 13).
- `migrations/README.md` described integration tests under
  `internal/adapters/outbound/postgres` with `TEST_DATABASE_URL`. **Done:** the
  README now names `tests/integration`, testcontainers, Docker and
  `REQUIRE_DOCKER_TESTS`, and states that `TEST_DATABASE_URL` is not used.
- `reference_sources.archived` does not delete data, which is compatible with
  provenance retention. Hard deletion of an analysed source must not be
  introduced.

## 3. Domain boundaries to preserve

```
Course -> Chapters -> Lessons -> Sections -> Content Blocks
```

| Concept | Owner | Rule |
|---|---|---|
| Course | `domain/course` | Organises a learning programme. Owns chapters. |
| Chapter | `domain/chapter` (inside Course) | Organises topics in a course. Holds no learning content. |
| Lesson | `domain/lesson` | Owns learning content and its version lifecycle. |
| Learning objectives | `domain/lesson` | Belong to one lesson version. |
| Sections and content blocks | `domain/lesson` | Represent lesson material. Types and metadata are validated in the domain. |
| Reference source, assets, extraction | `domain/referencesource`, `domain/sourceextraction` | Source material for authoring. Never shown to students directly. |
| Student progress | new `domain/progress` (later phase) | Separate student-facing responsibility, keyed by IDs. Not part of Course or Lesson. |
| AI conversations | new `domain/tutoring` (later phase) | Student-facing tutor state. Never stored in Lesson. Never writes curriculum. |
| AI authoring runs | new domains (later phase) | Analysis, mapping, generation, validation, provenance, application receipt. Produce drafts for the existing Lesson lifecycle. |

Rules:

- Do not add content fields to `course_chapters`. The Lesson aggregate
  already owns content.
- Do not move Lesson responsibilities (versions, objectives, sections,
  blocks, review states) into Course or Chapter.
- Keep `StoredX` and the version out of the domain. Keep JSON tags out of
  domain, ports and use cases.
- Course domain rules must not depend on database state or on the Lesson
  domain. A database constraint can be the final protection, and the
  repository can translate its failure to a named error. The domain stays
  pure.

## 4. Contradictions between the earlier roadmap and the code

1. **"A chapter holds only a title, so add chapter content."** Not true.
   Lesson already owns content, sections, content blocks, objectives and the
   full version lifecycle. No chapter content model may be added.
2. **"Only the course use cases exist."** Source material use cases
   (`usecases/source`) and extraction use cases (`usecases/sourceextraction`)
   already exist with inbound ports. They have no HTTP handlers and are not
   wired.
3. **"Integration tests live in `internal/adapters/outbound/postgres` and
   use `TEST_DATABASE_URL`."** They moved to `tests/integration` and use
   testcontainers with Docker. `migrations/README.md` still describes the old
   setup and is now stale documentation.
4. **"Add lesson content in a new migration."** Migration `000003` already
   adds lessons, versions, objectives, sections and content blocks.
5. **"Add an `author_id` to courses next."** A similar field already exists:
   `reference_sources.owner_id` (plain text, no user table). Ownership work
   must unify both under one user model and one column convention.
6. **"Unrestricted list with a status filter."** `ListCoursesInput` and
   `CourseFilter` have pagination only. The previous plan did not define how
   public and author reads differ. Section 6 defines it.
7. **Course updates and lessons cannot coexist yet.** `CourseRepository.Update`
   deletes all chapter rows and inserts them again. Lessons have a foreign key
   to chapters with `ON DELETE RESTRICT`. Once any lesson exists in a course,
   every Course write on that course fails with a wrapped SQL error. Section 5
   gives the fix and makes Phase 0 a prerequisite for Phase 1.
8. **Missing architecture document.** The reference-material and AI authoring
   design was not in the repository. It now exists as
   `docs/architecture/reference-material-and-ai-authoring.md`.
9. **Server-side optimistic locking does not protect a stale client.** The
   repository guard compares the version loaded in the current request with
   the stored version. A client can hold stale data across requests. The
   client needs the aggregate version or an ETag. Section 7 defines it.
10. **Phase A2 was made to depend on Phase 5.** The first tutor needs
    published Lesson content and conversation history. Progress is optional
    context. It is not a hard dependency anymore.

## 5. Phase 0 prerequisite: stable chapter identity and chapter removal

Problem:

- `Update` runs `DELETE FROM course_chapters WHERE course_id = $1` and then
  re-inserts every chapter in the same transaction.
- `lessons` has `FOREIGN KEY (course_id, chapter_id) REFERENCES
  course_chapters (course_id, id) ON DELETE RESTRICT`.
- Any course write (add chapter, rename chapter, move chapter, publish
  chapter, publish course, update details, remove chapter) calls `Update`.
- When a course has at least one lesson, the delete fails with SQL state
  `23503`. The transaction rolls back. The use case reports
  `500 course_update_failed`.
- The domain has no rule about removing a chapter that has lessons. The
  database blocks it, but the error is reported as an internal failure.

Resolution:

- Reconcile chapters by stable identity inside the same guarded transaction:
  1. Guarded `UPDATE courses ... WHERE id=$1 AND version=$n`.
  2. Update rows for chapters that exist in both the old and the new state
     (title, position, status, updated_at).
  3. Insert new chapter rows. Insert them after freeing positions, or move
     existing rows in a way that keeps `UNIQUE (course_id, position)` valid.
  4. Delete only chapter rows that are gone from the aggregate.
- Because positions are unique per course, the update and delete steps need a
  safe order. Phase 0 used the temporary-position option without a migration:
  removed chapters are deleted first, every kept row moves to a temporary
  positive position above every final position (by a computed offset that
  keeps `CHECK (position >= 1)` valid), then kept rows take their final
  positions and new rows are inserted. No constraint change was needed.
- **Chapter removal stays protected by the database constraint.** The Course
  domain stays independent of database knowledge and of the Lesson domain.
  The repository attempts the delete in the guarded transaction; when the
  chapter still has lessons, the foreign key raises SQL state `23503`. The
  repository translates that failure to a named outbound error,
  `ErrChapterHasLessons`, and rolls back the transaction. Do not return a
  generic internal error.
- The use case maps `ErrChapterHasLessons` to a public conflict error with
  code `chapter_has_lessons`. The HTTP adapter maps the conflict kind to
  HTTP `409` with the standard error envelope. No cascade removal is defined;
  a chapter with lessons cannot be removed.
- All other `Update` failures keep the current mapping to
  `course_update_failed`, with the cause kept for logs.
- Integration tests to add:
  - rename a chapter while lessons exist;
  - move chapters with reordering and with lessons present;
  - add and remove chapters next to lessons;
  - remove a chapter that has lessons: transaction rolls back, response is
    `409 chapter_has_lessons`, no chapter or lesson row changes;
  - remove a chapter that has no lessons: succeeds;
  - version conflict still rolls back everything.

Related risk on the Lesson side:

- `LessonRepository.Update` deletes and re-inserts all lesson versions,
  objectives, sections and content blocks of that lesson.
- A future table with a foreign key to `lesson_versions`, `lesson_sections`
  or `content_blocks` with `ON DELETE RESTRICT` (for example evidence links
  for authoring, or per-section progress) will hit the same problem.
- Rule: new tables must either reference only stable IDs (`lesson_id`, plus
  a version number as a plain value), or Lesson update must also become a
  reconciliation. The authoring and progress designs follow this rule.
- The architecture document also describes the one transaction that must
  contain both the Lesson write and the authoring application receipt.

## 6. Visibility and access model

There are three callers. Each needs its own path.

| Caller | Sees | Does |
|---|---|---|
| Public or student | Published courses, published lessons (current published version only) | Read |
| Author | Own courses in every state, including drafts; own lessons in every review state | Read and write |
| Administrator (future) | All courses and lessons; review states across authors | Read all, moderate, manage users |

Where visibility belongs:

- Not in `CourseRepository` or `LessonRepository` alone, and not in a status
  field that the client sends.
- In the **application layer**, through separate inbound ports and separate
  outbound read ports for public and author views.
- Public path: a dedicated outbound read port (for example
  `PublishedCourseReader`) whose adapter queries only rows with
  `status = 'published'`, and whose single-item query returns "not found" for
  drafts. The public use case cannot reach `CourseRepository`, so it cannot
  read drafts by mistake. It must not accept a status value from the caller.
- Author path: repository or query methods that take the owner ID and add
  `WHERE owner_id = $caller`. The owner ID comes from the verified identity,
  never from the request body.
- Lesson visibility: a student sees only the `current_published_version` of
  a lesson. Draft, in-review, approved and rejected versions exist only for
  the author and for reviewers.
- Course publication does not automatically publish lessons. A student view
  of a published course lists published lessons only. Decision on empty
  chapters is open (section 14).

## 7. Client-visible optimistic concurrency

Repository-level optimistic locking exists for both aggregates, but it only
compares the version loaded inside the current server request with the stored
version. It closes the race between load and save (milliseconds). It does not
close the race between the client's read and the client's later write.

Example: client A reads course version 3. Client B changes the title and saves;
the stored version becomes 4. Client A later sends a change based on its copy
of version 3. The server loads version 4 at the start of the request, applies
client A's change to version 4, and saves version 5. No conflict is reported,
and information from version 3 can overwrite newer data. A server-side load
and save inside one request cannot detect that the client's data was stale.

Resolution for both Course and Lesson APIs:

- Expose the aggregate version to clients. Prefer both a numeric `version`
  field in the JSON representation and an HTTP `ETag` derived from it (for
  example `"course-3"` or `"lesson-7"`). `ETag` works with standard HTTP
  caches and `If-Match`; the numeric field keeps JSON clients simple.
- Accept the expected aggregate version on every mutation: the `If-Match`
  header, or an `expectedVersion` field in the body. Define one precedence
  rule and reject a request that gives conflicting values. A missing expected
  version on a mutation is a validation error (recommended `400` with code
  `version_required`; `428 Precondition Required` is the alternative for pure
  `If-Match` usage).
- Load the aggregate, compare the loaded `StoredX.Version` with the expected
  version, then pass the loaded pair to the repository guard. If another
  writer saves between the check and the guarded update, the repository
  returns `ErrCourseConflict` or `ErrLessonConflict`. Both cases map to
  `409` with code `course_conflict` or `lesson_conflict`.
- On success, return the new aggregate version (loaded version plus one,
  because the repository increments only after a matched guarded update).
- The domain stays free of the version. The version stays in `StoredX` in
  outbound ports and in inbound models, as a plain integer.

Course API (Phase 1):

- Add `Version int64` to `CourseDetailView` and `CourseListItem` in
  `ports/inbound/course_models.go`.
- Add `ExpectedVersion int64` to the 9 mutation inputs that change an
existing course (`UpdateDetails`, `AddChapter`, `RenameChapter`,
  `MoveChapter`, `RemoveChapter`, `PublishChapter`, `UnpublishChapter`,
  `PublishCourse`, `UnpublishCourse`). `Create` starts at version 1 and takes
  no expected version. `Get` and `List` need no input change.
- Return `ETag` on `GET /courses/:courseID` and on every mutation response.
- Receive `If-Match` or `expectedVersion` on all mutations.

Lesson API (Phase 4):

- Use two different numbers and never mix them:
  - **Aggregate version**: `lessons.version` / `StoredLesson.Version`. It
    guards every mutation of the Lesson aggregate. Expose it as `version` and
    `ETag`, and require it through `If-Match` or `expectedVersion`.
  - **Lesson version number**: the content version inside the aggregate
    (`VersionNumber`). It is part of the resource identity or request input
    for version operations (for example updating draft version 2, submitting
    version 2, publishing version 2).
- A mutation that targets a version must pass both: the expected aggregate
  version and the target version number. The use case also checks that the
  target version has the right lifecycle state (for example only a draft can
  be edited, only an approved version can be published).
- The Lesson author detail and student read models include the aggregate
  version. The author model also lists each content version number and
  status.
- Generation application in Phase A3 uses the same checks (see the
  architecture document).

## 8. Phase 1 API design

### 8.1 Production-safe wiring in `cmd/api/main.go`

- Load config and build logger (exists).
- **`DATABASE_URL` is mandatory for `cmd/api`.** Fail startup with a clear
  error when it is empty. Open the pool with `postgres.OpenPool`, which
  already pings the database. Fail startup when the database is unavailable.
  Do not start with database routes disabled or with a degraded mode. This
  recommendation resolves the earlier open decision; `internal/config` can
  keep the empty default for `cmd/migrate` validation, but `cmd/api` must
  require the value. Update `.env.example` with the work.
- **Wire only what Phase 1 needs:** the PostgreSQL pool,
  `postgres.CourseRepository`, the UUID `idgen` generator, the 12 course use
  cases, the readiness checker and its pinger. Do not build Lesson, reference
  source, extraction, job queue or worker adapters in Phase 1. Their packages
  exist and their wiring belongs to their own phases.
- Build the readiness check, health check and HTTP server. Register routes.
- Listen with the existing graceful shutdown (`Server.Listen` stops accepting
  and waits for in-flight requests).
- After shutdown, close the pool. Close it after `Listen` returns, also when
  startup of the listener fails.
- Keep `/health` as liveness. It does not touch the database. Add `/ready` as
  readiness: it pings the database and returns `200` when the ping works,
  `503` with the standard error envelope when it fails.
- Put the readiness rule in the application layer: new inbound port
  `ReadinessChecker`, implemented in `usecases/health` with a small outbound
  `Pinger` port (`Ping(ctx) error`). The postgres adapter exposes `Ping` on
  the pool adapter. The HTTP handler only calls the checker. Do not put a
  `SELECT 1` in the handler.

### 8.2 Authentication and environment guard for Phase 1

- Phase 1 has no authentication adapter yet. Unauthenticated Course mutation
  routes are unsafe in production, and so are the Phase 1 `List` and `Get`
  routes because they return drafts.
- **Restrict unauthenticated Course routes to explicit development
  environments.** Register them only when `APP_ENV=development` (and in
  handler tests that build the server directly). Mark the route registration
  group as development-only in code comments.
- **Fail startup in production when protected routes would otherwise be
  exposed without authentication.** If `APP_ENV=production` and no
  authentication adapter is configured, `cmd/api` returns a startup error
  that names the missing authentication configuration and the routes it
  protects. Do not register the routes silently, do not skip them with only
  a warning, and do not expose them open. The result is explicit: the API
  cannot run in production until Phase 3 provides authentication. `/health`
  and `/ready` stay available.
- In development, log a warning that Course routes are unauthenticated and
  development-only. `APP_ENV=test` may build the development route set only
  in tests; `cmd/api` with `APP_ENV=test` should follow the production rule
  unless explicitly allowed.
- **Do not silently omit required production routes.** If a route group is
  required in an environment but its dependency is missing, fail startup.
  Never log a warning and continue with a smaller route set. The only
  permitted omission is the explicit development-only route group in a
  non-development environment, and production then fails for the missing
  authentication anyway.

### 8.3 HTTP mapping of the 12 existing Course operations

No new use case is needed.

| # | Use case | Method and path | Success | Expected version | Notes |
|---|---|---|---|---|---|
| 1 | `Create` | `POST /courses` | `201` | Not applicable | Body: `title`, `summary`. Returns version 1. Development-only until Phase 3. |
| 2 | `List` | `GET /courses` | `200` | Not applicable | Query: `page`, `pageSize`. Returns `CourseList` with item `version` and `ETag` support. **Development-only until Phase 2/3**: it includes drafts. |
| 3 | `Get` | `GET /courses/:courseID` | `200` | Not applicable | Returns `CourseDetailView` with `version`; sets `ETag`. **Development-only until Phase 2/3**: it returns drafts. |
| 4 | `UpdateDetails` | `PATCH /courses/:courseID` | `200` | Required (`If-Match` or `expectedVersion`) | Body: optional `title`, optional `summary`. |
| 5 | `AddChapter` | `POST /courses/:courseID/chapters` | `201` | Required | Body: `title`. Returns the course detail view and new version. |
| 6 | `RenameChapter` | `PATCH /courses/:courseID/chapters/:chapterID` | `200` | Required | Body: `title`. |
| 7 | `MoveChapter` | `POST /courses/:courseID/chapters/:chapterID/move` | `200` | Required | Body: `position`. |
| 8 | `RemoveChapter` | `DELETE /courses/:courseID/chapters/:chapterID` | `200` | Required | Returns the course detail view. A chapter with lessons returns `409 chapter_has_lessons` (Phase 0). |
| 9 | `PublishChapter` | `POST /courses/:courseID/chapters/:chapterID/publish` | `200` | Required | No body. |
| 10 | `UnpublishChapter` | `POST /courses/:courseID/chapters/:chapterID/unpublish` | `200` | Required | No body. |
| 11 | `PublishCourse` | `POST /courses/:courseID/publish` | `200` | Required | No body. |
| 12 | `UnpublishCourse` | `POST /courses/:courseID/unpublish` | `200` | Required | No body. |

Rules:

- Keep the current success envelope `{"data": ...}` and the error envelope
  `{"error": {"code": ..., "message": ...}}`. Map errors with
  `response.Error`. Domain and use-case errors pass through unchanged.
- Error status mapping already in `internal/shared/response`: invalid -> 400,
  not found -> 404, conflict -> 409, unavailable -> 503, internal -> 500.
  `chapter_has_lessons` and `course_conflict` are conflict kind and return
  409 without a new mapping.
- JSON request and response types live only in the HTTP adapter. Handlers
  parse and validate the request shape (missing body, wrong JSON types,
  empty path parameter, missing expected version), read `If-Match` or
  `expectedVersion`, call one inbound port, and map the result to JSON.
  Business rules stay in domain and use cases.
- Unknown JSON fields: decide strict or lenient decoding (open decision).
- Version conflict and missing expected version:
  - missing expected version -> `400 version_required` (or `428`);
  - stale expected version or repository version mismatch ->
    `409 course_conflict`;
  - `If-Match` and body `expectedVersion` both present with different values
    -> `400 version_mismatch`.
- Readiness route: `GET /ready` (no auth) returns `200` or `503`. Health
  route `GET /health` is unchanged.

### 8.4 Scope of Phase 1

- Existing: everything listed in section 2 for Course, pool, idgen, response,
  errors, health.
- Missing: pool lifecycle and mandatory database check in `main.go`,
  readiness port, use case and handler, environment guard and startup
  failure for missing authentication in production, Course HTTP handler,
  DTOs, route registration, `Server` signature change, inbound model version
  fields and expected-version inputs, use-case comparison and conflict
  handling, `ETag` headers, tests.
- Packages:
  - `cmd/api/main.go`;
  - `internal/adapters/inbound/http` (new `course_handler.go`, request and
    response types, `ready` route, `router.go`, `server.go`);
  - `internal/ports/inbound` (readiness port, version fields in
    `course_models.go`);
  - `internal/ports/outbound` (`pinger.go`, new `ErrChapterHasLessons` comes
    from Phase 0);
  - `internal/usecases/course` (expected version checks in shared helpers or
    each mutation, mapping of `ErrChapterHasLessons`);
  - `internal/usecases/health` (readiness checker);
  - `postgres/pool.go` or a small adapter with `Ping`.
- Dependencies: Phase 0 must be finished first, because Phase 1 exposes
  Course mutations and replacement of chapter rows fails once lessons exist.
  Phase A1 runs in parallel and does not block Phase 1.
- Tests:
  - handler tests with fake inbound ports for each of the 12 operations:
    success, invalid input shape, missing or stale expected version, each
    error kind;
  - readiness checker tests with fake pinger; `/ready` tests for 200 and 503;
  - route tests proving production without an authentication adapter fails
    startup and does not expose mutation routes;
  - route tests proving the development route set is complete (no silent
    omission);
  - version round-trip tests: `Get` returns version and `ETag`; a mutation
    with stale expected version returns 409; a successful mutation returns
    the incremented version;
  - startup smoke check with a real database via `cmd/api` and `curl /ready`,
    and startup failure when `DATABASE_URL` is empty;
  - existing tests stay green.
- Out of scope: auth, ownership, public draft visibility, lesson handlers,
  source/extraction wiring, chapter reconciliation (Phase 0), any migration
  change, frontend.

## 9. Dependency graph and roadmap phases

### 9.1 Dependency diagram

```
Phase A1 (AI foundation) ── runs alongside Phase 1 ───────────────────────────┐
                                                                              │
Phase 0 ──> Phase 1 ──> Phase 7A (basic CI)                                   │
               │                                                              │
               ├──> Phase 2A (public discovery) ─────────────┐               │
               │                                             │               │
               └──> Phase 3 (auth, users, ownership) ──> Phase 2B             │
                          │                                  │               │
                          │                                  └──> (Phase 2B) │
                          ├──> Phase 4 (Lesson API) <── Phase 2A             │
                          │          │                                       │
                          │          ├──> Phase A2 (AI tutor) <── A1, 3, 4  │
                          │          │           no Phase 5 hard dependency  │
                          │          └──> Phase 5 (progress) ──┘             │
                          │                optional context for A2 later      │
                          │                                                │
                          └──> Phase A3 (source API + AI authoring) <── A1, 3, 4

Phase 6 (PWA) needs 2A, 3, 4, 5. Its tutor UI needs A2.
Phase 7B (Docker, deployment, full CD) follows Phase 3/4 and runs with later phases.
```

### 9.2 Order rules

1. Phase 0 is a prerequisite for reliable Course mutations. Complete it before
   Phase 1 exposes Course mutations.
2. Phase A1 starts in parallel with Phase 1. It has no dependency on Phase 1.
3. Phase 7A (basic CI) runs immediately after Phase 1. Phase 7B continues as
   deployment work.
4. Phase 2 is split. Phase 2A (public discovery) does not need
   authentication. Phase 2B (author management) needs Phase 3.
5. Phase 4 needs Phase 0 (stable chapters), Phase 2A and Phase 3.
6. Phase A2 needs A1, Phase 3 and Phase 4. Phase 5 is not a dependency. The
   first tutor works on published Lesson content and conversation history.
   Progress can become optional context after Phase 5 exists.
7. Phase A3 needs A1, Phase 3 and Phase 4, plus the source HTTP API and worker
   command in its own first step. It does not need Phase 5.
8. Phase 5 needs Phase 3 and Phase 4.
9. Phase 6 needs Phase 2A, Phase 3, Phase 4 and Phase 5. The tutor UI part
   needs Phase A2.

### Phase 0 - Chapter reconciliation in Course repository (prerequisite)

- Existing: see section 5.
- Missing: reconciliation, `ErrChapterHasLessons` sentinel in the outbound
  port, mapping in the use case to `chapter_has_lessons` conflict, HTTP 409
  comes from the existing response mapping once Phase 1 exists, tests.
- Domain: no change is needed. The Course domain stays free of lesson and
  database knowledge. The database constraint is the final protection.
- Packages: `internal/adapters/outbound/postgres/course_repository.go`,
  `internal/ports/outbound/course_repository.go` (new sentinel error),
  `internal/usecases/course/remove_chapter.go` and shared save/load mapping.
  No migration was needed (temporary positions are used).
- Dependencies: lessons exist in schema; not on Phase 1. Phase 1 depends on
  Phase 0, not the reverse.
- Tests: section 5 list, plus existing course tests and integration tests.
- Out of scope: lesson changes, API changes.

### Phase 1 - API wiring and Course HTTP handlers

Defined in section 8. Includes mandatory `DATABASE_URL`, startup failure
when the database is unavailable, `/health` liveness, `/ready` readiness,
explicit development-only unauthenticated routes, production startup failure
when authentication is missing, wiring only what Phase 1 needs, and
client-visible aggregate versions and ETags for Course.

Dependencies: Phase 0. Phase A1 runs in parallel.

### Phase 7A - Basic CI workflow (immediately after Phase 1)

Pulled forward from Phase 7. Defines in section 13:

- Unit job that runs without Docker: formatting check, `go vet ./...`,
  `go build ./...`, unit tests excluding the Docker-dependent integration
  package.
- Integration job on a Docker-enabled CI runner with the
  `postgres:16-alpine` image available to testcontainers.
- Fix the integration harness so a missing Docker daemon skips integration
  tests with a clear message instead of exiting 1, or keep the current exit
  behavior and always exclude the package in unit CI. Recommendation: skip
  with a clear message; Testcontainers stays the harness.
- Maintenance task: update `migrations/README.md` to describe the real test
  setup (`tests/integration`, testcontainers, Docker needed, unit tests do
  not need Docker, `TEST_DATABASE_URL` is no longer used).

Dependencies: Phase 1. No dependency on later phases.

### Phase 2 - Public discovery and author-facing management

Existing:

- Course list and detail use cases and repository, pagination.
- Course status in domain.
- 12 course HTTP handlers from Phase 1, with version/ETag support.

Missing:

- **2A public read side:** public inbound ports and models, public outbound
  read port (`PublishedCourseReader` or equal), adapter queries that filter
  `status = 'published'`, public routes:
  - `GET /public/courses` - published courses only, with chapter counts.
  - `GET /public/courses/:courseID` - one published course with chapters;
    drafts return `404 course_not_found`.
  - Later, after Phase 4: `GET /public/courses/:courseID/chapters/:chapterID/lessons`
    and `GET /public/lessons/:lessonID`.
- **2B author side:** owner-scoped list and detail, ownership checks in use
  cases, creation with owner from identity:
  - `GET /me/courses` - own courses in all states.
  - `GET /me/courses/:courseID` - own course, drafts included.
  - Move the Phase 1 Course routes under `/me/courses/...` and make them
    authenticated and owner-checked.
- Rules: a public caller never passes a status filter. Draft visibility is a
  property of the port, not a parameter.
- Packages: `ports/inbound`, `ports/outbound`, `usecases/course` (or new
  read use cases in `usecases/catalog`), `postgres` new read adapter, `http`
  new handlers and routes, `main.go`.
- Dependencies: 2A needs Phase 1 only. 2B needs Phase 3.
- Tests: unit tests proving draft courses never reach public views; handler
  tests; integration tests with mixed draft and published rows; author scope
  tests with two authors; owner check returns 404 or 403 (decision).
- Out of scope: lesson content, enrolment, admin.

### Phase 3 - Authentication, users, ownership and roles

See section 10 for the design comparison. Deliverables:

- New migration: `users` table (internal user ID, provider subject, email,
  display name, status, created/updated), roles (see below), owner column
  on `courses` (and alignment with `reference_sources.owner_id`).
- Provider-independent outbound port to verify identity tokens or sessions
  (`IdentityVerifier`: credential -> verified subject and claims).
- Inbound identity type in `ports/inbound` (user ID, roles). Handlers fill
  it from verified identity. No auth library type crosses into use cases.
- HTTP authentication middleware, one authorisation check per owner-scoped
  case.
- Role model: `student` (default) and `author`; `admin` reserved from the
  start. Store role assignments in the database keyed by user. Do not rely
  only on token claims for roles that can be revoked.
- Dev-only routes from Phase 1 become authenticated or are replaced. After
  this phase, production can start with the real route set; before it,
  production startup fails explicitly (section 8.2).
- Packages: new domain (for example `domain/user` only if rules need it),
  `ports/inbound`, `ports/outbound`, `usecases/auth` or `usecases/users`,
  `http` middleware and handlers, `postgres`, `main.go`, migrations.
- Dependencies: Phase 1. Phase 2B depends on this phase.
- Tests: use-case tests for owner checks and role checks; handler tests with
  fake verifier; integration tests for user and ownership persistence;
  middleware tests for missing, expired and invalid token.
- Out of scope: password reset UI, MFA, admin console, billing.

### Phase 4 - Lesson HTTP API and lesson access rules

Existing:

- Complete Lesson domain and version lifecycle, repository, migration,
  integration tests, optimistic locking.

Missing:

- Inbound ports and models for lessons (author and public reader), with both
  the aggregate version and content version numbers as section 7 defines.
- Use cases in `usecases/lesson`: create lesson, update draft content
  (title, introduction), objectives (add, update, remove), sections (add,
  rename, move, remove), content blocks (add, update, move, remove), submit
  for review, approve, reject with reason, return rejected version to draft,
  publish approved version, create draft from published version, get lesson
  (author view), list lessons by chapter (author), get published lesson
  (student view), list published lessons by chapter (student).
- Client-visible optimistic concurrency for Lesson: expose aggregate
  `version`/`ETag` on author detail and mutation responses; require expected
  aggregate version on mutations; require target version number on version
  operations; check lifecycle state; map stale expected version or
  repository conflict to `409 lesson_conflict`.
- Access rules: author sees and edits only own lessons (through course
  ownership); students see only the current published version; review
  actions (approve, reject) are author-and-reviewer actions. In the first
  cut the author may review own lessons; a separate reviewer role comes
  later.
- HTTP routes: author routes under `/me/courses/:courseID/chapters/:chapterID/lessons`
  and `/me/lessons/:lessonID/...`; public routes from Phase 2A.
- Wiring in `main.go`.
- Packages: `ports/inbound`, `ports/outbound` (maybe a public read port),
  `usecases/lesson`, `postgres` (only if a public reader port is needed),
  `http`, `main.go`.
- Dependencies: Phase 0, Phase 2A, Phase 3.
- Tests: use-case tests for every lifecycle transition and for each access
  rule; handler tests for expected version, target version number and error
  mapping; integration tests for lesson repository already exist and must
  stay green; a test proving a student view never returns draft versions; a
  test proving an update to one lesson does not delete another; a test
  proving a stale expected aggregate version returns 409.
- Out of scope: lesson content generation, progress, comments, attachments.

### Phase 5 - Student enrolment and learning progress

Progress is a separate domain responsibility. It stores references by ID and
never lives inside Course or Lesson.

Existing: nothing.

Missing (proposed, kept small for the MVP):

- Domain `progress` (or `learningpath`):
  - Optional enrolment record per student and course (`enrolled_at`), or
    implicit enrolment on first lesson open. Decision open.
  - Lesson progress per student and lesson: status (`not_started`,
    `in_progress`, `completed`), last position (section ID and block ID as
    plain IDs, or a scroll offset), started at, completed at, updated at.
  - Section progress per student and lesson section, and lesson version
    number the progress refers to.
- Later tables (not MVP): learning objective mastery, exercise attempts and
  results.
- Ports and use cases: start or open lesson, record reading position, mark
  lesson complete, list my course progress, get my lesson progress, list my
  courses.
- HTTP routes under `/me/progress/...` (authenticated student).
- Do not reference `lesson_versions`, `lesson_sections` or `content_blocks`
  by foreign key with `ON DELETE RESTRICT`. Store `lesson_id` and a version
  number as values; use the lesson ID as the only FK. This keeps Lesson
  update safe (section 5).
- Packages: new `internal/domain/progress`, `ports/inbound`,
  `ports/outbound`, `usecases/progress`, `postgres`, `http`, `main.go`, new
  migration.
- Dependencies: Phase 3 (student identity), Phase 4 (lesson access rules).
  Not a dependency of Phase A2.
- Tests: use-case tests for state changes and ownership; handler tests;
  integration tests for progress persistence and for uniqueness per student
  and lesson; a test proving progress rows survive a Lesson update.
- Out of scope: adaptive learning, recommendations, certificates,
  gamification.

### Phase 6 - PWA frontend

- Keep the PWA as a separate application that consumes this API. It can live
  in the same repository, for example `frontend/`, with its own toolchain
  and lockfile. Decision open.
- Do not select a framework yet. Compare at least: React with Vite and a PWA
  plugin; Next.js; Vue with Vite; SvelteKit; Angular. Criteria: installable
  PWA and offline reading, rendering of lesson content block types
  (including Mermaid diagrams and code blocks), streaming chat UI for the
  tutor, authentication flow with the chosen provider, team skills, build
  size and caching control.
- Minimum API needs first: public discovery, lesson reading, auth, progress.
  Tutor UI follows Phase A2. It does not need Phase 5 to exist before tutor
  chat can be built against lesson content and conversation history.
- Auth token storage and refresh handling must be designed before any tutor
  chat UI stores conversation content.
- Dependencies: Phase 2A, 3, 4, 5; tutor UI additionally Phase A2.
- Out of scope in the backend: serving frontend assets (unless a separate
  hosting decision says otherwise).

### Phase 7 - CI/CD, Docker and deployment

Phase 7A (basic CI) is pulled forward to immediately after Phase 1
(section 13). Remaining work (7B):

Existing: Git repository, unit tests, integration tests with testcontainers,
migration runner. No CI, no Dockerfile, no compose file.

Missing:

- Dockerfile for `api`, and for `migrate` (and a worker command when it
  exists). Multi-stage build with a small runtime image, non-root user.
- Compose for local development: PostgreSQL, migrate step, API, worker,
  persistent volume for local file storage.
- Deployment order: run `migrate up` as a separate step before the new
  binary serves traffic (migrations never run on API start).
- Secrets: database URL, auth provider settings, AI provider keys in a
  secret manager. Config already reads environment variables; add new keys to
  `.env.example` only as names. Update the stale `DATABASE_URL` comment in
  `.env.example`.
- Observability baseline: structured logs already exist; add request IDs
  (exists), readiness probe (Phase 1), and later AI usage logs.
- Dependencies: Phase 7A right after Phase 1; remaining deployment work after
  Phase 3/4 as the route set becomes production-ready. Before Phase 3,
  production startup intentionally fails because authentication is missing.
- Out of scope: production cloud account setup, multi-region, backups.
  Those stay manual decisions.

## 10. Authentication design comparison

The backend must depend on an authentication boundary, not on one vendor.
Recommended shape:

- Inbound HTTP middleware gets a credential (Bearer token or session cookie).
- It calls an outbound port `IdentityVerifier` (`Verify(ctx, credential)` ->
  subject ID, email, provider, claims).
- The adapter for a hosted provider does JWKS or token introspection. A
  local development adapter can verify a static token.
- The backend maps the provider subject to its own `users.id`. All other
  data (ownership, progress, conversations) uses the internal user ID. This
  gives a stable identity if the provider changes.

| Aspect | Hosted provider (for example Auth0, Clerk, Keycloak, Zitadel, Entra, Supabase Auth) | Own implementation |
|---|---|---|
| Development effort | Low to medium. Configure tenant, login UI or hosted pages, validate tokens. | High. Login, signup, password reset, email verification, session or token refresh, MFA, account recovery. |
| Security duty | Provider owns credential storage, hashing, brute-force and abuse protection, MFA. The backend still owns token validation, role checks and session revocation rules. | The project owns every credential and session risk, cryptography choices and breach response. |
| Cost and operations | Free tiers cover small projects; paid plans grow with users or features. Little ops work. | No licence cost. Ongoing ops cost for availability, backups, key rotation. |
| Provider lock-in | Real if the integration uses proprietary SDKs or hosted UIs. Low if the backend only validates OIDC tokens and maps subjects to internal users. | None. |
| Stable user identity | Subject ID is stable per provider. Migration later needs a link table. | Own user ID is stable by design. |
| Fit for a learning PWA | Good. Hosted login pages reduce security work for a small team. | Only reasonable with a security-focused team and a strong test plan. |

Recommendation: use a hosted, OIDC-compatible provider behind the
`IdentityVerifier` port and map the provider subject to an internal user ID.
Do not sign contracts or write vendor SDK code into domain, use cases or
ports. Keep a local development adapter so tests and local runs do not need
a vendor. If the project later forbids third-party identity, only a new
outbound adapter and the users link change.

Role model recommendation:

- `student`: default for every new user. Reads published courses and lessons,
  owns progress and tutor conversations.
- `author`: can create and manage own courses, lessons and reference
  material; can submit for review and publish own curriculum.
- `admin`: reserved role. Can read everything, manage users, moderate and
  reassign ownership. Adding admin later must not need a migration on
  courses or lessons.
- Store role assignments in the database (user, role, scope if needed).
  Check roles in use cases, not only in the token. One user may hold more
  than one role.
- Ownership: `courses.owner_id` references `users.id`. `reference_sources`
  already has `owner_id` as text; align it to the same convention in a later
  migration.

## 11. Lesson and progress design

Covered in Phase 4 and Phase 5. Key points:

- Use the existing Lesson aggregate and `LessonRepository` unchanged where
  possible. New work is on the inbound side: ports, models, use cases,
  handlers.
- Student-facing lesson operations that do not exist yet:
  - list published lessons of a chapter (current published version only);
  - read one published lesson (title, introduction, objectives, sections,
    blocks of the current published version);
  - mark lesson started, record last reading position, mark completed (these
    write progress, not the lesson).
- Progress is stored per student and is never written into Lesson rows or
  files. Lesson update must not touch progress. Progress does not block
  Lesson publishing.
- The student read model for a lesson excludes rejection reasons, review
  transitions, old versions and all author-only fields.
- Concurrency: the Lesson aggregate version guards every Lesson write, and
  the content version number selects the version inside the aggregate
  (section 7).

## 12. AI capabilities

AI is a core product capability. The two capabilities are separate concerns
and need their own phases. Both sit behind the same provider-independent
model boundary. No AI code exists today.

### Phase A1 - AI foundation (ports, prompts, usage, observability)

Runs alongside Phase 1. It does not depend on Phase 1 or on Phase 0. It uses
infrastructure that already exists (logging, jobs queue, `customerrors`,
`FileStorage`) and creates the shared AI infrastructure used by both the AI
tutor and AI authoring.

Existing: logging, jobs queue and worker pattern, jobs idempotency key,
customerrors kinds, extraction artifacts stored through `FileStorage`.
Missing: everything AI specific.

Required:

- Outbound port `LanguageModel` (or equal): chat completion with system and
  user messages, streaming, structured output (JSON schema) for validation
  and exercise grading, tool calls only if needed by the use case. Provider
  name and model ID are parameters of the call, not globals.
- Outbound port `EmbeddingModel` and a `Retriever` only when retrieval starts
  (later in A2 or A3). Do not add vector infrastructure now.
- Outbound port for usage metering and quota checks (per student, per day),
  persisted in PostgreSQL.
- Prompt and model version tracking: every stored AI output records
  `provider`, `model`, `prompt_id`, `prompt_version`. Store prompt templates
  in code or a table, but always with a version ID.
- Adapter(s) for one provider first, chosen later. Error mapping: timeout,
  rate limit, provider outage -> `customerrors.KindUnavailable`; content
  filter or invalid model output -> a specific conflict/invalid code, not a
  silent fallback.
- Config keys for provider selection, model ID, timeouts, quotas. Keys stay
  in environment or secret store, never in the repo.
- Observability: log request ID, user ID, lesson ID or authoring run ID,
  prompt and model version, latency, token usage, outcome. Do not log full
  student messages or full prompts at info level.
- Tests: adapter contract tests with a fake provider and a recorded stub;
  use-case tests with a fake `LanguageModel`; usage and quota tests.
- Out of scope: choosing a specific vendor now, fine-tuning, model hosting,
  tutor-specific or authoring-specific domains.

### Phase A2 - Embedded AI Learning Tutor

Goal: a tutor inside a lesson. It explains and supplements the official
lesson. It never changes published curriculum.

Existing at start: A1, Phase 3 (auth), Phase 4 (published lessons). The first
version uses published Lesson content and conversation history. Phase 5
(progress) is optional later context, not a dependency. The design keeps
progress input behind an optional interface or optional port, so the tutor
works when no progress implementation exists.

New domain (proposal, `domain/tutoring` or `domain/tutor`):

- `Conversation`: ID, student ID, lesson ID, lesson version number at
  start, prompt version, model provider and model ID, title or topic,
  created/updated, status.
- `Message`: ID, conversation ID, role (`student`, `tutor`, `system` or
  `tool`), content, citations (lesson section/block IDs, or evidence
  segment IDs when allowed), kind (`explanation`, `example`, `question`,
  `exercise`, `feedback`, `diagram`), model/prompt version, token usage,
  created at.
- Exercise attempts and grading results may live here or in progress
  (decision open, section 14). Do not write exercise results into Lesson.

Use cases:

- Start a conversation for a published lesson version.
- Send a message and get a grounded reply.
- Ask for a simpler explanation, an alternative explanation, a real-world
  example, or a diagram (Mermaid text).
- Ask the tutor to check understanding, generate a practice exercise, and
  evaluate a student answer with an explanation of mistakes.
- Get conversation history (own conversations only).
- Delete or reset a conversation.

Grounding and context assembly:

- Build context from the current published lesson version only (title,
  introduction, objectives, sections, blocks). Never from drafts unless the
  caller is the author in a separate author mode.
- The conversation history gives continuity. Later, when Phase 5 exists,
  add the student's own progress summary as optional context (current lesson,
  completed lessons). Do not fetch progress directly from domain internals;
  use an optional port.
- Optionally add approved evidence from reference sources. Respect source
  policy fields: `allow_processing`, `allow_quotation`, `max_excerpt_chars`,
  `allow_redistribution`. Do not send whole restricted sources to a model.
- Keep the tutor scoped to the lesson. The system prompt must state that the
  lesson is the source of truth, that the tutor must say when it does not
  know, and that it must not invent curriculum changes. Do not expose tools
  that write to Lesson or Course.
- When embeddings come later, retrieval stays behind a `Retriever` port. The
  first version uses the lesson text directly.

Persistence:

- New tables in a new migration: `tutor_conversations`, `tutor_messages`,
  optional `tutor_usage` (or shared AI usage table), citations as JSON or
  rows. Version metadata on each exchange.

Provider integration: through A1 `LanguageModel` only. Streaming through the
HTTP adapter if the client supports it; the use case can stay non-streaming
first and stream at the handler edge, or return full replies in the MVP.

Error handling and limits: per-student message quota (for example per day
and per conversation), provider failure mapping, context length limit with
trimming rules, duplicate submission protection (client request ID). Usage
is logged and counted.

Tests and evaluation:

- Unit tests: context builder includes only the published version; policy
  limits respected; quota enforcement; provider errors mapped; tutor runs
  with no progress port configured.
- Use-case tests with a fake model: conversation flow, history, ownership.
- Integration tests: conversation and message persistence.
- Evaluation set (small, versioned): prompts and expected properties per
  lesson topic, checked with a real provider outside normal CI; properties
  include "stays within lesson scope", "does not invent section content",
  "cites lesson section for factual claims", "explains mistakes in the
  student answer", "resists prompt injection in student text".
- Safety checks: no curriculum writes; no other student's conversations.

MVP versus later:

- MVP: text explanations, examples, questions and answers, exercises and
  answer feedback, persisted conversation history, quota, lesson grounding
  by direct text context, no embeddings, no progress dependency.
- Later: streaming polish, Mermaid diagram generation and rendering, embedding
  retrieval over approved sources and completed lessons, progress-aware
  adaptive explanations, voice, multi-lesson study plans.

Dependencies: A1, Phase 3, Phase 4. Phase 5 becomes optional context after it
exists. The tutor UI is part of Phase 6 and follows this phase. Phase 5 is
not a hard dependency.

### Phase A3 - Reference material API and AI lesson authoring

This phase preserves the designed workflow:

```
Original references -> Extraction -> Source Analysis -> Curriculum Mapping
-> Lesson Generation -> Validation -> Human Review -> Existing Lesson Version Lifecycle
```

The full design is in `docs/architecture/reference-material-and-ai-authoring.md`.
It covers provenance, evidence relationships, curriculum mapping vs chapter
changes, generation runs, idempotency, validation, copyright policy,
application receipts, transaction boundaries, failure recovery and the exact
compatibility rules for `LessonRepository`.

Existing (already in code):

- Reference sources and assets metadata with access and copyright policy
  (`domain/referencesource`, repository, migration `000004`).
- Source extractions with located segments and parser/artifact metadata
  (`domain/sourceextraction`, repository, migration `000005`). The segment
  primary key is `(extraction_id, id)`.
- `usecases/source` (register, update, archive, get, list sources; add and
  supersede asset), `usecases/sourceextraction` (start, get, list, process),
  worker, PostgreSQL job queue with idempotency key, `DocumentExtractor` port
  with a plain text and Markdown adapter, `FileStorage` port with a local
  directory adapter.
- Lesson version lifecycle with `in_review`, `approved`, `rejected`,
  `published`, and rejection reason.

Missing, in workflow order:

1. **Source material HTTP API and worker command.** No handlers, no routes,
   no wiring, no `cmd/worker`. Upload path needs HTTP file upload plus
   `FileStorage` and checksum handling. Needed before any authoring work.
2. **Extraction breadth.** Only plain text and Markdown are supported. PDF,
   slides and other formats need new `DocumentExtractor` adapters.
3. **Source Analysis** with immutable extraction provenance and evidence
   relationships (architecture doc section 4).
4. **Curriculum Mapping** with historical behaviour when chapters change or
   are removed (architecture doc section 5).
5. **Lesson Generation** runs with identity, idempotency, input
   fingerprints, prompt/model versions, inputs, artifacts and validation
   reports (architecture doc section 6).
6. **Validation** before human review, including copyright policy and
   evidence traceability (architecture doc sections 7 and 8).
7. **Generation-to-Lesson application** as a recoverable workflow with an
   atomic application receipt (architecture doc section 9).
8. **Human review.** The existing Lesson lifecycle covers review states.
   Authoring adds the review queue (view evidence and generation run next to
   the draft, approve, reject with reason). Authors and later reviewers use
   the same lifecycle operations from Phase 4.

Dependencies: A1 (model port), Phase 3 (author identity), Phase 4 (lesson
lifecycle API and review actions), and the source API/worker in this phase's
first step. Phase 0 is needed before course edits around lessons can work.
Phase 5 is not needed.

Tests and evaluation:

- Unit and use-case tests for each stage with fake model outputs.
- Idempotency tests: repeating a job with the same key does not duplicate
  runs or drafts; retrying an application with the same key returns the
  stored receipt without a second write.
- Transaction tests: lesson write and application receipt commit together;
  a failure in either rolls back both; a process crash after commit is
  recovered through the receipt.
- Validation tests: copyright length limit, allowed quotation flag,
  redistribution flag, structural checks, evidence links.
- Integration tests: full path from text source to extraction to analysis to
  generated draft in review state, using a fake model.
- Human review flow test on the existing lifecycle.
- Evaluation set outside CI: groundedness, no verbatim copying from the
  source, curriculum coverage, objective quality.

MVP versus later:

- MVP: HTTP API for sources and assets, worker command, text and Markdown
  extraction (exists), one analysis stage, one mapping stage, draft
  generation, validation checks, single-transaction application with receipt,
  human review into the existing lifecycle, provenance links. One provider
  through A1.
- Later: PDF and slide extractors with OCR, multi-source mapping, reusable
  analyses across courses, embeddings retrieval over segments, style
  profiles, cost optimization, reviewer role separation.

Out of scope for this phase: automatic publication without human approval,
automatic draft creation or submission during application, changes to the
published Lesson version, student access to authoring data, replacing the
official lesson with AI output.

## 13. Testing and CI plan

- **Keep Testcontainers for PostgreSQL integration tests.** The harness in
  `tests/integration` starts `postgres:16-alpine`, applies embedded
  migrations and runs repository, queue and migration tests. Keep it.
- **Unit tests must run without Docker.** Unit tests live under
  `internal/...` and `migrations/...`. Today `go test ./...` fails on a
  machine without Docker because `tests/integration/TestMain` exits with
  code 1. Two parts:
  1. The unit test command excludes the integration package (`go test
     ./internal/... ./migrations/...` or an equivalent package selection).
  2. Maintenance task: change `tests/integration/TestMain` to skip the
     integration suite with a clear message when Docker is unavailable,
     instead of exiting 1. Keep testcontainers as the harness. This makes a
     plain `go test ./...` usable without Docker.
- **Run integration tests in a Docker-enabled CI job.** The job runs on a
  runner with Docker and the `postgres:16-alpine` image available (pre-pull
  or cached). It runs `go test ./tests/integration -count=1`. Do not replace
  testcontainers with a shared external database.
- **Basic CI workflow immediately after Phase 1 (Phase 7A).** Two jobs:
  - unit job (no Docker): `gofmt -l` check, `go vet ./...`,
    `go build ./...`, unit tests without the integration package;
  - integration job (Docker): integration tests via testcontainers.
  Later phases add their tests to the same jobs.
- **Document updates with Phase 7A:** update the stale `migrations/README.md`
  to describe `tests/integration`, testcontainers, the Docker requirement
  for integration tests and the fact that unit tests do not need Docker.
  Remove the obsolete `TEST_DATABASE_URL` instructions.
- **AI evaluation** stays outside normal CI and runs against a real provider
  with a versioned evaluation set.

## 14. Unresolved decisions

1. Authentication provider choice. Compare hosted OIDC options after a short
   trial against cost, data location, PWA login experience and dev setup.
2. Strict or lenient JSON body decoding (unknown fields, trailing data).
   Resolved in Phase 1: strict decoding. Unknown fields, trailing data and
   wrong JSON types return `400 invalid_body`.
3. Owner check status code: `403` or hidden `404` for items owned by someone
   else.
4. Whether a published course with zero published lessons is visible to
   students, and whether chapters without published lessons appear.
5. Chapter position uniqueness fix: resolved in Phase 0 (temporary positive
   positions during reconciliation; no migration).
6. Lesson review roles: can an author approve own lessons in the first cut,
   or is a separate reviewer role required before any publication?
7. Progress: explicit enrolment or implicit on first open. Do progress rows
   follow the current lesson version or stay pinned to the version the
   student read?
8. Exercise attempts in the tutor: stored in the tutoring domain or in
   progress.
9. Frontend framework and repository location (`frontend/` in this repo or
   another repository).
10. AI provider or providers, model tiers, budget per student, data
    processing and privacy terms, and where student messages may be stored.
11. Extraction formats needed for the first authoring pilot (text only, PDF,
    slides).
12. Missing expected version response: `400 version_required` with a JSON
    body field, or `428 Precondition Required` for pure `If-Match` clients.
    Both can be supported; the primary contract must be chosen.
    Resolved in Phase 1: `400 version_required`. Clients send `If-Match`
    (quoted `"course-N"`) or a body `expectedVersion`; both are accepted when
    they agree, and different values return `400 version_mismatch`.
13. Authoring draft creation: whether the author explicitly creates an empty
    draft version before applying a generation, or a dedicated explicit
    "create draft from generation run" use case exists separately from
    application. Either way, application itself never creates a draft.
14. Whether archiving a source after a successful generation run blocks
    later application of that run's artifact. Recommended default: it does
    not block the existing validated run, but blocks new analyses and
    generations.
15. Re-application policy: whether a second application of a different
    artifact to the same draft version is allowed with a new expected
    aggregate version, or one application receipt per target version is the
    limit.
16. Retention of failed or superseded authoring runs and artifacts.

Decisions resolved in this revision: `DATABASE_URL` is mandatory for the
API; the API fails startup when the database is unavailable; `/health` is
liveness and `/ready` is database readiness; unauthenticated Course routes
are development-only and production startup fails without authentication;
chapter removal with lessons returns `409 chapter_has_lessons` with the
database constraint as final protection; client-visible aggregate versions
and ETags with `If-Match`/expected version are part of the Course and Lesson
API design; Phase 0 precedes Phase 1; Phase A1 runs alongside Phase 1; Phase
A2 does not depend on Phase 5; unit tests run without Docker, integration
tests use Testcontainers in a Docker-enabled CI job, and basic CI follows
Phase 1; the AI authoring architecture document now exists.
