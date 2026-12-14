// Package referencesource holds the ReferenceSource aggregate: the
// bibliographic description of a reference and the metadata of the files that
// belong to it.
//
// The original file bytes do not live in this package. A source owns one or
// more SourceAsset metadata records, while object storage keeps the bytes.
// Extraction, analysis and lesson generation live in their own domains.
//
// The package imports only the standard library and shared errors. It has no
// JSON, database or HTTP tags.
package referencesource

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	maxIDRunes                = 100
	maxTitleRunes             = 300
	maxAuthorsRunes           = 500
	maxEditionRunes           = 100
	maxPublisherRunes         = 300
	maxURLRunes               = 2048
	maxVersionLabelRunes      = 100
	maxISBNRunes              = 32
	maxLanguageRunes          = 50
	maxRightsHolderRunes      = 300
	maxLicenseNoteRunes       = 2000
	maxOwnerIDRunes           = 100
	maxStorageKeyRunes        = 1000
	maxFilenameRunes          = 255
	maxContentTypeRunes       = 200
	maxChecksumRunes          = 128
	maxExcerptCharsLimitValue = 5000
	minPublicationYear        = 1000
	maxPublicationYear        = 3000
)

// ID identifies one reference source.
type ID struct {
	value string
}

// NewID builds a reference source ID.
func NewID(raw string) (ID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return ID{}, customerrors.Invalid("reference_source_id_invalid", "reference source id must be 1 to 100 characters")
	}
	return ID{value: value}, nil
}

// String returns the raw value.
func (id ID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id ID) IsZero() bool { return id.value == "" }

// Equals compares two IDs.
func (id ID) Equals(other ID) bool { return id.value == other.value }

// Title is the title of a reference source.
type Title struct {
	value string
}

// NewTitle builds a source title.
func NewTitle(raw string) (Title, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxTitleRunes {
		return Title{}, customerrors.Invalid("reference_source_title_invalid", "reference source title must be 1 to 300 characters")
	}
	return Title{value: value}, nil
}

// String returns the raw value.
func (t Title) String() string { return t.value }

// IsZero reports whether the title is not set.
func (t Title) IsZero() bool { return t.value == "" }

// SourceType is the kind of reference material.
type SourceType string

const (
	SourceTypeTextbook      SourceType = "textbook"
	SourceTypeBook          SourceType = "book"
	SourceTypePDF           SourceType = "pdf"
	SourceTypeSlides        SourceType = "slides"
	SourceTypePaper         SourceType = "paper"
	SourceTypeArticle       SourceType = "article"
	SourceTypeDocumentation SourceType = "documentation"
	SourceTypeStandard      SourceType = "standard"
	SourceTypeOther         SourceType = "other"
)

// IsValid reports whether the source type is known.
func (t SourceType) IsValid() bool {
	switch t {
	case SourceTypeTextbook, SourceTypeBook, SourceTypePDF, SourceTypeSlides,
		SourceTypePaper, SourceTypeArticle, SourceTypeDocumentation,
		SourceTypeStandard, SourceTypeOther:
		return true
	default:
		return false
	}
}

// ParseSourceType converts a raw value into a source type.
func ParseSourceType(raw string) (SourceType, error) {
	t := SourceType(strings.TrimSpace(raw))
	if !t.IsValid() {
		return "", customerrors.Invalid("reference_source_type_invalid", "reference source type is not known")
	}
	return t, nil
}

// AccessPolicy says who may read the original material.
type AccessPolicy string

const (
	AccessPublic        AccessPolicy = "public"
	AccessPrivateUpload AccessPolicy = "private_upload"
	AccessLicensed      AccessPolicy = "licensed_internal"
	AccessRestricted    AccessPolicy = "restricted"
)

// IsValid reports whether the access policy is known.
func (p AccessPolicy) IsValid() bool {
	switch p {
	case AccessPublic, AccessPrivateUpload, AccessLicensed, AccessRestricted:
		return true
	default:
		return false
	}
}

// ParseAccessPolicy converts a raw value into an access policy.
func ParseAccessPolicy(raw string) (AccessPolicy, error) {
	p := AccessPolicy(strings.TrimSpace(raw))
	if !p.IsValid() {
		return "", customerrors.Invalid("reference_source_access_invalid", "reference source access policy is not known")
	}
	return p, nil
}

// Status is the lifecycle state of a source.
type Status string

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

