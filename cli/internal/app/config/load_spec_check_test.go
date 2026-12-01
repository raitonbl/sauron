package config

import (
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckSpec(t *testing.T) {
	tests := []struct {
		name    string
		spec    map[string]any
		wantMsg string
	}{
		{name: "nothing"},
		{
			name: "every value in its field's type",
			spec: map[string]any{
				"execution": map[string]any{"scenario_timeout": "30m", "post_execution_cleanup": map[string]any{"enabled": false}},
				"archive":   map[string]any{"max_entries": 2},
				"types":     map[string]any{"x": map[string]any{"type": "string", "enum": []any{"a"}, "minLength": 1}},
			},
		},
		{name: "a whole number written as a float", spec: map[string]any{"archive": map[string]any{"max_entries": 2.0}}},
		{name: "a plugin's settings of any type", spec: map[string]any{"plugins": map[string]any{"p": map[string]any{"file": "f", "settings": map[string]any{"n": 1, "l": []any{"a"}}}}}},
		{name: "a type without a definition", spec: map[string]any{"types": map[string]any{"x": nil}}, wantMsg: `type "x" has no definition`},
		{name: "a key with no value", spec: map[string]any{"archive": map[string]any{"max_entries": nil}}, wantMsg: "archive.max_entries has no value"},
		{name: "a scalar for a list", spec: map[string]any{"types": map[string]any{"x": map[string]any{"type": "string", "enum": "a"}}}, wantMsg: "'types[x].enum' source data must be an array or slice, got string"},
		{name: "text for a number", spec: map[string]any{"archive": map[string]any{"max_entries": "2"}}, wantMsg: "'archive.max_entries' expected type 'int', got unconvertible type 'string'"},
		{name: "a number for text", spec: map[string]any{"repository": map[string]any{"url": 7}}, wantMsg: "'repository.url' expected type 'string', got unconvertible type 'int'"},
		{name: "a fraction for an integer", spec: map[string]any{"archive": map[string]any{"max_entries": 2.5}}, wantMsg: "'archive.max_entries' 2.5 is not an integer"},
		{name: "a number for a duration", spec: map[string]any{"execution": map[string]any{"scenario_timeout": 30}}, wantMsg: "'execution.scenario_timeout' expected a duration written as text, such as 30m, got 30"},
		{name: "a size written as text", spec: map[string]any{"archive": map[string]any{"max_extracted_size": "2GiB"}}},
		{name: "a number for a size", spec: map[string]any{"http": map[string]any{"download": map[string]any{"max_size": 1024}}}, wantMsg: "'http.download.max_size' expected a size written as text, such as 1GiB, got 1024"},
		{name: "a server named with lower case, digits and _", spec: map[string]any{"http": map[string]any{"servers": map[string]any{"nexus_local2": map[string]any{"url": "https://nexus.local"}}}}},
		{name: "a server named by its host", spec: map[string]any{"http": map[string]any{"servers": map[string]any{"nexus.local": map[string]any{"url": "https://nexus.local"}}}}, wantMsg: `http.servers "nexus.local": a server's name holds only lower case letters, digits and _, starting with a letter, such as nexus_local`},
		{name: "a server named with a dash", spec: map[string]any{"http": map[string]any{"servers": map[string]any{"my-nexus": map[string]any{"url": "https://nexus.local"}}}}, wantMsg: `such as my_nexus`},
		{name: "a server named in upper case", spec: map[string]any{"http": map[string]any{"servers": map[string]any{"Nexus": map[string]any{"url": "https://nexus.local"}}}}, wantMsg: `such as nexus`},
		{name: "a server named from a digit", spec: map[string]any{"http": map[string]any{"servers": map[string]any{"1nexus": map[string]any{"url": "https://nexus.local"}}}}, wantMsg: `such as server_1nexus`},
		{name: "a scalar for no_proxy", spec: map[string]any{"http": map[string]any{"proxy": map[string]any{"no_proxy": "a"}}}, wantMsg: "'http.proxy.no_proxy' source data must be an array or slice, got string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := checkSpec(tt.spec)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestCheckNoNullValues(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		wantMsg string
	}{
		{name: "a scalar", value: "a"},
		{name: "a mapping of values", value: map[string]any{"a": map[string]any{"b": 1}}},
		{name: "a nil in a list is not a key", value: map[string]any{"a": []any{nil}}},
		{name: "a key with no value, by its path", value: map[string]any{"a": map[string]any{"b": nil}}, wantMsg: "a.b has no value"},
		{name: "the first key in order has no value", value: map[string]any{"b": nil, "a": nil}, wantMsg: "a has no value"},
		{
			name:  "a plugin's settings may hold any value",
			value: map[string]any{"plugins": map[string]any{"p": map[string]any{"settings": map[string]any{"a": nil}}}},
		},
		{
			name:    "a plugin's file may not",
			value:   map[string]any{"plugins": map[string]any{"p": map[string]any{"file": nil}}},
			wantMsg: "plugins.p.file has no value",
		},
		{name: "settings elsewhere are not a plugin's", value: map[string]any{"x": map[string]any{"settings": map[string]any{"a": nil}}}, wantMsg: "x.settings.a has no value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := checkNoNullValues(nil, tt.value)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestCheckNoNullValuesOnADeepDocument(t *testing.T) {
	// Arrange
	const depth = 5000
	var doc any
	for range depth {
		doc = map[string]any{"k": doc}
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	// Act
	err := checkNoNullValues(nil, doc)

	// Assert
	runtime.ReadMemStats(&after)
	require.Error(t, err)
	assert.Len(t, err.Error(), len("k")*depth+len(".")*(depth-1)+len(" has no value"))
	assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(20<<20), "a path cloned at each level takes about 200 MB")
}

func TestDurationText(t *testing.T) {
	tests := []struct {
		name    string
		to      reflect.Type
		data    any
		want    any
		wantMsg string
	}{
		{name: "text is a duration", to: reflect.TypeFor[time.Duration](), data: "30m", want: 30 * time.Minute},
		{name: "a number is not", to: reflect.TypeFor[time.Duration](), data: 30, wantMsg: "expected a duration written as text, such as 30m, got 30"},
		{name: "a boolean is not", to: reflect.TypeFor[time.Duration](), data: true, wantMsg: "got true"},
		{name: "text that is not a duration", to: reflect.TypeFor[time.Duration](), data: "soon", wantMsg: "duration: time: invalid duration"},
		{name: "another type is left alone", to: reflect.TypeFor[int](), data: 30, want: 30},
		{name: "another integer type is left alone", to: reflect.TypeFor[int64](), data: 30, want: 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := durationText(reflect.TypeOf(tt.data), tt.to, tt.data)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSizeText(t *testing.T) {
	tests := []struct {
		name    string
		to      reflect.Type
		data    any
		want    any
		wantMsg string
	}{
		{name: "text is a size", to: reflect.TypeFor[Size](), data: "1KiB", want: Size(1024)},
		{name: "a number is not", to: reflect.TypeFor[Size](), data: 1024, wantMsg: "expected a size written as text, such as 1GiB, got 1024"},
		{name: "text that is not a size", to: reflect.TypeFor[Size](), data: "big", wantMsg: `"big" is not a size`},
		{name: "another type is left alone", to: reflect.TypeFor[int64](), data: 30, want: 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := sizeText(reflect.TypeOf(tt.data), tt.to, tt.data)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWholeNumbers(t *testing.T) {
	tests := []struct {
		name    string
		to      reflect.Type
		data    any
		wantMsg string
	}{
		{name: "an integer for an int", to: reflect.TypeFor[int](), data: 2},
		{name: "a whole float for an int", to: reflect.TypeFor[int](), data: 2.0},
		{name: "a fraction for an int", to: reflect.TypeFor[int](), data: 2.5, wantMsg: "2.5 is not an integer"},
		{name: "a fraction for a uint8", to: reflect.TypeFor[uint8](), data: 0.5, wantMsg: "0.5 is not an integer"},
		{name: "a fraction for an int64", to: reflect.TypeFor[int64](), data: 1.5, wantMsg: "1.5 is not an integer"},
		{name: "a fraction for a pointer to an int", to: reflect.TypeFor[*int](), data: 2.5, wantMsg: "2.5 is not an integer"},
		{name: "a fraction for a float", to: reflect.TypeFor[float64](), data: 2.5},
		{name: "a fraction for a pointer to a float", to: reflect.TypeFor[*float64](), data: 2.5},
		{name: "text for an int is left to decoding", to: reflect.TypeFor[int](), data: "2.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := wholeNumbers(reflect.TypeOf(tt.data), tt.to, tt.data)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.data, got)
		})
	}
}
