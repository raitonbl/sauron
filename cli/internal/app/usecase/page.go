package usecase

// Total counts the items before offset and limit.
type Page[T any] struct {
	Items   []T
	Total   int
	EventID string
}

// Limit 0 is all.
type PageRequest struct{ Offset, Limit int }

func NewPage[T any](all []T, req PageRequest, eventID string) *Page[T] {
	return &Page[T]{Items: Paginate(all, req.Offset, req.Limit), Total: len(all), EventID: eventID}
}

// Copies the page: limit 0 is all; an offset past the end is empty, never nil.
func Paginate[T any](items []T, offset, limit int) []T {
	start := min(max(offset, 0), len(items))
	end := len(items)
	if limit > 0 {
		end = min(start+limit, end)
	}
	out := make([]T, end-start)
	copy(out, items[start:end])
	return out
}
