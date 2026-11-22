package extension

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

func TestValuesGet(t *testing.T) {
	tests := []struct {
		name    string
		values  *Values
		key     string
		out     any
		want    any
		wantErr error
		wantMsg string
	}{
		{name: "a value", values: NewValues(map[string]any{"tag": "1.0"}), key: "tag", out: new(string), want: "1.0"},
		{name: "a typed value", values: NewValues(map[string]any{"limit": 5 * time.Minute}), key: "limit", out: new(time.Duration), want: 5 * time.Minute},
		{name: "converted to the integer asked", values: NewValues(map[string]any{"size": int64(3)}), key: "size", out: new(int), want: 3},
		{name: "no such value", values: NewValues(nil), key: "tag", out: new(string), wantErr: plugin.ErrNoValue},
		{name: "no values at all", key: "tag", out: new(string), wantErr: plugin.ErrNoValue},
		{name: "not a pointer", values: NewValues(map[string]any{"tag": "1.0"}), key: "tag", out: "", wantMsg: "is not a pointer"},
		{name: "a value that does not convert", values: NewValues(map[string]any{"tag": "x"}), key: "tag", out: new(int64), wantMsg: `value "tag"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			v := tt.values

			// Act
			err := v.Get(tt.key, tt.out)

			// Assert
			switch {
			case tt.wantErr != nil:
				require.ErrorIs(t, err, tt.wantErr)
			case tt.wantMsg != "":
				require.ErrorContains(t, err, tt.wantMsg)
			default:
				require.NoError(t, err)
				switch out := tt.out.(type) {
				case *string:
					assert.Equal(t, tt.want, *out)
				case *time.Duration:
					assert.Equal(t, tt.want, *out)
				case *int:
					assert.Equal(t, tt.want, *out)
				}
			}
		})
	}
}

func TestValuesChanges(t *testing.T) {
	// Arrange
	v := NewValues(map[string]any{"tag": "1.0"})

	// Act
	require.NoError(t, v.Set("digest", "sha256:1"))
	require.NoError(t, v.Unset("tag"))
	require.NoError(t, v.Set("limit", time.Minute))

	// Assert
	assert.Equal(t, []Change{
		{Key: "digest", Value: "sha256:1", Action: ActionSet},
		{Key: "tag", Action: ActionUnset},
		{Key: "limit", Value: time.Minute, Action: ActionSet},
	}, v.Changes())
	snapshot, err := v.Snapshot()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"digest": "sha256:1", "limit": time.Minute}, snapshot)
}

func TestValuesSetRejections(t *testing.T) {
	tests := []struct {
		name    string
		values  *Values
		key     string
		value   any
		wantErr error
		wantMsg string
	}{
		{name: "no values: no step runs", key: "tag", value: "1.0", wantErr: plugin.ErrStateSealed},
		{name: "a key that is not a name", values: NewValues(nil), key: "my-tag", value: "1.0", wantErr: plugin.ErrKey},
		{name: "no placeholder's value", values: NewValues(nil), key: "ch", value: make(chan int), wantMsg: `value "ch"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			v := tt.values

			// Act
			err := v.Set(tt.key, tt.value)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.ErrorContains(t, err, tt.wantMsg)
			}
			assert.Empty(t, v.Changes())
		})
	}
}

func TestValuesNil(t *testing.T) {
	// Arrange
	var v *Values

	// Act
	err := v.Unset("tag")
	snapshot, snapErr := v.Snapshot()

	// Assert
	require.ErrorIs(t, err, plugin.ErrStateSealed)
	require.NoError(t, snapErr)
	assert.Empty(t, snapshot)
}
