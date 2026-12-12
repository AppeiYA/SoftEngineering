package lesson

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes          = 100
	maxTitleRunes       = 200
	maxDescriptionRunes = 2000
	maxContentRunes     = 20000
	maxReasonRunes      = 1000
)

// ObjectiveID identifies one learning objective inside a lesson version.
type ObjectiveID struct {
	value string
}

// NewObjectiveID builds an objective ID.
func NewObjectiveID(raw string) (ObjectiveID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ObjectiveID{}, customerrors.Invalid("lesson_objective_id_invalid", "learning objective id must be 1 to 100 characters")
	}
	return ObjectiveID{value: value}, nil
}

// String returns the raw value.
func (id ObjectiveID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ObjectiveID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ObjectiveID) Equals(other ObjectiveID) bool { return id.value == other.value }

// SectionID identifies one section inside a lesson version.
type SectionID struct {
	value string
}

// NewSectionID builds a section ID.
func NewSectionID(raw string) (SectionID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return SectionID{}, customerrors.Invalid("lesson_section_id_invalid", "section id must be 1 to 100 characters")
	}
	return SectionID{value: value}, nil
}

// String returns the raw value.
func (id SectionID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id SectionID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id SectionID) Equals(other SectionID) bool { return id.value == other.value }

// BlockID identifies one content block inside a lesson version.
type BlockID struct {
	value string
}

// NewBlockID builds a block ID.
func NewBlockID(raw string) (BlockID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return BlockID{}, customerrors.Invalid("lesson_block_id_invalid", "content block id must be 1 to 100 characters")
	}
	return BlockID{value: value}, nil
}

// String returns the raw value.
func (id BlockID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id BlockID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id BlockID) Equals(other BlockID) bool { return id.value == other.value }

// CognitiveLevel describes the thinking level of a learning objective.
type CognitiveLevel string

const (
	CognitiveRemember   CognitiveLevel = "remember"
	CognitiveUnderstand CognitiveLevel = "understand"
	CognitiveApply      CognitiveLevel = "apply"
	CognitiveAnalyze    CognitiveLevel = "analyze"
	CognitiveEvaluate   CognitiveLevel = "evaluate"
	CognitiveCreate     CognitiveLevel = "create"
)

// IsValid reports whether the level is supported.
func (l CognitiveLevel) IsValid() bool {
	switch l {
	case CognitiveRemember, CognitiveUnderstand, CognitiveApply, CognitiveAnalyze, CognitiveEvaluate, CognitiveCreate:
		return true
	default:
		return false
	}
}

// ObjectiveDescription is the text of a learning objective.
type ObjectiveDescription struct {
	value string
}

// NewObjectiveDescription builds an objective description.
func NewObjectiveDescription(raw string) (ObjectiveDescription, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxDescriptionRunes {
		return ObjectiveDescription{}, customerrors.Invalid("lesson_objective_description_invalid", "learning objective description must be 1 to 2000 characters")
	}
	return ObjectiveDescription{value: value}, nil
}

// String returns the raw value.
func (d ObjectiveDescription) String() string { return d.value }

// IsZero reports whether the description is not set.
func (d ObjectiveDescription) IsZero() bool { return d.value == "" }

// LearningObjective is a value that describes one learning outcome.
type LearningObjective struct {
	id          ObjectiveID
	description ObjectiveDescription
	level       CognitiveLevel
}

// NewLearningObjective builds a learning objective.
func NewLearningObjective(id ObjectiveID, description ObjectiveDescription, level CognitiveLevel) (LearningObjective, error) {
	if id.IsZero() {
		return LearningObjective{}, customerrors.Invalid("lesson_objective_id_invalid", "learning objective id must be set")
	}
	if description.IsZero() {
		return LearningObjective{}, customerrors.Invalid("lesson_objective_description_invalid", "learning objective description must be set")
	}
	if !level.IsValid() {
		return LearningObjective{}, customerrors.Invalid("lesson_objective_level_invalid", "learning objective cognitive level is not supported")
	}
	return LearningObjective{id: id, description: description, level: level}, nil
}

