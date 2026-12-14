package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/internal/domain/chapter"
	domainlesson "github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/ports/outbound"
)

func testLessonDB(t *testing.T) (*postgres.LessonRepository, *postgres.CourseRepository, *pgxpool.Pool) {
	t.Helper()
	pool := newTestPool(t)
	return postgres.NewLessonRepository(pool), postgres.NewCourseRepository(pool), pool
}

func mustLessonID(t *testing.T, raw string) domainlesson.ID {
	t.Helper()
	id, err := domainlesson.NewID(raw)
	if err != nil {
		t.Fatalf("lesson id %q: %v", raw, err)
	}
	return id
}

func mustLessonChapterID(t *testing.T, raw string) domainlesson.ChapterID {
	t.Helper()
	id, err := domainlesson.NewChapterID(raw)
	if err != nil {
		t.Fatalf("chapter id %q: %v", raw, err)
	}
	return id
}

func mustLessonPosition(t *testing.T, n int) domainlesson.Position {
	t.Helper()
	p, err := domainlesson.NewPosition(n)
	if err != nil {
		t.Fatalf("position %d: %v", n, err)
	}
	return p
}

func mustVersionTitle(t *testing.T, raw string) domainlesson.VersionTitle {
	t.Helper()
	v, err := domainlesson.NewVersionTitle(raw)
	if err != nil {
		t.Fatalf("title: %v", err)
	}
	return v
}

func mustIntro(t *testing.T, raw string) domainlesson.Introduction {
	t.Helper()
	v, err := domainlesson.NewIntroduction(raw)
	if err != nil {
		t.Fatalf("intro: %v", err)
	}
	return v
}

func mustVersionNumber(t *testing.T, n int) domainlesson.VersionNumber {
	t.Helper()
	v, err := domainlesson.NewVersionNumber(n)
	if err != nil {
		t.Fatalf("version number: %v", err)
	}
	return v
}

func mustObjective(t *testing.T, id, desc string, level domainlesson.CognitiveLevel) domainlesson.LearningObjective {
	t.Helper()
	oid, err := domainlesson.NewObjectiveID(id)
	if err != nil {
		t.Fatalf("objective id: %v", err)
	}
	od, err := domainlesson.NewObjectiveDescription(desc)
	if err != nil {
		t.Fatalf("objective desc: %v", err)
	}
	o, err := domainlesson.NewLearningObjective(oid, od, level)
	if err != nil {
		t.Fatalf("objective: %v", err)
	}
	return o
}

func mustSectionID(t *testing.T, raw string) domainlesson.SectionID {
	t.Helper()
	id, err := domainlesson.NewSectionID(raw)
	if err != nil {
		t.Fatalf("section id: %v", err)
	}
	return id
}

func mustSectionTitle(t *testing.T, raw string) domainlesson.SectionTitle {
	t.Helper()
	v, err := domainlesson.NewSectionTitle(raw)
	if err != nil {
		t.Fatalf("section title: %v", err)
	}
	return v
}

func mustBlockID(t *testing.T, raw string) domainlesson.BlockID {
	t.Helper()
	id, err := domainlesson.NewBlockID(raw)
	if err != nil {
		t.Fatalf("block id: %v", err)
	}
	return id
}

func mustBlockContent(t *testing.T, raw string) domainlesson.BlockContent {
	t.Helper()
	v, err := domainlesson.NewBlockContent(raw)
	if err != nil {
		t.Fatalf("block content: %v", err)
	}
	return v
}

func mustChapterTitleLocal(t *testing.T, raw string) chapter.Title {
	t.Helper()
	title, err := chapter.NewTitle(raw)
	if err != nil {
		t.Fatalf("chapter title %q: %v", raw, err)
	}
	return title
}

func mustReason(t *testing.T, raw string) domainlesson.RejectionReason {
	t.Helper()
	r, err := domainlesson.NewRejectionReason(raw)
	if err != nil {
		t.Fatalf("reason: %v", err)
	}
	return r
}

func seedCourse(t *testing.T, courseRepo *postgres.CourseRepository, courseID string, chapters int) {
	t.Helper()
	c := newCourse(t, courseID, chapters, testBase)
	if err := courseRepo.Create(context.Background(), c); err != nil {
		t.Fatalf("seed course %s: %v", courseID, err)
	}
}

func newLessonAggregate(t *testing.T, lessonID, chapterID string, pos int, at time.Time) *domainlesson.Lesson {
	t.Helper()
	l, err := domainlesson.NewLesson(
		mustLessonID(t, lessonID),
		mustLessonChapterID(t, chapterID),
		mustLessonPosition(t, pos),
		mustVersionTitle(t, "Version 1"),
		mustIntro(t, ""),
		at,
	)
	if err != nil {
		t.Fatalf("new lesson %s: %v", lessonID, err)
	}
	return l
}

