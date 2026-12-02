package runner

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func TestGroupEventPublisher(t *testing.T) {
	want := []string{"started a", "stepless", "finished a"}
	tests := []struct {
		name  string
		group string
		act   func(l *groupEventPublisher)
		want  []string
	}{
		{
			name:  "both hooks ran",
			group: "a",
			act: func(l *groupEventPublisher) {
				l.started()
				l.finished()
				l.complete()
			},
			want: want,
		},
		{
			name:  "godog skipped both hooks",
			group: "a",
			act:   func(l *groupEventPublisher) { l.complete() },
			want:  want,
		},
		{
			name:  "only the first hook ran",
			group: "a",
			act: func(l *groupEventPublisher) {
				l.started()
				l.complete()
			},
			want: want,
		},
		{
			name:  "complete twice",
			group: "a",
			act: func(l *groupEventPublisher) {
				l.complete()
				l.complete()
			},
			want: want,
		},
		{
			name: "the ungrouped suite",
			act:  func(l *groupEventPublisher) { l.complete() },
			want: []string{"started ", "stepless", "finished "},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []string
			l := &groupEventPublisher{
				group:                   tt.group,
				finishSteplessScenarios: func() { got = append(got, "stepless") },
				publish: func(e model.Event) {
					switch e := e.(type) {
					case model.GroupStartedEvent:
						assert.False(t, e.At.IsZero(), "GroupStartedEvent.At")
						got = append(got, "started "+e.Group)
					case model.GroupFinishedEvent:
						assert.False(t, e.At.IsZero(), "GroupFinishedEvent.At")
						got = append(got, "finished "+e.Group)
					default:
						assert.Failf(t, "unexpected event", "%T", e)
					}
				},
			}

			// Act
			tt.act(l)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