// IsValid reports whether the status is known.
func (s Status) IsValid() bool { return s == StatusActive || s == StatusArchived }

// Bibliographic holds optional publication details. A zero PublicationYear
// means that the year is not known.
type Bibliographic struct {
	authors         string
	edition         string
	publicationYear int
	publisher       string
	url             string
	versionLabel    string
	isbn            string
	language        string
}

// NewBibliographic validates the optional bibliographic fields.
func NewBibliographic(authors, edition string, publicationYear int, publisher, url, versionLabel, isbn, language string) (Bibliographic, error) {
	authors = strings.TrimSpace(authors)
	edition = strings.TrimSpace(edition)
	publisher = strings.TrimSpace(publisher)
	url = strings.TrimSpace(url)
	versionLabel = strings.TrimSpace(versionLabel)
	isbn = strings.TrimSpace(isbn)
	language = strings.TrimSpace(language)

	if utf8.RuneCountInString(authors) > maxAuthorsRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_authors_invalid", "reference source authors must be at most 500 characters")
	}
	if utf8.RuneCountInString(edition) > maxEditionRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_edition_invalid", "reference source edition must be at most 100 characters")
	}
	if publicationYear != 0 && (publicationYear < minPublicationYear || publicationYear > maxPublicationYear) {
		return Bibliographic{}, customerrors.Invalid("reference_source_year_invalid", "reference source publication year is out of range")
	}
	if utf8.RuneCountInString(publisher) > maxPublisherRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_publisher_invalid", "reference source publisher must be at most 300 characters")
	}
	if utf8.RuneCountInString(url) > maxURLRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_url_invalid", "reference source url must be at most 2048 characters")
	}
	if url != "" && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return Bibliographic{}, customerrors.Invalid("reference_source_url_invalid", "reference source url must start with http:// or https://")
	}
	if utf8.RuneCountInString(versionLabel) > maxVersionLabelRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_version_invalid", "reference source version must be at most 100 characters")
	}
	if utf8.RuneCountInString(isbn) > maxISBNRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_isbn_invalid", "reference source isbn must be at most 32 characters")
	}
	if utf8.RuneCountInString(language) > maxLanguageRunes {
		return Bibliographic{}, customerrors.Invalid("reference_source_language_invalid", "reference source language must be at most 50 characters")
	}

	return Bibliographic{
		authors:         authors,
		edition:         edition,
		publicationYear: publicationYear,
		publisher:       publisher,
		url:             url,
		versionLabel:    versionLabel,
		isbn:            isbn,
		language:        language,
	}, nil
}

// Authors returns the author or organisation line.
func (b Bibliographic) Authors() string { return b.authors }

// Edition returns the edition.
func (b Bibliographic) Edition() string { return b.edition }

// PublicationYear returns the year, or zero when it is not known.
func (b Bibliographic) PublicationYear() int { return b.publicationYear }

// Publisher returns the publisher.
func (b Bibliographic) Publisher() string { return b.publisher }

// URL returns the public URL, when one exists.
func (b Bibliographic) URL() string { return b.url }

// VersionLabel returns the version of the material.
func (b Bibliographic) VersionLabel() string { return b.versionLabel }

// ISBN returns the ISBN, when one exists.
func (b Bibliographic) ISBN() string { return b.isbn }

// Language returns the language.
func (b Bibliographic) Language() string { return b.language }

// Policies describe what the system may do with the source.
type Policies struct {
	allowProcessing     bool
	allowQuotation      bool
	allowRedistribution bool
	maxExcerptChars     int
}

// NewPolicies builds the processing and quotation rules for a source.
func NewPolicies(allowProcessing, allowQuotation, allowRedistribution bool, maxExcerptChars int) (Policies, error) {
	if allowQuotation {
		if maxExcerptChars < 1 || maxExcerptChars > maxExcerptCharsLimit() {
			return Policies{}, customerrors.Invalid("reference_source_quotation_invalid", "quoted excerpts need a positive maximum length")
		}
	} else if maxExcerptChars != 0 {
		return Policies{}, customerrors.Invalid("reference_source_quotation_invalid", "a source that cannot be quoted must have a zero excerpt limit")
	}
	return Policies{
		allowProcessing:     allowProcessing,
		allowQuotation:      allowQuotation,
		allowRedistribution: allowRedistribution,
		maxExcerptChars:     maxExcerptChars,
	}, nil
}