func addReadyDraftContent(t *testing.T, l *domainlesson.Lesson, vn int, at time.Time) {
	t.Helper()
	n := mustVersionNumber(t, vn)
	if err := l.UpdateDraftContent(n, mustVersionTitle(t, "Version title"), mustIntro(t, "Introduction text"), at); err != nil {
		t.Fatalf("update draft: %v", err)
	}
	if err := l.AddLearningObjective(n, mustObjective(t, "obj-1", "Explain the topic", domainlesson.CognitiveUnderstand), at); err != nil {
		t.Fatalf("add objective: %v", err)
	}
	if _, err := l.AddSection(n, mustSectionID(t, "sec-1"), mustSectionTitle(t, "Section 1"), at); err != nil {
		t.Fatalf("add section: %v", err)
	}
	if _, err := l.AddContentBlock(n, mustSectionID(t, "sec-1"), mustBlockID(t, "blk-1"), domainlesson.BlockText, mustBlockContent(t, "Hello world"), domainlesson.NewBlockMetadata("", "", "", ""), at); err != nil {
		t.Fatalf("add block: %v", err)
	}
	if _, err := l.AddContentBlock(n, mustSectionID(t, "sec-1"), mustBlockID(t, "blk-2"), domainlesson.BlockCode, mustBlockContent(t, "fmt.Println(\"hi\")"), domainlesson.NewBlockMetadata("go", "", "", ""), at); err != nil {
		t.Fatalf("add code block: %v", err)
	}
}

func publishVersion(t *testing.T, l *domainlesson.Lesson, vn int, at time.Time) {
	t.Helper()
	n := mustVersionNumber(t, vn)
	if err := l.SubmitForReview(n, at); err != nil {
		t.Fatalf("submit v%d: %v", vn, err)
	}
	if err := l.ApproveVersion(n, at); err != nil {
		t.Fatalf("approve v%d: %v", vn, err)
	}
	if err := l.PublishApprovedVersion(n, at); err != nil {
		t.Fatalf("publish v%d: %v", vn, err)
	}
}

func TestLessonRepositoryCreateAndFind(t *testing.T) {
	repo, courseRepo, _ := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 2)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	addReadyDraftContent(t, l, 1, testBase.Add(time.Minute))

	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create lesson: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("find lesson: %v", err)
	}
	if stored.Version != 1 {
		t.Fatalf("version = %d, want 1", stored.Version)
	}
	got := stored.Lesson
	if got.ID().String() != "lesson-1" || got.ChapterID().String() != "course-1-ch-1" || got.Position().Int() != 1 {
		t.Fatalf("identity mismatch: %+v", got)
	}
	if !got.CreatedAt().Equal(testBase) {
		t.Fatalf("created at = %v", got.CreatedAt())
	}
	if _, ok := got.CurrentPublishedVersion(); ok {
		t.Fatalf("expected no published version")
	}
	versions := got.Versions()
	if len(versions) != 1 {
		t.Fatalf("versions = %d, want 1", len(versions))
	}
	v := versions[0]
	if v.Number().Int() != 1 || v.Status() != domainlesson.VersionDraft {
		t.Fatalf("v1 status=%s number=%d", v.Status(), v.Number().Int())
	}
	if v.Title().String() != "Version title" || v.Introduction().String() != "Introduction text" {
		t.Fatalf("version content mismatch: title=%q intro=%q", v.Title().String(), v.Introduction().String())
	}
	if len(v.Objectives()) != 1 || v.Objectives()[0].ID().String() != "obj-1" || v.Objectives()[0].Level() != domainlesson.CognitiveUnderstand {
		t.Fatalf("objectives mismatch: %+v", v.Objectives())
	}
	if len(v.Sections()) != 1 {
		t.Fatalf("sections=%d", len(v.Sections()))
	}
	s := v.Sections()[0]
	if s.ID().String() != "sec-1" || s.Position().Int() != 1 {
		t.Fatalf("section mismatch")
	}
	blocks := s.Blocks()
	if len(blocks) != 2 {
		t.Fatalf("blocks=%d", len(blocks))
	}
	if blocks[0].ID().String() != "blk-1" || blocks[0].Position().Int() != 1 || blocks[0].Type() != domainlesson.BlockText {
		t.Fatalf("block 1 mismatch")
	}
	if blocks[1].ID().String() != "blk-2" || blocks[1].Type() != domainlesson.BlockCode || blocks[1].Metadata().Language() != "go" {
		t.Fatalf("block 2 mismatch")
	}
}

