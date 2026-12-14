package source

import (
	"context"

	"github.com/seplatform/backend/internal/ports/inbound"
	"github.com/seplatform/backend/internal/ports/outbound"
	"github.com/seplatform/backend/internal/shared/customerrors"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// ListSources returns one page of sources.
type ListSources struct {
	repo outbound.ReferenceSourceRepository
}

var _ inbound.ReferenceSourceLister = (*ListSources)(nil)

// NewListSources builds the use case.
func NewListSources(repo outbound.ReferenceSourceRepository) *ListSources {
	return &ListSources{repo: repo}
}

// List applies paging defaults, loads one page and maps it to list items.
func (u *ListSources) List(ctx context.Context, in inbound.ListReferenceSourcesInput) (inbound.ReferenceSourceList, error) {
	page := in.Page
	if page < 1 {
		page = defaultPage
	}
	pageSize := in.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	sources, total, err := u.repo.List(ctx, outbound.ReferenceSourceFilter{
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return inbound.ReferenceSourceList{}, customerrors.Wrap(err, customerrors.KindInternal, "reference_source_list_failed", "reference sources could not be listed")
	}
	items := make([]inbound.ReferenceSourceListItem, 0, len(sources))
	for _, s := range sources {
		items = append(items, listItem(s))
	}
	return inbound.ReferenceSourceList{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