func maxExcerptCharsLimit() int { return maxExcerptCharsLimitValue }

// AllowProcessing reports whether extraction and analysis are allowed.
func (p Policies) AllowProcessing() bool { return p.allowProcessing }

// AllowQuotation reports whether short internal quotes may be stored.
func (p Policies) AllowQuotation() bool { return p.allowQuotation }

// AllowRedistribution reports whether excerpts may flow into published content.
func (p Policies) AllowRedistribution() bool { return p.allowRedistribution }

// MaxExcerptChars returns the maximum quote length, or zero when quoting is off.
func (p Policies) MaxExcerptChars() int { return p.maxExcerptChars }

// AssetID identifies one uploaded file.
type AssetID struct {
	value string
}

// NewAssetID builds a source asset ID.
func NewAssetID(raw string) (AssetID, error) {
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxIDRunes {
		return AssetID{}, customerrors.Invalid("reference_asset_id_invalid", "source asset id must be 1 to 100 characters")
	}
	return AssetID{value: value}, nil
}

// String returns the raw value.
func (id AssetID) String() string { return id.value }

// IsZero reports whether the ID is not set.
func (id AssetID) IsZero() bool { return id.value == "" }

// Equals compares two asset IDs.
func (id AssetID) Equals(other AssetID) bool { return id.value == other.value }

// AssetStatus is the state of an uploaded file.
type AssetStatus string

const (
	AssetActive      AssetStatus = "active"
	AssetSuperseded  AssetStatus = "superseded"
	AssetQuarantined AssetStatus = "quarantined"
)

// IsValid reports whether the asset status is known.
func (s AssetStatus) IsValid() bool {
	return s == AssetActive || s == AssetSuperseded || s == AssetQuarantined
}

// SourceAsset is metadata about one uploaded file. The bytes live in object
// storage under StorageKey.
type SourceAsset struct {
	id               AssetID
	storageKey       string
	originalFilename string
	contentType      string
	sizeBytes        int64
	checksum         string
	status           AssetStatus
	uploadedAt       time.Time
}

// NewSourceAsset builds an active asset record.
func NewSourceAsset(id AssetID, storageKey, originalFilename, contentType string, sizeBytes int64, checksum string, now time.Time) (SourceAsset, error) {
	return newSourceAsset(id, storageKey, originalFilename, contentType, sizeBytes, checksum, AssetActive, now)
}

func newSourceAsset(id AssetID, storageKey, originalFilename, contentType string, sizeBytes int64, checksum string, status AssetStatus, now time.Time) (SourceAsset, error) {
	if id.IsZero() {
		return SourceAsset{}, customerrors.Invalid("reference_asset_id_invalid", "source asset id must be set")
	}
	storageKey = strings.TrimSpace(storageKey)
	if storageKey == "" || utf8.RuneCountInString(storageKey) > maxStorageKeyRunes {
		return SourceAsset{}, customerrors.Invalid("reference_asset_storage_key_invalid", "source asset storage key must be 1 to 1000 characters")
	}
	originalFilename = strings.TrimSpace(originalFilename)
	if originalFilename == "" || utf8.RuneCountInString(originalFilename) > maxFilenameRunes {
		return SourceAsset{}, customerrors.Invalid("reference_asset_filename_invalid", "source asset filename must be 1 to 255 characters")
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" || utf8.RuneCountInString(contentType) > maxContentTypeRunes {
		return SourceAsset{}, customerrors.Invalid("reference_asset_content_type_invalid", "source asset content type must be 1 to 200 characters")
	}
	if sizeBytes < 1 {
		return SourceAsset{}, customerrors.Invalid("reference_asset_size_invalid", "source asset size must be positive")
	}
	checksum = strings.TrimSpace(checksum)
	if checksum == "" || utf8.RuneCountInString(checksum) > maxChecksumRunes {
		return SourceAsset{}, customerrors.Invalid("reference_asset_checksum_invalid", "source asset checksum must be 1 to 128 characters")
	}
	if !status.IsValid() {
		return SourceAsset{}, customerrors.Internal("reference_asset_invalid_state", "stored source asset status is not known")
	}
	if now.IsZero() {
		return SourceAsset{}, customerrors.Invalid("reference_asset_timestamp_invalid", "source asset time must be set")
	}
	return SourceAsset{
		id:               id,
		storageKey:       storageKey,
		originalFilename: originalFilename,
		contentType:      contentType,
		sizeBytes:        sizeBytes,
		checksum:         checksum,
		status:           status,
		uploadedAt:       now.UTC(),
	}, nil
}