func TestLessonRepositoryFindMissing(t *testing.T) {
	repo, _, _ := testLessonDB(t)
	_, err := repo.FindByID(context.Background(), mustLessonID(t, "missing"))
	if !errors.Is(err, outbound.ErrLessonNotFound) {
		t.Fatalf("error = %v, want ErrLessonNotFound", err)
	}
}

func TestLessonRepositoryListByChapter(t *testing.T) {
	repo, courseRepo, _ := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 2)

	for i, id := range []string{"lesson-3", "lesson-1", "lesson-2"} {
		l := newLessonAggregate(t, id, "course-1-ch-1", i+1, testBase.Add(time.Duration(i)*time.Minute))
		if err := repo.Create(ctx, l); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	other := newLessonAggregate(t, "lesson-other", "course-1-ch-2", 1, testBase)
	if err := repo.Create(ctx, other); err != nil {
		t.Fatalf("create other: %v", err)
	}

	first, total, err := repo.ListByChapter(ctx, mustLessonChapterID(t, "course-1-ch-1"), outbound.LessonFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 3 || len(first) != 2 {
		t.Fatalf("total=%d len=%d", total, len(first))
	}
	if first[0].ID().String() != "lesson-3" || first[1].ID().String() != "lesson-1" {
		t.Fatalf("page 1 order: %s %s", first[0].ID().String(), first[1].ID().String())
	}

	second, total, err := repo.ListByChapter(ctx, mustLessonChapterID(t, "course-1-ch-1"), outbound.LessonFilter{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if total != 3 || len(second) != 1 || second[0].ID().String() != "lesson-2" {
		t.Fatalf("page 2 unexpected total=%d len=%d", total, len(second))
	}
}

func TestLessonRepositoryUpdatePreservesHistoryAndBumpsVersion(t *testing.T) {
	repo, courseRepo, _ := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	addReadyDraftContent(t, l, 1, testBase.Add(time.Minute))
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	got := stored.Lesson
	at := testBase.Add(2 * time.Minute)
	publishVersion(t, got, 1, at)
	at = at.Add(time.Minute)
	if _, err := got.CreateDraftFromPublishedVersion(at); err != nil {
		t.Fatalf("create draft v2: %v", err)
	}
	at = at.Add(time.Minute)
	if err := got.UpdateDraftContent(mustVersionNumber(t, 2), mustVersionTitle(t, "Version 2 title"), mustIntro(t, "Updated intro"), at); err != nil {
		t.Fatalf("update draft v2: %v", err)
	}
	// reorder/add objective to ensure ordering preserved
	if err := got.AddLearningObjective(mustVersionNumber(t, 2), mustObjective(t, "obj-2", "Apply it", domainlesson.CognitiveApply), at); err != nil {
		t.Fatalf("add objective v2: %v", err)
	}
	if err := repo.Update(ctx, outbound.StoredLesson{Lesson: got, Version: stored.Version}); err != nil {
		t.Fatalf("update: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Version != 2 {
		t.Fatalf("version=%d want 2", reloaded.Version)
	}
	cur, ok := reloaded.Lesson.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 1 {
		t.Fatalf("current published not v1")
	}
	versions := reloaded.Lesson.Versions()
	if len(versions) != 2 {
		t.Fatalf("versions=%d want 2", len(versions))
	}
	if versions[0].Status() != domainlesson.VersionPublished || versions[1].Status() != domainlesson.VersionDraft {
		t.Fatalf("statuses=%s,%s", versions[0].Status(), versions[1].Status())
	}
	if versions[1].Title().String() != "Version 2 title" {
		t.Fatalf("v2 title=%q", versions[1].Title().String())
	}
	if len(versions[1].Objectives()) != 2 || versions[1].Objectives()[1].ID().String() != "obj-2" {
		t.Fatalf("v2 objectives not preserved")
	}
}

func TestLessonRepositoryUpdateRejectsStaleVersion(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create: %v", err)
	}

	first, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	second, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	if err := first.Lesson.UpdateDraftContent(mustVersionNumber(t, 1), mustVersionTitle(t, "First writer"), mustIntro(t, ""), testBase.Add(time.Minute)); err != nil {
		t.Fatalf("rename first: %v", err)
	}
	if err := repo.Update(ctx, first); err != nil {
		t.Fatalf("first update: %v", err)
	}

	if err := second.Lesson.UpdateDraftContent(mustVersionNumber(t, 1), mustVersionTitle(t, "Second writer"), mustIntro(t, ""), testBase.Add(time.Minute)); err != nil {
		t.Fatalf("rename second: %v", err)
	}
	err = repo.Update(ctx, second)
	if !errors.Is(err, outbound.ErrLessonConflict) {
		t.Fatalf("error=%v want ErrLessonConflict", err)
	}

	after, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if after.Version != 2 {
		t.Fatalf("version=%d want 2", after.Version)
	}
	if after.Lesson.Versions()[0].Title().String() != "First writer" {
		t.Fatalf("title=%q", after.Lesson.Versions()[0].Title().String())
	}
	var versionRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM lesson_versions WHERE lesson_id = $1", "lesson-1").Scan(&versionRows); err != nil {
		t.Fatalf("count versions: %v", err)
	}
	if versionRows != 1 {
		t.Fatalf("version rows=%d want 1", versionRows)
	}
}

func TestLessonRepositoryUpdateMissing(t *testing.T) {
	repo, courseRepo, _ := testLessonDB(t)
	seedCourse(t, courseRepo, "course-1", 1)
	l := newLessonAggregate(t, "ghost", "course-1-ch-1", 1, testBase)
	err := repo.Update(context.Background(), outbound.StoredLesson{Lesson: l, Version: 1})
	if !errors.Is(err, outbound.ErrLessonNotFound) {
		t.Fatalf("error=%v want ErrLessonNotFound", err)
	}
}

func TestLessonRepositoryCreateRollsBackOnDuplicate(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l1 := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	addReadyDraftContent(t, l1, 1, testBase.Add(time.Minute))
	if err := repo.Create(ctx, l1); err != nil {
		t.Fatalf("first create: %v", err)
	}

	l2 := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 2, testBase.Add(time.Hour))
	addReadyDraftContent(t, l2, 1, testBase.Add(2*time.Hour))
	// make l2 different nested data so we can detect rollback
	if err := l2.AddLearningObjective(mustVersionNumber(t, 1), mustObjective(t, "obj-2", "Extra", domainlesson.CognitiveApply), testBase.Add(2*time.Hour)); err != nil {
		t.Fatalf("add objective: %v", err)
	}
	err := repo.Create(ctx, l2)
	if err == nil {
		t.Fatal("expected duplicate create error")
	}
	if got := pgCode(t, err); got != "23505" {
		t.Fatalf("sqlstate=%s want 23505 err=%v", got, err)
	}

	var objectiveRows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM learning_objectives WHERE lesson_id = $1", "lesson-1").Scan(&objectiveRows); err != nil {
		t.Fatalf("count objectives: %v", err)
	}
	if objectiveRows != 1 {
		t.Fatalf("objective rows=%d want 1 (rollback)", objectiveRows)
	}
}

