package lesson_test

import (
	"testing"
	"time"

	"github.com/seplatform/backend/internal/domain/lesson"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

var base = time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)

func mustLessonID(t *testing.T, raw string) lesson.ID {
	t.Helper()
	id, err := lesson.NewID(raw)
	if err != nil {
		t.Fatalf("lesson id: %v", err)
	}
	return id
}

func mustChapterID(t *testing.T, raw string) lesson.ChapterID {
	t.Helper()
	id, err := lesson.NewChapterID(raw)
	if err != nil {
		t.Fatalf("chapter id: %v", err)
	}
	return id
}

func mustPosition(t *testing.T, n int) lesson.Position {
	t.Helper()
	p, err := lesson.NewPosition(n)
	if err != nil {
		t.Fatalf("position: %v", err)
	}
	return p
}

func mustVersionTitle(t *testing.T, raw string) lesson.VersionTitle {
	t.Helper()
	v, err := lesson.NewVersionTitle(raw)
	if err != nil {
		t.Fatalf("version title: %v", err)
	}
	return v
}

func mustIntro(t *testing.T, raw string) lesson.Introduction {
	t.Helper()
	v, err := lesson.NewIntroduction(raw)
	if err != nil {
		t.Fatalf("intro: %v", err)
	}
	return v
}

func mustVersionNumber(t *testing.T, n int) lesson.VersionNumber {
	t.Helper()
	v, err := lesson.NewVersionNumber(n)
	if err != nil {
		t.Fatalf("version number: %v", err)
	}
	return v
}

func mustObjectiveID(t *testing.T, raw string) lesson.ObjectiveID {
	t.Helper()
	id, err := lesson.NewObjectiveID(raw)
	if err != nil {
		t.Fatalf("objective id: %v", err)
	}
	return id
}

func mustObjectiveDesc(t *testing.T, raw string) lesson.ObjectiveDescription {
	t.Helper()
	d, err := lesson.NewObjectiveDescription(raw)
	if err != nil {
		t.Fatalf("objective desc: %v", err)
	}
	return d
}

func mustObjective(t *testing.T, id, desc string, level lesson.CognitiveLevel) lesson.LearningObjective {
	t.Helper()
	o, err := lesson.NewLearningObjective(mustObjectiveID(t, id), mustObjectiveDesc(t, desc), level)
	if err != nil {
		t.Fatalf("objective: %v", err)
	}
	return o
}

func mustSectionID(t *testing.T, raw string) lesson.SectionID {
	t.Helper()
	id, err := lesson.NewSectionID(raw)
	if err != nil {
		t.Fatalf("section id: %v", err)
	}
	return id
}

func mustSectionTitle(t *testing.T, raw string) lesson.SectionTitle {
	t.Helper()
	v, err := lesson.NewSectionTitle(raw)
	if err != nil {
		t.Fatalf("section title: %v", err)
	}
	return v
}

func mustBlockID(t *testing.T, raw string) lesson.BlockID {
	t.Helper()
	id, err := lesson.NewBlockID(raw)
	if err != nil {
		t.Fatalf("block id: %v", err)
	}
	return id
}

func mustBlockContent(t *testing.T, raw string) lesson.BlockContent {
	t.Helper()
	c, err := lesson.NewBlockContent(raw)
	if err != nil {
		t.Fatalf("block content: %v", err)
	}
	return c
}

func mustSectionPosition(t *testing.T, n int) lesson.SectionPosition {
	t.Helper()
	p, err := lesson.NewSectionPosition(n)
	if err != nil {
		t.Fatalf("section position: %v", err)
	}
	return p
}

func mustBlockPosition(t *testing.T, n int) lesson.BlockPosition {
	t.Helper()
	p, err := lesson.NewBlockPosition(n)
	if err != nil {
		t.Fatalf("block position: %v", err)
	}
	return p
}

func newLesson(t *testing.T) *lesson.Lesson {
	t.Helper()
	l, err := lesson.NewLesson(mustLessonID(t, "lesson-1"), mustChapterID(t, "chapter-1"), mustPosition(t, 1), mustVersionTitle(t, "Intro"), mustIntro(t, ""), base)
	if err != nil {
		t.Fatalf("new lesson: %v", err)
	}
	return l
}

func wantKind(t *testing.T, err error, kind customerrors.Kind) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error kind %s, got nil", kind)
	}
	if got := customerrors.KindOf(err); got != kind {
		t.Fatalf("kind = %s, want %s (err=%v)", got, kind, err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %s, got nil", code)
	}
	if got := customerrors.CodeOf(err); got != code {
		t.Fatalf("code = %s, want %s (err=%v)", got, code, err)
	}
}