// RestoreSourceAsset rebuilds an asset from stored data.
func RestoreSourceAsset(id AssetID, storageKey, originalFilename, contentType string, sizeBytes int64, checksum string, status AssetStatus, uploadedAt time.Time) (SourceAsset, error) {
	return newSourceAsset(id, storageKey, originalFilename, contentType, sizeBytes, checksum, status, uploadedAt)
}

// ID returns the asset ID.
func (a SourceAsset) ID() AssetID { return a.id }

// StorageKey returns the object storage key.
func (a SourceAsset) StorageKey() string { return a.storageKey }

// OriginalFilename returns the uploaded file name.
func (a SourceAsset) OriginalFilename() string { return a.originalFilename }

// ContentType returns the media type.
func (a SourceAsset) ContentType() string { return a.contentType }

// SizeBytes returns the file size.
func (a SourceAsset) SizeBytes() int64 { return a.sizeBytes }

// Checksum returns the content checksum.
func (a SourceAsset) Checksum() string { return a.checksum }

// Status returns the asset status.
func (a SourceAsset) Status() AssetStatus { return a.status }

// UploadedAt returns the upload time.
func (a SourceAsset) UploadedAt() time.Time { return a.uploadedAt }

// IsActive reports whether the asset is active.
func (a SourceAsset) IsActive() bool { return a.status == AssetActive }

// ReferenceSource is the aggregate root for reference metadata and assets.
type ReferenceSource struct {
	id            ID
	title         Title
	sourceType    SourceType
	bibliographic Bibliographic
	accessPolicy  AccessPolicy
	policies      Policies
	rightsHolder  string
	licenseNote   string
	ownerID       string
	status        Status
	assets        []SourceAsset
	createdAt     time.Time
	updatedAt     time.Time
}

// NewReferenceSource builds an active reference source with no assets.
func NewReferenceSource(
	id ID,
	title Title,
	sourceType SourceType,
	bibliographic Bibliographic,
	accessPolicy AccessPolicy,
	policies Policies,
	rightsHolder, licenseNote, ownerID string,
	now time.Time,
) (*ReferenceSource, error) {
	if id.IsZero() {
		return nil, customerrors.Invalid("reference_source_id_invalid", "reference source id must be set")
	}
	if title.IsZero() {
		return nil, customerrors.Invalid("reference_source_title_invalid", "reference source title must be set")
	}
	if !sourceType.IsValid() {
		return nil, customerrors.Invalid("reference_source_type_invalid", "reference source type is not known")
	}
	if !accessPolicy.IsValid() {
		return nil, customerrors.Invalid("reference_source_access_invalid", "reference source access policy is not known")
	}
	rightsHolder = strings.TrimSpace(rightsHolder)
	if utf8.RuneCountInString(rightsHolder) > maxRightsHolderRunes {
		return nil, customerrors.Invalid("reference_source_rights_invalid", "reference source rights holder must be at most 300 characters")
	}
	licenseNote = strings.TrimSpace(licenseNote)
	if utf8.RuneCountInString(licenseNote) > maxLicenseNoteRunes {
		return nil, customerrors.Invalid("reference_source_license_invalid", "reference source license note must be at most 2000 characters")
	}
	ownerID = strings.TrimSpace(ownerID)
	if utf8.RuneCountInString(ownerID) > maxOwnerIDRunes {
		return nil, customerrors.Invalid("reference_source_owner_invalid", "reference source owner id must be at most 100 characters")
	}
	if now.IsZero() {
		return nil, customerrors.Invalid("reference_source_timestamp_invalid", "reference source create time must be set")
	}
	return &ReferenceSource{
		id:            id,
		title:         title,
		sourceType:    sourceType,
		bibliographic: bibliographic,
		accessPolicy:  accessPolicy,
		policies:      policies,
		rightsHolder:  rightsHolder,
		licenseNote:   licenseNote,
		ownerID:       ownerID,
		status:        StatusActive,
		assets:        []SourceAsset{},
		createdAt:     now.UTC(),
		updatedAt:     now.UTC(),
	}, nil
}