// RestoreLearningObjective rebuilds a learning objective from stored data.
func RestoreLearningObjective(id ObjectiveID, description ObjectiveDescription, level CognitiveLevel) (LearningObjective, error) {
	if id.IsZero() {
		return LearningObjective{}, customerrors.Internal("lesson_objective_invalid_state", "stored learning objective id must be set")
	}
	if description.IsZero() {
		return LearningObjective{}, customerrors.Internal("lesson_objective_invalid_state", "stored learning objective description must be set")
	}
	if !level.IsValid() {
		return LearningObjective{}, customerrors.Internal("lesson_objective_invalid_state", "stored learning objective cognitive level is not supported")
	}
	return LearningObjective{id: id, description: description, level: level}, nil
}

// ID returns the objective ID.
func (o LearningObjective) ID() ObjectiveID { return o.id }

// Description returns the objective description.
func (o LearningObjective) Description() ObjectiveDescription { return o.description }

// Level returns the cognitive level.
func (o LearningObjective) Level() CognitiveLevel { return o.level }

// BlockType identifies the kind of a content block.
type BlockType string

const (
	BlockText       BlockType = "text"
	BlockExample    BlockType = "example"
	BlockCallout    BlockType = "callout"
	BlockDiagram    BlockType = "diagram"
	BlockImage      BlockType = "image"
	BlockCode       BlockType = "code"
	BlockComparison BlockType = "comparison"
	BlockReflection BlockType = "reflection"
	BlockExercise   BlockType = "exercise"
	BlockSummary    BlockType = "summary"
)

// IsValid reports whether the block type is supported.
func (t BlockType) IsValid() bool {
	switch t {
	case BlockText, BlockExample, BlockCallout, BlockDiagram, BlockImage, BlockCode, BlockComparison, BlockReflection, BlockExercise, BlockSummary:
		return true
	default:
		return false
	}
}

// DiagramFormat names a supported diagram format.
type DiagramFormat string

const (
	DiagramMermaid DiagramFormat = "mermaid"
)

// IsValid reports whether the diagram format is supported.
func (f DiagramFormat) IsValid() bool {
	return f == DiagramMermaid
}

// BlockMetadata holds optional typed metadata for a content block.
// It avoids unvalidated arbitrary maps while supporting the known block needs.
type BlockMetadata struct {
	language string
	caption  string
	altText  string
	format   string
}

// NewBlockMetadata builds block metadata. Values are trimmed.
func NewBlockMetadata(language, caption, altText, format string) BlockMetadata {
	return BlockMetadata{
		language: strings.TrimSpace(language),
		caption:  strings.TrimSpace(caption),
		altText:  strings.TrimSpace(altText),
		format:   strings.TrimSpace(format),
	}
}

// Language returns the code language, when present.
func (m BlockMetadata) Language() string { return m.language }

// Caption returns the caption, when present.
func (m BlockMetadata) Caption() string { return m.caption }

// AltText returns alternative text, when present.
func (m BlockMetadata) AltText() string { return m.altText }

// Format returns the format name, when present.
func (m BlockMetadata) Format() string { return m.format }

// IsZero reports whether no metadata field is set.
func (m BlockMetadata) IsZero() bool {
	return m.language == "" && m.caption == "" && m.altText == "" && m.format == ""
}

// BlockContent is the main content payload of a block.
type BlockContent struct {
	value string
}

// NewBlockContent builds block content.
func NewBlockContent(raw string) (BlockContent, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxContentRunes {
		return BlockContent{}, customerrors.Invalid("lesson_block_content_invalid", "content block content must be 1 to 20000 characters")
	}
	return BlockContent{value: value}, nil
}

// String returns the raw value.
func (c BlockContent) String() string { return c.value }

// IsZero reports whether the content is not set.
func (c BlockContent) IsZero() bool { return c.value == "" }

// BlockPosition is the place of a block in a section. It starts at 1.
type BlockPosition int

// NewBlockPosition builds a block position.
func NewBlockPosition(n int) (BlockPosition, error) {
	if n < 1 {
		return 0, customerrors.Invalid("lesson_block_position_invalid", "content block position must be 1 or more")
	}
	return BlockPosition(n), nil
}

