package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const reasonSubPath = "a relative path inside the repository, / separated, with no . or .. segment"

func TestHasUserinfo(t *testing.T) {
	tests := []struct {
		uri  string
		want bool
	}{
		{uri: "https://u:t@h/x", want: true},
		{uri: "HTTPS://u@h", want: true},
		{uri: "HtTp://u@h", want: true},
		{uri: "https://%zz@h/x", want: true},
		{uri: "https://h/p@x"},
		{uri: "https://h?q=@x"},
		{uri: "https://h#@x"},
		{uri: "ssh://git@h/x"},
		{uri: "git@h:x"},
		{uri: "https://h"},
	}
	for _, tt := range tests {
		t.Run(tt.uri, func(t *testing.T) {
			// Act
			got := HasUserinfo(tt.uri)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// A hidden name and a bare .feature are project files today.
func TestIsProjectFile(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "a.feature", want: true},
		{name: "index.yaml", want: true},
		{name: "values.json", want: true},
		{name: ".hidden.feature", want: true},
		{name: ".feature", want: true},
		{name: "../a.feature"},
		{name: "d/a.feature"},
		{name: `a\b.feature`},
		{name: "."},
		{name: ".."},
		{name: "a.txt"},
		{name: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := IsProjectFile(tt.name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestURIProblems(t *testing.T) {
	tests := []struct {
		name string
		uri  string
		want []string
	}{
		{name: "none for an empty URI", uri: ""},
		{name: "none for an ssh URI", uri: "git@git.example:acme/ci.git"},
		{name: "past its length", uri: "https://x/" + strings.Repeat("u", 2039), want: []string{"more than 2048 characters"}},
		{name: "a control character", uri: "https://x/\n", want: []string{"holds whitespace or a control character"}},
		{name: "read as an option", uri: "-u https://x", want: []string{"holds whitespace or a control character", "must not start with -"}},
		{name: "credentials", uri: "https://user:token@git.example/ci.git", want: []string{"credentials go in git's credential helper, not in the URI"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := URIProblems(tt.uri)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRefProblems(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want []string
	}{
		{name: "none for an empty ref", ref: ""},
		{name: "none for a tag", ref: "v1.2"},
		{name: "past its length", ref: strings.Repeat("r", 256), want: []string{"more than 255 characters"}},
		{name: "whitespace", ref: "a b", want: []string{"holds whitespace or a control character"}},
		{name: "read as an option", ref: "-r", want: []string{"must not start with -"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := RefProblems(tt.ref)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSubPathProblems(t *testing.T) {
	tests := []struct {
		name    string
		subPath string
		want    []string
	}{
		{name: "none for the root", subPath: ""},
		{name: "none for a nested folder", subPath: "features/smoke"},
		{name: "a backslash", subPath: `a\b`, want: []string{reasonSubPath}},
		{name: "an absolute path", subPath: "/abs", want: []string{reasonSubPath}},
		{name: "an empty segment", subPath: "a//b", want: []string{reasonSubPath}},
		{name: "a . segment", subPath: ".", want: []string{reasonSubPath}},
		{name: "a .. segment", subPath: "../x", want: []string{reasonSubPath}},
		{name: "invalid UTF-8", subPath: "a\xffb", want: []string{reasonSubPath}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := SubPathProblems(tt.subPath)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
