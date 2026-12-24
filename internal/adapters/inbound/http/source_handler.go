package http

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
	"github.com/seplatform/backend/internal/shared/response"
)

// uploadFieldName is the multipart field that carries the source file.
const uploadFieldName = "file"

// maxUploadKeyExt caps the extension copied into a storage key.
const maxUploadKeyExt = 10

// SourceDependencies holds the reference source use cases and the file storage
// the upload route needs.
type SourceDependencies struct {
	Register       inbound.ReferenceSourceRegister
	Update         inbound.ReferenceSourceUpdater
	Archive        inbound.ReferenceSourceArchiver
	Get            inbound.ReferenceSourceGetter
	List           inbound.ReferenceSourceLister
	AddAsset       inbound.SourceAssetAdder
	SupersedeAsset inbound.SourceAssetSuperseder
	Files          outbound.FileStorage
	IDs            outbound.IDGenerator
}

// SourceHandler translates HTTP requests for reference sources into calls to
// the source use cases. It stores uploaded bytes through the FileStorage port
// before it records the asset metadata. It holds no business logic.
type SourceHandler struct {
	register       inbound.ReferenceSourceRegister
	update         inbound.ReferenceSourceUpdater
	archive        inbound.ReferenceSourceArchiver
	get            inbound.ReferenceSourceGetter
	list           inbound.ReferenceSourceLister
	addAsset       inbound.SourceAssetAdder
	supersedeAsset inbound.SourceAssetSuperseder
	files          outbound.FileStorage
	ids            outbound.IDGenerator
}

// NewSourceHandler builds the handler and refuses a missing dependency.
func NewSourceHandler(deps SourceDependencies) (*SourceHandler, error) {
	missing := ""
	switch {
	case deps.Register == nil:
		missing = "Register"
	case deps.Update == nil:
		missing = "Update"
	case deps.Archive == nil:
		missing = "Archive"
	case deps.Get == nil:
		missing = "Get"
	case deps.List == nil:
		missing = "List"
	case deps.AddAsset == nil:
		missing = "AddAsset"
	case deps.SupersedeAsset == nil:
		missing = "SupersedeAsset"
	case deps.Files == nil:
		missing = "FileStorage"
	case deps.IDs == nil:
		missing = "IDGenerator"
	}
	if missing != "" {
		return nil, fmt.Errorf("http: source handler is missing %s", missing)
	}

	return &SourceHandler{
		register:       deps.Register,
		update:         deps.Update,
		archive:        deps.Archive,
		get:            deps.Get,
		list:           deps.List,
		addAsset:       deps.AddAsset,
		supersedeAsset: deps.SupersedeAsset,
		files:          deps.Files,
		ids:            deps.IDs,
	}, nil
}

type sourceFieldsRequest struct {
	Title      string `json:"title"`
	SourceType string `json:"sourceType"`

	Authors         string `json:"authors"`
	Edition         string `json:"edition"`
	PublicationYear int    `json:"publicationYear"`
	Publisher       string `json:"publisher"`
	URL             string `json:"url"`
	VersionLabel    string `json:"versionLabel"`
	ISBN            string `json:"isbn"`
	Language        string `json:"language"`

	AccessPolicy string `json:"accessPolicy"`

	AllowProcessing     bool `json:"allowProcessing"`
	AllowQuotation      bool `json:"allowQuotation"`
	AllowRedistribution bool `json:"allowRedistribution"`
	MaxExcerptChars     int  `json:"maxExcerptChars"`

	RightsHolder string `json:"rightsHolder"`
	LicenseNote  string `json:"licenseNote"`
}

type sourceAssetResponse struct {
	ID               string    `json:"id"`
	StorageKey       string    `json:"storageKey"`
	OriginalFilename string    `json:"originalFilename"`
	ContentType      string    `json:"contentType"`
	SizeBytes        int64     `json:"sizeBytes"`
	Checksum         string    `json:"checksum"`
	Status           string    `json:"status"`
	UploadedAt       time.Time `json:"uploadedAt"`
}

type sourceResponse struct {
	ID string `json:"id"`

	Title      string `json:"title"`
	SourceType string `json:"sourceType"`

	Authors         string `json:"authors"`
	Edition         string `json:"edition"`
	PublicationYear int    `json:"publicationYear"`
	Publisher       string `json:"publisher"`
	URL             string `json:"url"`
	VersionLabel    string `json:"versionLabel"`
	ISBN            string `json:"isbn"`
	Language        string `json:"language"`

	AccessPolicy string `json:"accessPolicy"`

	AllowProcessing     bool `json:"allowProcessing"`
	AllowQuotation      bool `json:"allowQuotation"`
	AllowRedistribution bool `json:"allowRedistribution"`
	MaxExcerptChars     int  `json:"maxExcerptChars"`

	RightsHolder string `json:"rightsHolder"`
	LicenseNote  string `json:"licenseNote"`
	OwnerID      string `json:"ownerId"`
	Status       string `json:"status"`

	Assets []sourceAssetResponse `json:"assets"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type sourceListItemResponse struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	SourceType   string    `json:"sourceType"`
	AccessPolicy string    `json:"accessPolicy"`
	Status       string    `json:"status"`
	AssetCount   int       `json:"assetCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type sourceListResponse struct {
	Items    []sourceListItemResponse `json:"items"`
	Total    int                      `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"pageSize"`
}

