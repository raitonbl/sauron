package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaginate(t *testing.T) {
	items := []int{0, 1, 2, 3, 4}
	tests := []struct {
		name          string
		offset, limit int
		want          []int
	}{
		{name: "all", want: []int{0, 1, 2, 3, 4}},
		{name: "a middle page", offset: 2, limit: 2, want: []int{2, 3}},
		{name: "a short last page", offset: 4, limit: 10, want: []int{4}},
		{name: "past the end", offset: 9, want: []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Paginate(items, tt.offset, tt.limit)

			// Assert
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewPage(t *testing.T) {
	tests := []struct {
		name      string
		req       PageRequest
		eventID   string
		wantItems []string
	}{
		{name: "no bounds is all", wantItems: []string{"a", "b", "c"}},
		{name: "offset and limit", req: PageRequest{Offset: 1, Limit: 1}, wantItems: []string{"b"}},
		{name: "offset past the end is empty, not nil", req: PageRequest{Offset: 9}, wantItems: []string{}},
		{name: "a negative offset starts at 0", req: PageRequest{Offset: -1, Limit: 2}, wantItems: []string{"a", "b"}},
		{name: "the event id is kept", eventID: "01J", wantItems: []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			all := []string{"a", "b", "c"}

			// Act
			page := NewPage(all, tt.req, tt.eventID)

			// Assert
			require.NotNil(t, page.Items)
			assert.Equal(t, tt.wantItems, page.Items)
			assert.Equal(t, 3, page.Total, "total counts before the page")
			assert.Equal(t, tt.eventID, page.EventID)
		})
	}
}

func TestNewPageCopiesItsItems(t *testing.T) {
	// Arrange
	all := []string{"a", "b", "c"}

	// Act
	page := NewPage(all, PageRequest{}, "")
	page.Items[0] = "changed"

	// Assert
	assert.Equal(t, "a", all[0])
}