func addReadyContent(t *testing.T, l *lesson.Lesson, at time.Time) {
	t.Helper()
	vn := mustVersionNumber(t, 1)
	if err := l.UpdateDraftContent(vn, mustVersionTitle(t, "Intro"), mustIntro(t, "  Welcome to the lesson  "), at); err != nil {
		t.Fatalf("update draft: %v", err)
	}
	if err := l.AddLearningObjective(vn, mustObjective(t, "obj-1", "Understand basics", lesson.CognitiveUnderstand), at); err != nil {
		t.Fatalf("add objective: %v", err)
	}
	if _, err := l.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "Section 1"), at); err != nil {
		t.Fatalf("add section: %v", err)
	}
	if _, err := l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "blk-1"), lesson.BlockText, mustBlockContent(t, "Hello"), lesson.NewBlockMetadata("", "", "", ""), at); err != nil {
		t.Fatalf("add block: %v", err)
	}
}

func makeReadyForReview(t *testing.T, l *lesson.Lesson, at time.Time) {
	t.Helper()
	addReadyContent(t, l, at)
	if err := l.SubmitForReview(mustVersionNumber(t, 1), at); err != nil {
		t.Fatalf("submit: %v", err)
	}
}

func TestNewLessonCreatesInitialDraft(t *testing.T) {
	l := newLesson(t)
	if l.ID().String() != "lesson-1" {
		t.Fatalf("id = %s", l.ID().String())
	}
	if l.ChapterID().String() != "chapter-1" {
		t.Fatalf("chapter id = %s", l.ChapterID().String())
	}
	if l.Position().Int() != 1 {
		t.Fatalf("position = %d", l.Position().Int())
	}
	if !l.CreatedAt().Equal(base) || !l.UpdatedAt().Equal(base) {
		t.Fatalf("times = %v/%v", l.CreatedAt(), l.UpdatedAt())
	}
	versions := l.Versions()
	if len(versions) != 1 {
		t.Fatalf("versions = %d", len(versions))
	}
	v := versions[0]
	if v.Number().Int() != 1 {
		t.Fatalf("version number = %d", v.Number().Int())
	}
	if v.Status() != lesson.VersionDraft {
		t.Fatalf("status = %s", v.Status())
	}
	if v.Title().String() != "Intro" {
		t.Fatalf("title = %q", v.Title().String())
	}
	if !v.Introduction().IsEmpty() {
		t.Fatalf("intro should be empty")
	}
	if len(v.Objectives()) != 0 || len(v.Sections()) != 0 {
		t.Fatalf("draft should start empty")
	}
	if _, ok := l.CurrentPublishedVersion(); ok {
		t.Fatalf("should have no published version")
	}
}

func TestNewLessonValidation(t *testing.T) {
	_, err := lesson.NewLesson(lesson.ID{}, mustChapterID(t, "c"), mustPosition(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), base)
	wantCode(t, err, "lesson_id_invalid")
	_, err = lesson.NewLesson(mustLessonID(t, "l"), lesson.ChapterID{}, mustPosition(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), base)
	wantCode(t, err, "lesson_chapter_id_invalid")
	_, err = lesson.NewLesson(mustLessonID(t, "l"), mustChapterID(t, "c"), lesson.Position(0), mustVersionTitle(t, "T"), mustIntro(t, ""), base)
	wantCode(t, err, "lesson_position_invalid")
	_, err = lesson.NewLesson(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), lesson.VersionTitle{}, mustIntro(t, ""), base)
	wantCode(t, err, "lesson_version_title_invalid")
	_, err = lesson.NewLesson(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), time.Time{})
	wantCode(t, err, "lesson_timestamp_invalid")
}

func TestUpdateDraftContentAndTimestamp(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	if err := l.UpdateDraftContent(mustVersionNumber(t, 1), mustVersionTitle(t, "Updated"), mustIntro(t, "  Hello  "), at); err != nil {
		t.Fatalf("update: %v", err)
	}
	v, _ := l.Version(mustVersionNumber(t, 1))
	if v.Title().String() != "Updated" {
		t.Fatalf("title = %q", v.Title().String())
	}
	if v.Introduction().String() != "Hello" {
		t.Fatalf("intro = %q", v.Introduction().String())
	}
	if !v.UpdatedAt().Equal(at) || !l.UpdatedAt().Equal(at) {
		t.Fatalf("timestamps not propagated: v=%v l=%v", v.UpdatedAt(), l.UpdatedAt())
	}
	// before last change
	err := l.UpdateDraftContent(mustVersionNumber(t, 1), mustVersionTitle(t, "X"), mustIntro(t, "Y"), base)
	wantCode(t, err, "lesson_timestamp_invalid")
}

