package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

func TestRetryAnExecutionOnTheServer(t *testing.T) {
	tests := []struct {
		name       string
		oldState   string
		args       []string
		wantCreate string
		want       []string
		wantKind   Kind
		wantErr    string
	}{
		{
			name: "it runs the scope the project still has, with the values it was given, under a free name", oldState: "FAILED",
			wantCreate: `POST /api/v1/execution {"name":"nightly-retry-2","project":"cli","scenario":["release.feature"],"parameters":{"version":"1"},"maximumConcurrency":3}`,
			want: []string{
				"1 scenario no longer exists and was dropped: gone.feature, \"Gone\".\n",
				"release-check: same scope and parameters as nightly, 1 scenario in 1 group\n",
				"✓ PASSED    1 passed in 1m30s\n",
			},
		},
		{
			name: "-l status=failed keeps the scenarios that failed or errored, and --set wins", oldState: "FAILED",
			args:       []string{"-l", "status=failed", "--set", "version=2", "--name", "again", "--max-concurrency", "1"},
			wantCreate: `POST /api/v1/execution {"name":"again","project":"cli","scenario":["release.feature:Tag starts the release"],"parameters":{"version":"2"},"maximumConcurrency":1}`,
			want:       []string{"release-check: 1 scenario in 1 group\n"},
		},
		{name: "a running execution is refused", oldState: "RUNNING", wantKind: KindFailed, wantErr: `execution "nightly" is RUNNING: only a finished execution is retried`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_HOME", t.TempDir())
			api := newRunAPI(t, "COMPLETE", "PASSED")
			api.oldState = tt.oldState
			args := append([]string{"execution", "nightly", "--server", api.url}, tt.args...)

			// Act
			c := newRetryCmd(build, newOptions(nil))
			c.SilenceUsage = true
			r := executeWithErrOut(t, c, args...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, r.err, tt.wantErr)
				assert.Equal(t, tt.wantKind, KindOf(r.err))
				assert.Empty(t, api.sent("POST /api/v1/execution"))
				return
			}
			assertRunEnded(t, r, tt.wantKind, tt.want)
			assert.Equal(t, []string{tt.wantCreate}, api.sent("POST /api/v1/execution"))
		})
	}
}

func TestKeptEntries(t *testing.T) {
	// Arrange
	candidates := []candidate{{path: "a.feature", name: "One"}, {path: "sub/b.feature", name: "Two"}}

	// Act
	kept, dropped := keptEntries([]string{"a.feature", "a.feature:One", "a.feature:Gone", "sub/b.feature:Two", "c.feature"}, candidates)

	// Assert
	assert.Equal(t, []string{"a.feature", "a.feature:One", "sub/b.feature:Two"}, kept)
	assert.Equal(t, []string{"a.feature:Gone", "c.feature"}, dropped)
}

func TestDroppedLine(t *testing.T) {
	assert.Equal(t, `1 scenario no longer exists and was dropped: a.feature, "Gone".`, droppedLine([]string{"a.feature:Gone"}))
	assert.Equal(t, `2 scenarios no longer exist and were dropped: a.feature, "X"; b.feature, "Y".`, droppedLine([]string{"a.feature:X", "b.feature:Y"}))
	assert.Equal(t, `2 entries no longer exist and were dropped: a.feature, "X"; c.feature.`, droppedLine([]string{"a.feature:X", "c.feature"}))
}

func TestGivenValues(t *testing.T) {
	// Arrange
	source := client.Execution{
		Parameters:       map[string]string{"version": "1", "env": "prod", "region": "eu"},
		PresetParameters: map[string]map[string]string{"prod": {"env": "prod"}, "eu": {"region": "us"}},
	}

	// Act
	got := givenValues(source)

	// Assert
	// env is what prod gives too, so it was given; region differs from eu's, so a preset gave it.
	assert.Equal(t, map[string]string{"version": "1", "env": "prod"}, got)
}

func TestRetryName(t *testing.T) {
	assert.Equal(t, "nightly-retry-1", retryName("nightly", []string{"nightly"}))
	assert.Equal(t, "nightly-retry-3", retryName("nightly", []string{"nightly", "nightly-retry-1", "nightly-retry-2"}))
}