// RestoreReferenceSource rebuilds a source and checks its stored invariants.
func RestoreReferenceSource(
	id ID,
	title Title,
	sourceType SourceType,
	bibliographic Bibliographic,
	accessPolicy AccessPolicy,
	policies Policies,
	rightsHolder, licenseNote, ownerID string,
	status Status,
	assets []SourceAsset,
	createdAt, updatedAt time.Time,
) (*ReferenceSource, error) {
	if id.IsZero() {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source id must be set")
	}
	if title.IsZero() {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source title must be set")
	}
	if !sourceType.IsValid() {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source type is not known")
	}
	if !accessPolicy.IsValid() {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source access policy is not known")
	}
	if !status.IsValid() {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source status is not known")
	}
	if err := validateTimes(createdAt, updatedAt); err != nil {
		return nil, err
	}
	if _, err := NewPolicies(policies.allowProcessing, policies.allowQuotation, policies.allowRedistribution, policies.maxExcerptChars); err != nil {
		return nil, customerrors.Internal("reference_source_invalid_state", "stored reference source policies are invalid")
	}

	stored := make([]SourceAsset, len(assets))
	copy(stored, assets)
	seenIDs := make(map[string]struct{}, len(stored))
	seenChecksums := make(map[string]struct{}, len(stored))
	for _, a := range stored {
		if a.ID().IsZero() {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source asset id must be set")
		}
		if !a.Status().IsValid() {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source asset status is not known")
		}
		if a.UploadedAt().IsZero() {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source asset upload time must be set")
		}
		if a.UploadedAt().After(updatedAt) {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source asset uploaded after source update")
		}
		if _, exists := seenIDs[a.ID().String()]; exists {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source has duplicate asset ids")
		}
		seenIDs[a.ID().String()] = struct{}{}
		if _, exists := seenChecksums[a.Checksum()]; exists {
			return nil, customerrors.Internal("reference_source_invalid_state", "stored source has duplicate asset checksums")
		}
		seenChecksums[a.Checksum()] = struct{}{}
	}

	return &ReferenceSource{
		id:            id,
		title:         title,
		sourceType:    sourceType,
		bibliographic: bibliographic,
		accessPolicy:  accessPolicy,
		policies:      policies,
		rightsHolder:  rightsHolder,
		licenseNote:   licenseNote,
		ownerID:       ownerID,
		status:        status,
		assets:        stored,
		createdAt:     createdAt.UTC(),
		updatedAt:     updatedAt.UTC(),
	}, nil
}

// ID returns the source ID.
func (s *ReferenceSource) ID() ID { return s.id }

// Title returns the source title.
func (s *ReferenceSource) Title() Title { return s.title }

// SourceType returns the source type.
func (s *ReferenceSource) SourceType() SourceType { return s.sourceType }

// Bibliographic returns the bibliographic details.
func (s *ReferenceSource) Bibliographic() Bibliographic { return s.bibliographic }

// AccessPolicy returns the access policy.
func (s *ReferenceSource) AccessPolicy() AccessPolicy { return s.accessPolicy }

// Policies returns the processing and quotation rules.
func (s *ReferenceSource) Policies() Policies { return s.policies }

// RightsHolder returns the rights holder line.
func (s *ReferenceSource) RightsHolder() string { return s.rightsHolder }

// LicenseNote returns the free-form license note.
func (s *ReferenceSource) LicenseNote() string { return s.licenseNote }

// OwnerID returns the owner identifier.
func (s *ReferenceSource) OwnerID() string { return s.ownerID }

// Status returns the lifecycle status.
func (s *ReferenceSource) Status() Status { return s.status }

// IsArchived reports whether the source is archived.
func (s *ReferenceSource) IsArchived() bool { return s.status == StatusArchived }

// CreatedAt returns the create time.
func (s *ReferenceSource) CreatedAt() time.Time { return s.createdAt }

// UpdatedAt returns the last change time.
func (s *ReferenceSource) UpdatedAt() time.Time { return s.updatedAt }

// Assets returns a copy of the asset list in upload order.
func (s *ReferenceSource) Assets() []SourceAsset {
	out := make([]SourceAsset, len(s.assets))
	copy(out, s.assets)
	return out
}

// AssetCount returns the number of assets.
func (s *ReferenceSource) AssetCount() int { return len(s.assets) }

// Asset returns one asset by ID.
func (s *ReferenceSource) Asset(id AssetID) (SourceAsset, error) {
	for _, a := range s.assets {
		if a.ID().Equals(id) {
			return a, nil
		}
	}
	return SourceAsset{}, customerrors.NotFound("reference_asset_not_found", "source asset was not found")
}