func TestSectionAndBlockOrdering(t *testing.T) {
	l := newLesson(t)
	vn := mustVersionNumber(t, 1)
	at := base.Add(time.Minute)
	s1, err := l.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "One"), at)
	if err != nil {
		t.Fatalf("add s1: %v", err)
	}
	if s1.Position().Int() != 1 {
		t.Fatalf("s1 pos=%d", s1.Position().Int())
	}
	if _, err := l.AddSection(vn, mustSectionID(t, "sec-2"), mustSectionTitle(t, "Two"), at); err != nil {
		t.Fatalf("add s2: %v", err)
	}
	if _, err := l.AddSection(vn, mustSectionID(t, "sec-3"), mustSectionTitle(t, "Three"), at); err != nil {
		t.Fatalf("add s3: %v", err)
	}

	b1, err := l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b1"), lesson.BlockText, mustBlockContent(t, "A"), lesson.NewBlockMetadata("", "", "", ""), at)
	if err != nil {
		t.Fatalf("add b1: %v", err)
	}
	if b1.Position().Int() != 1 {
		t.Fatalf("b1 pos=%d", b1.Position().Int())
	}
	if _, err := l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b2"), lesson.BlockText, mustBlockContent(t, "B"), lesson.NewBlockMetadata("", "", "", ""), at); err != nil {
		t.Fatalf("add b2: %v", err)
	}
	if _, err := l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b3"), lesson.BlockText, mustBlockContent(t, "C"), lesson.NewBlockMetadata("", "", "", ""), at); err != nil {
		t.Fatalf("add b3: %v", err)
	}

	// move block
	if err := l.MoveContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b3"), mustBlockPosition(t, 1), at); err != nil {
		t.Fatalf("move block: %v", err)
	}
	v, _ := l.Version(vn)
	blocks := v.Sections()[0].Blocks()
	if blocks[0].ID().String() != "b3" || blocks[1].ID().String() != "b1" || blocks[2].ID().String() != "b2" {
		t.Fatalf("block order wrong: %+v", []string{blocks[0].ID().String(), blocks[1].ID().String(), blocks[2].ID().String()})
	}
	for i, b := range blocks {
		if b.Position().Int() != i+1 {
			t.Fatalf("block %d pos=%d", i, b.Position().Int())
		}
	}

	// remove block closes gap
	if err := l.RemoveContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b1"), at); err != nil {
		t.Fatalf("remove block: %v", err)
	}
	v, _ = l.Version(vn)
	blocks = v.Sections()[0].Blocks()
	if len(blocks) != 2 || blocks[0].ID().String() != "b3" || blocks[1].ID().String() != "b2" {
		t.Fatalf("after remove order wrong")
	}
	if blocks[0].Position().Int() != 1 || blocks[1].Position().Int() != 2 {
		t.Fatalf("positions not contiguous after remove")
	}

	// move section
	if err := l.MoveSection(vn, mustSectionID(t, "sec-3"), mustSectionPosition(t, 1), at); err != nil {
		t.Fatalf("move section: %v", err)
	}
	v, _ = l.Version(vn)
	secs := v.Sections()
	if secs[0].ID().String() != "sec-3" || secs[1].ID().String() != "sec-1" || secs[2].ID().String() != "sec-2" {
		t.Fatalf("section order wrong")
	}
	for i, s := range secs {
		if s.Position().Int() != i+1 {
			t.Fatalf("section pos wrong at %d", i)
		}
	}

	// remove section closes gap
	if err := l.RemoveSection(vn, mustSectionID(t, "sec-1"), at); err != nil {
		t.Fatalf("remove section: %v", err)
	}
	v, _ = l.Version(vn)
	secs = v.Sections()
	if len(secs) != 2 || secs[0].ID().String() != "sec-3" || secs[1].ID().String() != "sec-2" {
		t.Fatalf("section order after remove wrong")
	}
}

