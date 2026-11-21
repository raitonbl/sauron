// Package golang is the kit for Go modules: it sets the go and toolchain directives
// of a go.mod. It is not named go, a keyword no package can take.
package golang

import (
	"fmt"

	"golang.org/x/mod/modfile"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
)

// The editors of a go.mod.
var (
	// Version sets the go directive.
	Version = manifest.Editor{Name: "go version", Path: "go.mod", Edit: goVersion}
	// Toolchain sets the toolchain directive.
	Toolchain = manifest.Editor{Name: "go toolchain", Path: "go.mod", Edit: goToolchain}
)

// goVersion sets the go directive of a go.mod, adding it when there is none.
func goVersion(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddGoStmt(version) })
}

// goToolchain sets the toolchain directive of a go.mod, adding it when there is none.
// The version is a toolchain name, such as go1.24.2.
func goToolchain(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddToolchainStmt(version) })
}

func editGoMod(content []byte, edit func(*modfile.File) error) ([]byte, error) {
	f, err := modfile.Parse("go.mod", content, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", manifest.ErrInvalid, err)
	}
	if err := edit(f); err != nil {
		return nil, fmt.Errorf("%w: %w", manifest.ErrInvalid, err)
	}
	out, err := f.Format()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", manifest.ErrInvalid, err)
	}
	return out, nil
}