// Int returns the position as a plain number.
func (p BlockPosition) Int() int { return int(p) }

// ContentBlock is one piece of educational content inside a section.
type ContentBlock struct {
	id       BlockID
	kind     BlockType
	content  BlockContent
	metadata BlockMetadata
	position BlockPosition
}

// NewContentBlock builds a content block and validates type-specific rules.
func NewContentBlock(id BlockID, kind BlockType, content BlockContent, metadata BlockMetadata, position BlockPosition) (ContentBlock, error) {
	if id.IsZero() {
		return ContentBlock{}, customerrors.Invalid("lesson_block_id_invalid", "content block id must be set")
	}
	if !kind.IsValid() {
		return ContentBlock{}, customerrors.Invalid("lesson_block_type_invalid", "content block type is not supported")
	}
	if content.IsZero() {
		return ContentBlock{}, customerrors.Invalid("lesson_block_content_invalid", "content block content must be set")
	}
	if _, err := NewBlockPosition(position.Int()); err != nil {
		return ContentBlock{}, err
	}
	if err := validateBlockMetadata(kind, metadata); err != nil {
		return ContentBlock{}, err
	}
	return ContentBlock{id: id, kind: kind, content: content, metadata: metadata, position: position}, nil
}

// RestoreContentBlock rebuilds a content block from stored data.
func RestoreContentBlock(id BlockID, kind BlockType, content BlockContent, metadata BlockMetadata, position BlockPosition) (ContentBlock, error) {
	if id.IsZero() {
		return ContentBlock{}, customerrors.Internal("lesson_block_invalid_state", "stored content block id must be set")
	}
	if !kind.IsValid() {
		return ContentBlock{}, customerrors.Internal("lesson_block_invalid_state", "stored content block type is not supported")
	}
	if content.IsZero() {
		return ContentBlock{}, customerrors.Internal("lesson_block_invalid_state", "stored content block content must be set")
	}
	if _, err := NewBlockPosition(position.Int()); err != nil {
		return ContentBlock{}, customerrors.Internal("lesson_block_invalid_state", "stored content block position must be 1 or more")
	}
	if err := validateStoredBlockMetadata(kind, metadata); err != nil {
		return ContentBlock{}, err
	}
	return ContentBlock{id: id, kind: kind, content: content, metadata: metadata, position: position}, nil
}

func validateBlockMetadata(kind BlockType, metadata BlockMetadata) error {
	switch kind {
	case BlockDiagram:
		if !DiagramFormat(metadata.Format()).IsValid() {
			return customerrors.Invalid("lesson_block_diagram_format_invalid", "diagram format must be mermaid")
		}
	case BlockCode:
		if strings.TrimSpace(metadata.Language()) == "" {
			return customerrors.Invalid("lesson_block_code_language_invalid", "code block language must be set")
		}
	case BlockImage:
		if strings.TrimSpace(metadata.AltText()) == "" {
			return customerrors.Invalid("lesson_block_image_alt_text_invalid", "image block alt text must be set")
		}
	}
	return nil
}

func validateStoredBlockMetadata(kind BlockType, metadata BlockMetadata) error {
	switch kind {
	case BlockDiagram:
		if !DiagramFormat(metadata.Format()).IsValid() {
			return customerrors.Internal("lesson_block_invalid_state", "stored diagram format must be mermaid")
		}
	case BlockCode:
		if strings.TrimSpace(metadata.Language()) == "" {
			return customerrors.Internal("lesson_block_invalid_state", "stored code block language must be set")
		}
	case BlockImage:
		if strings.TrimSpace(metadata.AltText()) == "" {
			return customerrors.Internal("lesson_block_invalid_state", "stored image block alt text must be set")
		}
	}
	return nil
}

// ID returns the block ID.
func (b ContentBlock) ID() BlockID { return b.id }

// Type returns the block type.
func (b ContentBlock) Type() BlockType { return b.kind }

// Content returns the block content.
func (b ContentBlock) Content() BlockContent { return b.content }

// Metadata returns the block metadata.
func (b ContentBlock) Metadata() BlockMetadata { return b.metadata }

