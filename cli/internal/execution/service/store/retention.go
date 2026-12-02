package store

import (
	"cmp"
	"slices"
	"time"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// The ids of the finished executions to remove: per project, each beyond its cache.NumberOfRecords newest (by
// completion, then id) or finished more than cache.MaximumDuration before now. Unfinished ones never count.
func Expired(executions []model.ExecutionSnapshot, cache config.ExecutionCache, now time.Time) []string {
	finished := slices.DeleteFunc(slices.Clone(executions), func(e model.ExecutionSnapshot) bool { return !e.State.Finished() })
	slices.SortFunc(finished, func(a, b model.ExecutionSnapshot) int {
		return cmp.Or(cmp.Compare(a.Project, b.Project), b.CompletionDate.Compare(a.CompletionDate), cmp.Compare(a.ID, b.ID))
	})
	oldest := now.Add(-cache.MaximumDuration)
	var expired []string
	kept := map[string]int{}
	for _, e := range finished {
		if kept[e.Project] >= cache.NumberOfRecords || e.CompletionDate.Before(oldest) {
			expired = append(expired, e.ID)
			continue
		}
		kept[e.Project]++
	}
	return expired
}