func TestLessonRepositoryCurrentPublishedPointerAndHistory(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	addReadyDraftContent(t, l, 1, testBase.Add(time.Minute))
	publishVersion(t, l, 1, testBase.Add(2*time.Minute))
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	cur, ok := stored.Lesson.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 1 {
		t.Fatalf("current published = %v ok=%v", cur, ok)
	}

	// publish v2
	got := stored.Lesson
	at := testBase.Add(3 * time.Minute)
	if _, err := got.CreateDraftFromPublishedVersion(at); err != nil {
		t.Fatalf("create v2: %v", err)
	}
	at = at.Add(time.Minute)
	publishVersion(t, got, 2, at)
	if err := repo.Update(ctx, outbound.StoredLesson{Lesson: got, Version: stored.Version}); err != nil {
		t.Fatalf("update: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	cur, ok = reloaded.Lesson.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 2 {
		t.Fatalf("current published=%v ok=%v want v2", cur, ok)
	}
	versions := reloaded.Lesson.Versions()
	if len(versions) != 2 {
		t.Fatalf("versions=%d", len(versions))
	}
	if versions[0].Status() != domainlesson.VersionPublished || versions[1].Status() != domainlesson.VersionPublished {
		t.Fatalf("history statuses wrong: %s %s", versions[0].Status(), versions[1].Status())
	}

	var pointer int
	if err := pool.QueryRow(ctx, "SELECT current_published_version FROM lessons WHERE id=$1", "lesson-1").Scan(&pointer); err != nil {
		t.Fatalf("read pointer: %v", err)
	}
	if pointer != 2 {
		t.Fatalf("pointer=%d want 2", pointer)
	}
}

func TestLessonRepositoryOneActiveCandidateConstraint(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Force an invalid second draft directly in DB; partial unique index must reject it.
	_, err := pool.Exec(ctx, `
INSERT INTO lesson_versions (lesson_id, version_number, title, introduction, status, rejection_reason, created_at, updated_at)
VALUES ($1, 2, 'V2', '', 'draft', '', $2, $2)`, "lesson-1", testBase)
	if err == nil {
		t.Fatal("expected DB constraint error for second active candidate")
	}
	if got := pgCode(t, err); got != "23505" {
		t.Fatalf("sqlstate=%s want 23505 err=%v", got, err)
	}
}

func TestLessonRepositoryInvalidPersistedData(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()
	seedCourse(t, courseRepo, "course-1", 1)

	l := newLessonAggregate(t, "lesson-1", "course-1-ch-1", 1, testBase)
	addReadyDraftContent(t, l, 1, testBase.Add(time.Minute))
	publishVersion(t, l, 1, testBase.Add(2*time.Minute))
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Break aggregate consistency in a way DB allows but domain restore rejects:
	// version remains published while current_published_version pointer is NULL.
	if _, err := pool.Exec(ctx, `UPDATE lessons SET current_published_version = NULL WHERE id = $1`, "lesson-1"); err != nil {
		t.Fatalf("corrupt pointer: %v", err)
	}

	_, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err == nil {
		t.Fatal("expected restoration error")
	}
}

func TestLessonRepositoryUpdateDisambiguatesDuplicateChapterIDAcrossCourses(t *testing.T) {
	repo, courseRepo, pool := testLessonDB(t)
	ctx := context.Background()

	// Two courses intentionally share the same chapter ID (allowed by composite PK).
	c1 := newCourse(t, "course-1", 0, testBase)
	chID := mustChapterID(t, "shared-ch")
	chTitle := mustChapterTitleLocal(t, "Shared")
	if _, err := c1.AddChapter(chID, chTitle, testBase); err != nil {
		t.Fatalf("add chapter c1: %v", err)
	}
	if err := courseRepo.Create(ctx, c1); err != nil {
		t.Fatalf("create c1: %v", err)
	}

	// Create lesson while chapter ID is unambiguous.
	l := newLessonAggregate(t, "lesson-1", "shared-ch", 1, testBase)
	if err := repo.Create(ctx, l); err != nil {
		t.Fatalf("create lesson: %v", err)
	}

	// Introduce ambiguity after creation (same chapter id in another course).
	c2 := newCourse(t, "course-2", 0, testBase)
	if _, err := c2.AddChapter(chID, chTitle, testBase); err != nil {
		t.Fatalf("add chapter c2: %v", err)
	}
	if err := courseRepo.Create(ctx, c2); err != nil {
		t.Fatalf("create c2: %v", err)
	}

	stored, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if err := stored.Lesson.UpdateDraftContent(mustVersionNumber(t, 1), mustVersionTitle(t, "Updated"), mustIntro(t, ""), testBase.Add(time.Minute)); err != nil {
		t.Fatalf("update draft: %v", err)
	}
	// Update must not fail due ambiguous chapter ID; it should resolve course via existing lesson row.
	if err := repo.Update(ctx, stored); err != nil {
		t.Fatalf("update should resolve course via existing lesson row: %v", err)
	}

	reloaded, err := repo.FindByID(ctx, mustLessonID(t, "lesson-1"))
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Lesson.Versions()[0].Title().String() != "Updated" {
		t.Fatalf("title not updated")
	}

	// Sanity: the lesson row is still anchored to course-1.
	var courseID string
	if err := pool.QueryRow(ctx, `SELECT course_id FROM lessons WHERE id=$1`, "lesson-1").Scan(&courseID); err != nil {
		t.Fatalf("select course_id: %v", err)
	}
	if courseID != "course-1" {
		t.Fatalf("course_id=%q want course-1", courseID)
	}
}

func TestLessonRepositoryCreateFailsOnAmbiguousChapterID(t *testing.T) {
	repo, courseRepo, _ := testLessonDB(t)
	ctx := context.Background()

	// Same chapter ID exists in two courses -> create cannot resolve persistence course_id.
	for _, courseID := range []string{"course-1", "course-2"} {
		c := newCourse(t, courseID, 0, testBase)
		chID := mustChapterID(t, "shared-ch")
		chTitle := mustChapterTitleLocal(t, "Shared")
		if _, err := c.AddChapter(chID, chTitle, testBase); err != nil {
			t.Fatalf("add chapter: %v", err)
		}
		if err := courseRepo.Create(ctx, c); err != nil {
			t.Fatalf("create course: %v", err)
		}
	}

	l := newLessonAggregate(t, "lesson-1", "shared-ch", 1, testBase)
	err := repo.Create(ctx, l)
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
}