// UpdateMetadata changes the descriptive fields. Archived sources cannot be
// edited.
func (s *ReferenceSource) UpdateMetadata(
	title Title,
	sourceType SourceType,
	bibliographic Bibliographic,
	accessPolicy AccessPolicy,
	policies Policies,
	rightsHolder, licenseNote, ownerID string,
	now time.Time,
) error {
	if s.IsArchived() {
		return customerrors.Conflict("reference_source_archived", "an archived reference source cannot be edited")
	}
	if title.IsZero() {
		return customerrors.Invalid("reference_source_title_invalid", "reference source title must be set")
	}
	if !sourceType.IsValid() {
		return customerrors.Invalid("reference_source_type_invalid", "reference source type is not known")
	}
	if !accessPolicy.IsValid() {
		return customerrors.Invalid("reference_source_access_invalid", "reference source access policy is not known")
	}
	if err := s.validateChangeTime(now); err != nil {
		return err
	}
	s.title = title
	s.sourceType = sourceType
	s.bibliographic = bibliographic
	s.accessPolicy = accessPolicy
	s.policies = policies
	s.rightsHolder = strings.TrimSpace(rightsHolder)
	s.licenseNote = strings.TrimSpace(licenseNote)
	s.ownerID = strings.TrimSpace(ownerID)
	s.updatedAt = now.UTC()
	return nil
}

// Archive stops new work on the source. Archiving twice is a no-op.
func (s *ReferenceSource) Archive(now time.Time) error {
	if s.IsArchived() {
		return nil
	}
	if err := s.validateChangeTime(now); err != nil {
		return err
	}
	s.status = StatusArchived
	s.updatedAt = now.UTC()
	return nil
}

// AddAsset attaches an uploaded file to the source.
func (s *ReferenceSource) AddAsset(asset SourceAsset, now time.Time) error {
	if s.IsArchived() {
		return customerrors.Conflict("reference_source_archived", "an archived reference source cannot get new assets")
	}
	if !asset.IsActive() {
		return customerrors.Invalid("reference_asset_status_invalid", "a new source asset must be active")
	}
	for _, a := range s.assets {
		if a.ID().Equals(asset.ID()) {
			return customerrors.Conflict("reference_asset_already_exists", "this source asset id is already used")
		}
		if a.Checksum() == asset.Checksum() {
			return customerrors.Conflict("reference_asset_checksum_duplicate", "this file is already attached to the source")
		}
	}
	if err := s.validateChangeTime(now); err != nil {
		return err
	}
	s.assets = append(s.assets, asset)
	s.updatedAt = now.UTC()
	return nil
}

// SupersedeAsset replaces the active role of an asset without deleting it.
func (s *ReferenceSource) SupersedeAsset(id AssetID, now time.Time) error {
	if s.IsArchived() {
		return customerrors.Conflict("reference_source_archived", "an archived reference source cannot change assets")
	}
	for i, a := range s.assets {
		if !a.ID().Equals(id) {
			continue
		}
		if a.Status() == AssetSuperseded {
			return nil
		}
		if a.Status() != AssetActive {
			return customerrors.Conflict("reference_asset_status_invalid", "only an active source asset can be superseded")
		}
		if err := s.validateChangeTime(now); err != nil {
			return err
		}
		next := a
		next.status = AssetSuperseded
		s.assets[i] = next
		s.updatedAt = now.UTC()
		return nil
	}
	return customerrors.NotFound("reference_asset_not_found", "source asset was not found")
}

func (s *ReferenceSource) validateChangeTime(now time.Time) error {
	if now.IsZero() {
		return customerrors.Invalid("reference_source_timestamp_invalid", "reference source change time must be set")
	}
	if now.UTC().Before(s.updatedAt) {
		return customerrors.Invalid("reference_source_timestamp_invalid", "reference source change time is before the last update")
	}
	return nil
}

func validateTimes(createdAt, updatedAt time.Time) error {
	if createdAt.IsZero() {
		return customerrors.Internal("reference_source_invalid_state", "stored reference source create time must be set")
	}
	if updatedAt.IsZero() {
		return customerrors.Internal("reference_source_invalid_state", "stored reference source update time must be set")
	}
	if updatedAt.Before(createdAt) {
		return customerrors.Internal("reference_source_invalid_state", "stored reference source update time is before create time")
	}
	return nil
}