func TestSectionAndBlockValidation(t *testing.T) {
	l := newLesson(t)
	vn := mustVersionNumber(t, 1)
	at := base.Add(time.Minute)
	if _, err := l.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "One"), at); err != nil {
		t.Fatalf("add section: %v", err)
	}
	// duplicate section
	_, err := l.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "Dup"), at)
	wantCode(t, err, "lesson_section_already_exists")
	// invalid section position move
	err = l.MoveSection(vn, mustSectionID(t, "sec-1"), mustSectionPosition(t, 2), at)
	wantCode(t, err, "lesson_section_position_invalid")

	// add block
	_, err = l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b1"), lesson.BlockText, mustBlockContent(t, "ok"), lesson.NewBlockMetadata("", "", "", ""), at)
	if err != nil {
		t.Fatalf("add block: %v", err)
	}
	// duplicate block id within version
	_, err = l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b1"), lesson.BlockText, mustBlockContent(t, "ok"), lesson.NewBlockMetadata("", "", "", ""), at)
	wantCode(t, err, "lesson_block_already_exists")
	// invalid block position
	err = l.MoveContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b1"), mustBlockPosition(t, 2), at)
	wantCode(t, err, "lesson_block_position_invalid")
	// unknown section
	_, err = l.AddContentBlock(vn, mustSectionID(t, "nope"), mustBlockID(t, "b2"), lesson.BlockText, mustBlockContent(t, "ok"), lesson.NewBlockMetadata("", "", "", ""), at)
	wantCode(t, err, "lesson_section_not_found")
}

func TestObjectiveManagement(t *testing.T) {
	l := newLesson(t)
	vn := mustVersionNumber(t, 1)
	at := base.Add(time.Minute)
	obj := mustObjective(t, "obj-1", "Describe X", lesson.CognitiveRemember)
	if err := l.AddLearningObjective(vn, obj, at); err != nil {
		t.Fatalf("add objective: %v", err)
	}
	v, _ := l.Version(vn)
	if len(v.Objectives()) != 1 {
		t.Fatalf("objectives=%d", len(v.Objectives()))
	}
	// duplicate
	err := l.AddLearningObjective(vn, obj, at)
	wantCode(t, err, "lesson_objective_already_exists")
	// update
	updated := mustObjective(t, "obj-1", "Explain X", lesson.CognitiveUnderstand)
	if err := l.UpdateLearningObjective(vn, updated, at); err != nil {
		t.Fatalf("update objective: %v", err)
	}
	v, _ = l.Version(vn)
	if v.Objectives()[0].Description().String() != "Explain X" || v.Objectives()[0].Level() != lesson.CognitiveUnderstand {
		t.Fatalf("objective not updated")
	}
	// update missing
	err = l.UpdateLearningObjective(vn, mustObjective(t, "obj-x", "X", lesson.CognitiveApply), at)
	wantCode(t, err, "lesson_objective_not_found")
	// remove
	if err := l.RemoveLearningObjective(vn, mustObjectiveID(t, "obj-1"), at); err != nil {
		t.Fatalf("remove: %v", err)
	}
	v, _ = l.Version(vn)
	if len(v.Objectives()) != 0 {
		t.Fatalf("expected empty objectives")
	}
	err = l.RemoveLearningObjective(vn, mustObjectiveID(t, "obj-1"), at)
	wantCode(t, err, "lesson_objective_not_found")
}