func newSourceResponse(view inbound.ReferenceSourceView) sourceResponse {
	assets := make([]sourceAssetResponse, 0, len(view.Assets))
	for _, a := range view.Assets {
		assets = append(assets, sourceAssetResponse{
			ID:               a.ID,
			StorageKey:       a.StorageKey,
			OriginalFilename: a.OriginalFilename,
			ContentType:      a.ContentType,
			SizeBytes:        a.SizeBytes,
			Checksum:         a.Checksum,
			Status:           a.Status,
			UploadedAt:       a.UploadedAt.UTC(),
		})
	}
	return sourceResponse{
		ID:                  view.ID,
		Title:               view.Title,
		SourceType:          view.SourceType,
		Authors:             view.Authors,
		Edition:             view.Edition,
		PublicationYear:     view.PublicationYear,
		Publisher:           view.Publisher,
		URL:                 view.URL,
		VersionLabel:        view.VersionLabel,
		ISBN:                view.ISBN,
		Language:            view.Language,
		AccessPolicy:        view.AccessPolicy,
		AllowProcessing:     view.AllowProcessing,
		AllowQuotation:      view.AllowQuotation,
		AllowRedistribution: view.AllowRedistribution,
		MaxExcerptChars:     view.MaxExcerptChars,
		RightsHolder:        view.RightsHolder,
		LicenseNote:         view.LicenseNote,
		OwnerID:             view.OwnerID,
		Status:              view.Status,
		Assets:              assets,
		CreatedAt:           view.CreatedAt.UTC(),
		UpdatedAt:           view.UpdatedAt.UTC(),
	}
}

func newSourceListResponse(list inbound.ReferenceSourceList) sourceListResponse {
	items := make([]sourceListItemResponse, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, sourceListItemResponse{
			ID:           item.ID,
			Title:        item.Title,
			SourceType:   item.SourceType,
			AccessPolicy: item.AccessPolicy,
			Status:       item.Status,
			AssetCount:   item.AssetCount,
			CreatedAt:    item.CreatedAt.UTC(),
			UpdatedAt:    item.UpdatedAt.UTC(),
		})
	}
	return sourceListResponse{
		Items:    items,
		Total:    list.Total,
		Page:     list.Page,
		PageSize: list.PageSize,
	}
}

func (h *SourceHandler) sourceID(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "sourceID", "source_id_invalid", "source id is required")
}

func (h *SourceHandler) assetID(c fiber.Ctx) (string, error) {
	return requirePathParam(c, "assetID", "asset_id_invalid", "asset id is required")
}

// Register handles POST /me/sources. The owner comes from the verified
// identity, never from the request body.
func (h *SourceHandler) Register(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	var req sourceFieldsRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}

	view, err := h.register.Register(c.Context(), inbound.RegisterReferenceSourceInput{
		Title:               req.Title,
		SourceType:          req.SourceType,
		Authors:             req.Authors,
		Edition:             req.Edition,
		PublicationYear:     req.PublicationYear,
		Publisher:           req.Publisher,
		URL:                 req.URL,
		VersionLabel:        req.VersionLabel,
		ISBN:                req.ISBN,
		Language:            req.Language,
		AccessPolicy:        req.AccessPolicy,
		AllowProcessing:     req.AllowProcessing,
		AllowQuotation:      req.AllowQuotation,
		AllowRedistribution: req.AllowRedistribution,
		MaxExcerptChars:     req.MaxExcerptChars,
		RightsHolder:        req.RightsHolder,
		LicenseNote:         req.LicenseNote,
		OwnerID:             actor.UserID,
	})
	if err != nil {
		return err
	}
	return response.Created(c, newSourceResponse(view))
}