// Position returns the block position.
func (b ContentBlock) Position() BlockPosition { return b.position }

// withPosition returns a copy with a new position.
func (b ContentBlock) withPosition(position BlockPosition) (ContentBlock, error) {
	if _, err := NewBlockPosition(position.Int()); err != nil {
		return ContentBlock{}, err
	}
	next := b
	next.position = position
	return next, nil
}

// SectionTitle is the title of a section.
type SectionTitle struct {
	value string
}

// NewSectionTitle builds a section title.
func NewSectionTitle(raw string) (SectionTitle, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxTitleRunes {
		return SectionTitle{}, customerrors.Invalid("lesson_section_title_invalid", "section title must be 1 to 200 characters")
	}
	return SectionTitle{value: value}, nil
}

// String returns the raw value.
func (t SectionTitle) String() string { return t.value }

// IsZero reports whether the title is not set.
func (t SectionTitle) IsZero() bool { return t.value == "" }

// SectionPosition is the place of a section in a version. It starts at 1.
type SectionPosition int

// NewSectionPosition builds a section position.
func NewSectionPosition(n int) (SectionPosition, error) {
	if n < 1 {
		return 0, customerrors.Invalid("lesson_section_position_invalid", "section position must be 1 or more")
	}
	return SectionPosition(n), nil
}

// Int returns the position as a plain number.
func (p SectionPosition) Int() int { return int(p) }

// Section is an ordered group of content blocks.
type Section struct {
	id       SectionID
	title    SectionTitle
	position SectionPosition
	blocks   []ContentBlock
}

// NewSection builds a section. It starts with no blocks.
func NewSection(id SectionID, title SectionTitle, position SectionPosition) (Section, error) {
	if id.IsZero() {
		return Section{}, customerrors.Invalid("lesson_section_id_invalid", "section id must be set")
	}
	if title.IsZero() {
		return Section{}, customerrors.Invalid("lesson_section_title_invalid", "section title must be set")
	}
	if _, err := NewSectionPosition(position.Int()); err != nil {
		return Section{}, err
	}
	return Section{id: id, title: title, position: position, blocks: []ContentBlock{}}, nil
}

// RestoreSection rebuilds a section from stored data.
func RestoreSection(id SectionID, title SectionTitle, position SectionPosition, blocks []ContentBlock) (Section, error) {
	if id.IsZero() {
		return Section{}, customerrors.Internal("lesson_section_invalid_state", "stored section id must be set")
	}
	if title.IsZero() {
		return Section{}, customerrors.Internal("lesson_section_invalid_state", "stored section title must be set")
	}
	if _, err := NewSectionPosition(position.Int()); err != nil {
		return Section{}, customerrors.Internal("lesson_section_invalid_state", "stored section position must be 1 or more")
	}
	stored := make([]ContentBlock, len(blocks))
	copy(stored, blocks)
	seen := make(map[string]struct{}, len(stored))
	for i, b := range stored {
		if b.ID().IsZero() {
			return Section{}, customerrors.Internal("lesson_block_invalid_state", "stored section has a block without an id")
		}
		key := b.ID().String()
		if _, exists := seen[key]; exists {
			return Section{}, customerrors.Internal("lesson_block_duplicate", "stored section has a duplicate content block id")
		}
		seen[key] = struct{}{}
		if b.Position().Int() != i+1 {
			return Section{}, customerrors.Internal("lesson_block_position_invalid", "stored content blocks must have contiguous positions from 1")
		}
	}
	return Section{id: id, title: title, position: position, blocks: stored}, nil
}

// ID returns the section ID.
func (s Section) ID() SectionID { return s.id }

// Title returns the section title.
func (s Section) Title() SectionTitle { return s.title }

// Position returns the section position.
func (s Section) Position() SectionPosition { return s.position }

// Blocks returns a copy of the blocks in order.
func (s Section) Blocks() []ContentBlock {
	out := make([]ContentBlock, len(s.blocks))
	copy(out, s.blocks)
	return out
}