func TestContentValidation(t *testing.T) {
	// invalid block type
	_, err := lesson.NewContentBlock(mustBlockID(t, "b1"), lesson.BlockType("video"), mustBlockContent(t, "x"), lesson.NewBlockMetadata("", "", "", ""), mustBlockPosition(t, 1))
	wantCode(t, err, "lesson_block_type_invalid")
	// empty content
	_, err = lesson.NewBlockContent("   ")
	wantCode(t, err, "lesson_block_content_invalid")
	// diagram requires mermaid format
	_, err = lesson.NewContentBlock(mustBlockID(t, "b1"), lesson.BlockDiagram, mustBlockContent(t, "graph TD; A-->B"), lesson.NewBlockMetadata("", "", "", ""), mustBlockPosition(t, 1))
	wantCode(t, err, "lesson_block_diagram_format_invalid")
	_, err = lesson.NewContentBlock(mustBlockID(t, "b1"), lesson.BlockDiagram, mustBlockContent(t, "graph TD; A-->B"), lesson.NewBlockMetadata("", "", "", "plantuml"), mustBlockPosition(t, 1))
	wantCode(t, err, "lesson_block_diagram_format_invalid")
	// valid mermaid diagram
	b, err := lesson.NewContentBlock(mustBlockID(t, "b1"), lesson.BlockDiagram, mustBlockContent(t, "graph TD; A-->B"), lesson.NewBlockMetadata("", "", "", "mermaid"), mustBlockPosition(t, 1))
	if err != nil {
		t.Fatalf("valid diagram: %v", err)
	}
	if b.Metadata().Format() != "mermaid" {
		t.Fatalf("format=%s", b.Metadata().Format())
	}
	// code block requires language
	_, err = lesson.NewContentBlock(mustBlockID(t, "b2"), lesson.BlockCode, mustBlockContent(t, "fmt.Println(\"hi\")"), lesson.NewBlockMetadata("", "", "", ""), mustBlockPosition(t, 1))
	wantCode(t, err, "lesson_block_code_language_invalid")
	_, err = lesson.NewContentBlock(mustBlockID(t, "b2"), lesson.BlockCode, mustBlockContent(t, "fmt.Println(\"hi\")"), lesson.NewBlockMetadata("go", "", "", ""), mustBlockPosition(t, 1))
	if err != nil {
		t.Fatalf("valid code block: %v", err)
	}
	// image block requires alt text
	_, err = lesson.NewContentBlock(mustBlockID(t, "b3"), lesson.BlockImage, mustBlockContent(t, "https://example.com/img.png"), lesson.NewBlockMetadata("", "", "", ""), mustBlockPosition(t, 1))
	wantCode(t, err, "lesson_block_image_alt_text_invalid")
	_, err = lesson.NewContentBlock(mustBlockID(t, "b3"), lesson.BlockImage, mustBlockContent(t, "https://example.com/img.png"), lesson.NewBlockMetadata("", "", "diagram of flow", ""), mustBlockPosition(t, 1))
	if err != nil {
		t.Fatalf("valid image block: %v", err)
	}
	// cognitive level validation
	_, err = lesson.NewLearningObjective(mustObjectiveID(t, "o1"), mustObjectiveDesc(t, "d"), lesson.CognitiveLevel("guess"))
	wantCode(t, err, "lesson_objective_level_invalid")
}

func TestLifecycleTransitionsHappyPath(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	addReadyContent(t, l, at)
	vn := mustVersionNumber(t, 1)

	if err := l.SubmitForReview(vn, at); err != nil {
		t.Fatalf("submit: %v", err)
	}
	v, _ := l.Version(vn)
	if v.Status() != lesson.VersionInReview {
		t.Fatalf("status=%s", v.Status())
	}

	if err := l.RejectVersion(vn, mustReason(t, "Needs work"), at); err != nil {
		t.Fatalf("reject: %v", err)
	}
	v, _ = l.Version(vn)
	if v.Status() != lesson.VersionRejected || v.RejectionReason().String() != "Needs work" {
		t.Fatalf("rejected state wrong")
	}

	if err := l.ReturnRejectedVersionToDraft(vn, at); err != nil {
		t.Fatalf("return to draft: %v", err)
	}
	v, _ = l.Version(vn)
	if v.Status() != lesson.VersionDraft || !v.RejectionReason().IsZero() {
		t.Fatalf("draft state wrong")
	}

	if err := l.SubmitForReview(vn, at); err != nil {
		t.Fatalf("submit2: %v", err)
	}
	if err := l.ApproveVersion(vn, at); err != nil {
		t.Fatalf("approve: %v", err)
	}
	v, _ = l.Version(vn)
	if v.Status() != lesson.VersionApproved {
		t.Fatalf("status=%s", v.Status())
	}

	if err := l.PublishApprovedVersion(vn, at); err != nil {
		t.Fatalf("publish: %v", err)
	}
	v, _ = l.Version(vn)
	if v.Status() != lesson.VersionPublished {
		t.Fatalf("status=%s", v.Status())
	}
	cur, ok := l.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 1 {
		t.Fatalf("current published wrong")
	}
}

func mustReason(t *testing.T, raw string) lesson.RejectionReason {
	t.Helper()
	r, err := lesson.NewRejectionReason(raw)
	if err != nil {
		t.Fatalf("reason: %v", err)
	}
	return r
}

