package ecosystem

import (
	"fmt"

	"golang.org/x/mod/modfile"
)

// The editors of a go.mod.
var (
	// GoVersion sets the go directive.
	GoVersion = Editor{Name: "go version", Path: "go.mod", Edit: goVersion}
	// GoToolchain sets the toolchain directive.
	GoToolchain = Editor{Name: "go toolchain", Path: "go.mod", Edit: goToolchain}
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
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := edit(f); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out, err := f.Format()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return out, nil
}