func (s Section) withTitle(title SectionTitle) (Section, error) {
	if title.IsZero() {
		return Section{}, customerrors.Invalid("lesson_section_title_invalid", "section title must be set")
	}
	next := s
	next.title = title
	next.blocks = s.Blocks()
	return next, nil
}

func (s Section) withPosition(position SectionPosition) (Section, error) {
	if _, err := NewSectionPosition(position.Int()); err != nil {
		return Section{}, err
	}
	next := s
	next.position = position
	next.blocks = s.Blocks()
	return next, nil
}

func (s Section) addBlock(block ContentBlock) (Section, error) {
	if block.ID().IsZero() {
		return Section{}, customerrors.Invalid("lesson_block_id_invalid", "content block id must be set")
	}
	if s.indexOfBlock(block.ID()) >= 0 {
		return Section{}, customerrors.Conflict("lesson_block_already_exists", "this content block id is already used in the section")
	}
	pos, err := NewBlockPosition(len(s.blocks) + 1)
	if err != nil {
		return Section{}, err
	}
	positioned, err := block.withPosition(pos)
	if err != nil {
		return Section{}, err
	}
	next := s
	next.blocks = s.Blocks()
	next.blocks = append(next.blocks, positioned)
	return next, nil
}

func (s Section) updateBlock(block ContentBlock) (Section, error) {
	if block.ID().IsZero() {
		return Section{}, customerrors.Invalid("lesson_block_id_invalid", "content block id must be set")
	}
	i := s.indexOfBlock(block.ID())
	if i < 0 {
		return Section{}, notFoundBlock(block.ID())
	}
	positioned, err := block.withPosition(s.blocks[i].Position())
	if err != nil {
		return Section{}, err
	}
	next := s
	next.blocks = s.Blocks()
	next.blocks[i] = positioned
	return next, nil
}

func (s Section) removeBlock(id BlockID) (Section, error) {
	i := s.indexOfBlock(id)
	if i < 0 {
		return Section{}, notFoundBlock(id)
	}
	next := s
	next.blocks = make([]ContentBlock, 0, len(s.blocks)-1)
	next.blocks = append(next.blocks, s.blocks[:i]...)
	next.blocks = append(next.blocks, s.blocks[i+1:]...)
	renumbered, err := renumberBlocks(next.blocks)
	if err != nil {
		return Section{}, err
	}
	next.blocks = renumbered
	return next, nil
}

func (s Section) moveBlock(id BlockID, to int) (Section, error) {
	from := s.indexOfBlock(id)
	if from < 0 {
		return Section{}, notFoundBlock(id)
	}
	if to < 1 || to > len(s.blocks) {
		return Section{}, customerrors.Invalid("lesson_block_position_invalid", "content block position is outside the section")
	}
	if from == to-1 {
		next := s
		next.blocks = s.Blocks()
		return next, nil
	}
	reordered := make([]ContentBlock, 0, len(s.blocks))
	for i, b := range s.blocks {
		if i == from {
			continue
		}
		reordered = append(reordered, b)
	}
	reordered = append(reordered, ContentBlock{})
	copy(reordered[to:], reordered[to-1:])
	reordered[to-1] = s.blocks[from]
	renumbered, err := renumberBlocks(reordered)
	if err != nil {
		return Section{}, err
	}
	next := s
	next.blocks = renumbered
	return next, nil
}

func renumberBlocks(blocks []ContentBlock) ([]ContentBlock, error) {
	out := make([]ContentBlock, len(blocks))
	for i, b := range blocks {
		pos, err := NewBlockPosition(i + 1)
		if err != nil {
			return nil, err
		}
		nb, err := b.withPosition(pos)
		if err != nil {
			return nil, err
		}
		out[i] = nb
	}
	return out, nil
}

func (s Section) indexOfBlock(id BlockID) int {
	for i, b := range s.blocks {
		if b.ID().Equals(id) {
			return i
		}
	}
	return -1
}

func notFoundBlock(id BlockID) error {
	return customerrors.NotFound("lesson_block_not_found", "content block "+id.String()+" is not part of this section")
}

// ensure timestamps are used by package (compile guard for time import in some cases)
var _ = time.Time{}