func TestInvalidLifecycleTransitions(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	vn := mustVersionNumber(t, 1)
	addReadyContent(t, l, at)

	// cannot approve draft
	wantCode(t, l.ApproveVersion(vn, at), "lesson_version_invalid_transition")
	// cannot reject draft
	wantCode(t, l.RejectVersion(vn, mustReason(t, "x"), at), "lesson_version_invalid_transition")
	// cannot publish draft
	wantCode(t, l.PublishApprovedVersion(vn, at), "lesson_version_invalid_transition")
	// cannot return draft to draft
	wantCode(t, l.ReturnRejectedVersionToDraft(vn, at), "lesson_version_invalid_transition")

	if err := l.SubmitForReview(vn, at); err != nil {
		t.Fatalf("submit: %v", err)
	}
	// cannot submit in_review
	wantCode(t, l.SubmitForReview(vn, at), "lesson_version_invalid_transition")
	// cannot publish in_review
	wantCode(t, l.PublishApprovedVersion(vn, at), "lesson_version_invalid_transition")
	// cannot return in_review to draft
	wantCode(t, l.ReturnRejectedVersionToDraft(vn, at), "lesson_version_invalid_transition")

	if err := l.ApproveVersion(vn, at); err != nil {
		t.Fatalf("approve: %v", err)
	}
	// cannot submit approved
	wantCode(t, l.SubmitForReview(vn, at), "lesson_version_invalid_transition")
	// cannot reject approved
	wantCode(t, l.RejectVersion(vn, mustReason(t, "x"), at), "lesson_version_invalid_transition")

	if err := l.PublishApprovedVersion(vn, at); err != nil {
		t.Fatalf("publish: %v", err)
	}
	// cannot approve published
	wantCode(t, l.ApproveVersion(vn, at), "lesson_version_invalid_transition")
}

func TestSubmitValidation(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	vn := mustVersionNumber(t, 1)
	// empty intro
	if err := l.AddLearningObjective(vn, mustObjective(t, "obj-1", "d", lesson.CognitiveApply), at); err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "S"), at); err != nil {
		t.Fatal(err)
	}
	err := l.SubmitForReview(vn, at)
	wantCode(t, err, "lesson_version_introduction_invalid")

	// intro present but no objectives
	l2 := newLesson(t)
	_ = l2.UpdateDraftContent(vn, mustVersionTitle(t, "T"), mustIntro(t, "intro"), at)
	_, _ = l2.AddSection(vn, mustSectionID(t, "sec-1"), mustSectionTitle(t, "S"), at)
	err = l2.SubmitForReview(vn, at)
	wantCode(t, err, "lesson_objective_required")

	// no sections
	l3 := newLesson(t)
	_ = l3.UpdateDraftContent(vn, mustVersionTitle(t, "T"), mustIntro(t, "intro"), at)
	_ = l3.AddLearningObjective(vn, mustObjective(t, "obj-1", "d", lesson.CognitiveApply), at)
	err = l3.SubmitForReview(vn, at)
	wantCode(t, err, "lesson_section_required")
}

func TestRejectionReasonRequired(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	vn := mustVersionNumber(t, 1)
	addReadyContent(t, l, at)
	if err := l.SubmitForReview(vn, at); err != nil {
		t.Fatal(err)
	}
	err := l.RejectVersion(vn, lesson.RejectionReason{}, at)
	wantCode(t, err, "lesson_rejection_reason_invalid")
	_, err = lesson.NewRejectionReason("   ")
	wantCode(t, err, "lesson_rejection_reason_invalid")
}

func TestPublishedVersionImmutability(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	vn := mustVersionNumber(t, 1)
	addReadyContent(t, l, at)
	if err := l.SubmitForReview(vn, at); err != nil {
		t.Fatal(err)
	}
	if err := l.ApproveVersion(vn, at); err != nil {
		t.Fatal(err)
	}
	if err := l.PublishApprovedVersion(vn, at); err != nil {
		t.Fatal(err)
	}

	err := l.UpdateDraftContent(vn, mustVersionTitle(t, "X"), mustIntro(t, "Y"), at)
	wantCode(t, err, "lesson_version_published_immutable")
	err = l.AddLearningObjective(vn, mustObjective(t, "obj-2", "d", lesson.CognitiveCreate), at)
	wantCode(t, err, "lesson_version_published_immutable")
	_, err = l.AddSection(vn, mustSectionID(t, "sec-2"), mustSectionTitle(t, "S2"), at)
	wantCode(t, err, "lesson_version_published_immutable")
	_, err = l.AddContentBlock(vn, mustSectionID(t, "sec-1"), mustBlockID(t, "b2"), lesson.BlockText, mustBlockContent(t, "x"), lesson.NewBlockMetadata("", "", "", ""), at)
	wantCode(t, err, "lesson_version_published_immutable")
	err = l.RemoveSection(vn, mustSectionID(t, "sec-1"), at)
	wantCode(t, err, "lesson_version_published_immutable")
}