// Update handles PATCH /me/sources/:sourceID.
func (h *SourceHandler) Update(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := h.sourceID(c)
	if err != nil {
		return err
	}
	var req sourceFieldsRequest
	if err := decodeJSON(c, &req); err != nil {
		return err
	}

	view, err := h.update.Update(c.Context(), inbound.UpdateReferenceSourceInput{
		Actor:               actor,
		SourceID:            sourceID,
		Title:               req.Title,
		SourceType:          req.SourceType,
		Authors:             req.Authors,
		Edition:             req.Edition,
		PublicationYear:     req.PublicationYear,
		Publisher:           req.Publisher,
		URL:                 req.URL,
		VersionLabel:        req.VersionLabel,
		ISBN:                req.ISBN,
		Language:            req.Language,
		AccessPolicy:        req.AccessPolicy,
		AllowProcessing:     req.AllowProcessing,
		AllowQuotation:      req.AllowQuotation,
		AllowRedistribution: req.AllowRedistribution,
		MaxExcerptChars:     req.MaxExcerptChars,
		RightsHolder:        req.RightsHolder,
		LicenseNote:         req.LicenseNote,
		OwnerID:             actor.UserID,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newSourceResponse(view))
}

// Archive handles POST /me/sources/:sourceID/archive.
func (h *SourceHandler) Archive(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := h.sourceID(c)
	if err != nil {
		return err
	}

	view, err := h.archive.Archive(c.Context(), inbound.ArchiveReferenceSourceInput{Actor: actor, SourceID: sourceID})
	if err != nil {
		return err
	}
	return response.OK(c, newSourceResponse(view))
}

// Get handles GET /me/sources/:sourceID.
func (h *SourceHandler) Get(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := h.sourceID(c)
	if err != nil {
		return err
	}

	view, err := h.get.Get(c.Context(), inbound.GetReferenceSourceInput{Actor: actor, SourceID: sourceID})
	if err != nil {
		return err
	}
	return response.OK(c, newSourceResponse(view))
}

// List handles GET /me/sources. The page holds only the caller's sources.
func (h *SourceHandler) List(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	page, err := queryInt(c, "page")
	if err != nil {
		return err
	}
	pageSize, err := queryInt(c, "pageSize")
	if err != nil {
		return err
	}

	list, err := h.list.List(c.Context(), inbound.ListReferenceSourcesInput{Actor: actor, Page: page, PageSize: pageSize})
	if err != nil {
		return err
	}
	return response.OK(c, newSourceListResponse(list))
}

// AddAsset handles POST /me/sources/:sourceID/assets. The bytes are stored by
// the file storage adapter first; the asset metadata is recorded only when the
// write succeeded.
func (h *SourceHandler) AddAsset(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := h.sourceID(c)
	if err != nil {
		return err
	}

	header, err := c.FormFile(uploadFieldName)
	if err != nil {
		return customerrors.Invalid("source_file_required", "send the file in the multipart field \"file\"")
	}
	contentType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	file, err := header.Open()
	if err != nil {
		return customerrors.Invalid("source_file_invalid", "the uploaded file could not be read")
	}
	defer func() { _ = file.Close() }()

	rawID, err := h.ids.NewID(c.Context())
	if err != nil {
		return customerrors.Wrap(err, customerrors.KindInternal, "source_asset_key_failed", "a storage key could not be made")
	}
	stored, err := h.files.Put(c.Context(), newUploadKey(sourceID, rawID, header.Filename), file, contentType)
	if err != nil {
		return customerrors.Wrap(err, customerrors.KindUnavailable, "source_file_store_failed", "the uploaded file could not be stored")
	}

	view, err := h.addAsset.AddAsset(c.Context(), inbound.AddSourceAssetInput{
		Actor:            actor,
		SourceID:         sourceID,
		StorageKey:       stored.Key,
		OriginalFilename: header.Filename,
		ContentType:      contentType,
		SizeBytes:        stored.SizeBytes,
		Checksum:         stored.Checksum,
	})
	if err != nil {
		// The metadata write failed, so the stored bytes have no owner.
		_ = h.files.Delete(c.Context(), stored.Key)
		return err
	}
	return response.Created(c, newSourceResponse(view))
}

// SupersedeAsset handles POST /me/sources/:sourceID/assets/:assetID/supersede.
func (h *SourceHandler) SupersedeAsset(c fiber.Ctx) error {
	actor, err := callerIdentity(c)
	if err != nil {
		return err
	}
	sourceID, err := h.sourceID(c)
	if err != nil {
		return err
	}
	assetID, err := h.assetID(c)
	if err != nil {
		return err
	}

	view, err := h.supersedeAsset.SupersedeAsset(c.Context(), inbound.SupersedeSourceAssetInput{
		Actor:    actor,
		SourceID: sourceID,
		AssetID:  assetID,
	})
	if err != nil {
		return err
	}
	return response.OK(c, newSourceResponse(view))
}

// newUploadKey builds a storage key under one source. The key keeps a short,
// safe extension so operators can recognize the file.
func newUploadKey(sourceID, rawID, filename string) string {
	key := path.Join("sources", sourceID, rawID)
	ext := filepath.Ext(filename)
	if ext == "" || len(ext) > maxUploadKeyExt {
		return key
	}
	ext = strings.ToLower(ext)
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return key
		}
	}
	return key + ext
}
