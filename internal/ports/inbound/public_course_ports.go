package inbound

import "context"

// This file holds the public catalog ports. Public callers never pass a
// status filter. Draft visibility is a property of the outbound read port,
// not a parameter of these use cases.

// PublicCourseLister returns one page of published courses.
type PublicCourseLister interface {
	List(ctx context.Context, in ListPublicCoursesInput) (PublicCourseList, error)
}

// PublicCourseGetter returns one published course with its chapters.
type PublicCourseGetter interface {
	Get(ctx context.Context, in GetPublicCourseInput) (PublicCourseDetailView, error)
}