func TestPublishAndVersionHistoryAndNewDraftFromPublished(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	vn1 := mustVersionNumber(t, 1)
	addReadyContent(t, l, at)
	if err := l.SubmitForReview(vn1, at); err != nil {
		t.Fatal(err)
	}
	if err := l.ApproveVersion(vn1, at); err != nil {
		t.Fatal(err)
	}
	if err := l.PublishApprovedVersion(vn1, at); err != nil {
		t.Fatal(err)
	}

	// cannot create when there is an active candidate? none now
	v2, err := l.CreateDraftFromPublishedVersion(at.Add(time.Minute))
	if err != nil {
		t.Fatalf("create draft from published: %v", err)
	}
	if v2.Number().Int() != 2 {
		t.Fatalf("v2 number=%d", v2.Number().Int())
	}
	if v2.Status() != lesson.VersionDraft {
		t.Fatalf("v2 status=%s", v2.Status())
	}
	// content cloned
	if v2.Title().String() != "Intro" {
		t.Fatalf("title=%q", v2.Title().String())
	}
	if v2.Introduction().String() != "Welcome to the lesson" {
		t.Fatalf("intro=%q", v2.Introduction().String())
	}
	if len(v2.Objectives()) != 1 || len(v2.Sections()) != 1 || len(v2.Sections()[0].Blocks()) != 1 {
		t.Fatalf("cloned content missing")
	}

	// only one active candidate
	_, err = l.CreateDraftFromPublishedVersion(at.Add(time.Minute))
	wantCode(t, err, "lesson_version_candidate_exists")

	// publish v2 preserves v1 as history
	at2 := at.Add(2 * time.Minute)
	if err := l.SubmitForReview(mustVersionNumber(t, 2), at2); err != nil {
		t.Fatal(err)
	}
	if err := l.ApproveVersion(mustVersionNumber(t, 2), at2); err != nil {
		t.Fatal(err)
	}
	if err := l.PublishApprovedVersion(mustVersionNumber(t, 2), at2); err != nil {
		t.Fatal(err)
	}

	versions := l.Versions()
	if len(versions) != 2 {
		t.Fatalf("versions=%d", len(versions))
	}
	if versions[0].Status() != lesson.VersionPublished || versions[1].Status() != lesson.VersionPublished {
		t.Fatalf("both should be published in history")
	}
	cur, ok := l.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 2 {
		t.Fatalf("current published should be v2")
	}
	// v1 still exists
	v1, err := l.Version(mustVersionNumber(t, 1))
	if err != nil || v1.Status() != lesson.VersionPublished {
		t.Fatalf("v1 history lost")
	}
}

func TestCreateDraftFromPublishedRequiresCurrentPublished(t *testing.T) {
	l := newLesson(t)
	at := base.Add(time.Minute)
	_, err := l.CreateDraftFromPublishedVersion(at)
	wantCode(t, err, "lesson_version_candidate_exists") // draft exists
}

func TestRestoreValidLesson(t *testing.T) {
	vn1 := mustVersionNumber(t, 1)
	v1, err := lesson.RestoreLessonVersion(
		vn1,
		mustVersionTitle(t, "Intro"),
		mustIntro(t, "Hello"),
		[]lesson.LearningObjective{mustObjective(t, "obj-1", "d", lesson.CognitiveAnalyze)},
		[]lesson.Section{mustSection(t, "sec-1", "S1", 1, []lesson.ContentBlock{mustBlock(t, "b1", lesson.BlockDiagram, "graph TD;A-->B", "mermaid", 1)})},
		lesson.VersionPublished,
		lesson.RejectionReason{},
		base,
		base.Add(time.Minute),
	)
	if err != nil {
		t.Fatalf("restore version: %v", err)
	}
	pub := mustVersionNumber(t, 1)
	l, err := lesson.Restore(mustLessonID(t, "lesson-1"), mustChapterID(t, "chapter-1"), mustPosition(t, 2), []lesson.LessonVersion{v1}, &pub, base, base.Add(time.Minute))
	if err != nil {
		t.Fatalf("restore lesson: %v", err)
	}
	cur, ok := l.CurrentPublishedVersion()
	if !ok || cur.Number().Int() != 1 {
		t.Fatalf("current published missing")
	}
	if l.Position().Int() != 2 {
		t.Fatalf("position=%d", l.Position().Int())
	}
}

func mustSection(t *testing.T, id, title string, pos int, blocks []lesson.ContentBlock) lesson.Section {
	t.Helper()
	s, err := lesson.RestoreSection(mustSectionID(t, id), mustSectionTitle(t, title), mustSectionPosition(t, pos), blocks)
	if err != nil {
		t.Fatalf("restore section: %v", err)
	}
	return s
}

func mustBlock(t *testing.T, id string, kind lesson.BlockType, content, format string, pos int) lesson.ContentBlock {
	t.Helper()
	b, err := lesson.RestoreContentBlock(mustBlockID(t, id), kind, mustBlockContent(t, content), lesson.NewBlockMetadata("", "", "", format), mustBlockPosition(t, pos))
	if err != nil {
		t.Fatalf("restore block: %v", err)
	}
	return b
}

func TestRestoreInvalidLesson(t *testing.T) {
	validV1, err := lesson.NewLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), base)
	if err != nil {
		t.Fatal(err)
	}
	pub := mustVersionNumber(t, 1)

	// no versions
	_, err = lesson.Restore(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), nil, nil, base, base)
	wantCode(t, err, "lesson_invalid_state")

	// bad position
	_, err = lesson.Restore(mustLessonID(t, "l"), mustChapterID(t, "c"), lesson.Position(0), []lesson.LessonVersion{validV1}, nil, base, base)
	wantCode(t, err, "lesson_invalid_state")

	// duplicate version numbers
	_, err = lesson.Restore(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), []lesson.LessonVersion{validV1, validV1}, nil, base, base)
	wantCode(t, err, "lesson_version_duplicate")

	// published pointer but version not published
	_, err = lesson.Restore(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), []lesson.LessonVersion{validV1}, &pub, base, base)
	wantCode(t, err, "lesson_version_invalid_state")

	// two active candidates
	v1 := validV1
	v2, err := lesson.NewLessonVersion(mustVersionNumber(t, 2), mustVersionTitle(t, "T2"), mustIntro(t, ""), base)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lesson.Restore(mustLessonID(t, "l"), mustChapterID(t, "c"), mustPosition(t, 1), []lesson.LessonVersion{v1, v2}, nil, base, base)
	wantCode(t, err, "lesson_version_invalid_state")
}

func TestRestoreInvalidVersion(t *testing.T) {
	// invalid status
	_, err := lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), nil, nil, lesson.VersionStatus("nope"), lesson.RejectionReason{}, base, base)
	wantCode(t, err, "lesson_version_invalid_state")

	// rejected without reason
	_, err = lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), nil, nil, lesson.VersionRejected, lesson.RejectionReason{}, base, base)
	wantCode(t, err, "lesson_version_invalid_state")

	// reason on non-rejected
	reason := mustReason(t, "x")
	_, err = lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), nil, nil, lesson.VersionDraft, reason, base, base)
	wantCode(t, err, "lesson_version_invalid_state")

	// published but not ready (missing objectives/sections/intro)
	_, err = lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, ""), nil, nil, lesson.VersionPublished, lesson.RejectionReason{}, base, base)
	wantCode(t, err, "lesson_version_invalid_state")

	// duplicate section ids
	sec := mustSection(t, "sec-1", "S", 1, nil)
	_, err = lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, "i"), []lesson.LearningObjective{mustObjective(t, "obj-1", "d", lesson.CognitiveApply)}, []lesson.Section{sec, sec}, lesson.VersionDraft, lesson.RejectionReason{}, base, base)
	wantCode(t, err, "lesson_section_duplicate")

	// non-contiguous section positions
	sec2 := mustSection(t, "sec-2", "S2", 3, nil)
	_, err = lesson.RestoreLessonVersion(mustVersionNumber(t, 1), mustVersionTitle(t, "T"), mustIntro(t, "i"), []lesson.LearningObjective{mustObjective(t, "obj-1", "d", lesson.CognitiveApply)}, []lesson.Section{sec, sec2}, lesson.VersionDraft, lesson.RejectionReason{}, base, base)
	wantCode(t, err, "lesson_section_position_invalid")

	// duplicate block ids inside section
	b := mustBlock(t, "b1", lesson.BlockText, "hello", "", 1)
	badBlock := mustBlock(t, "b1", lesson.BlockText, "hello2", "", 2)
	_, err = lesson.RestoreSection(mustSectionID(t, "sec-1"), mustSectionTitle(t, "S"), mustSectionPosition(t, 1), []lesson.ContentBlock{b, badBlock})
	wantCode(t, err, "lesson_block_duplicate")
}
