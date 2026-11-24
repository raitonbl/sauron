package lifecycle

import (
	"fmt"

	"golang.org/x/mod/modfile"
)

var (
	goVersionEditor   = manifestEditor{Name: "go version", Path: "go.mod", Edit: goVersion}
	goToolchainEditor = manifestEditor{Name: "go toolchain", Path: "go.mod", Edit: goToolchain}
)

// goVersion adds the directive when there is none.
func goVersion(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddGoStmt(version) })
}

// goToolchain adds the directive when there is none; version is a toolchain name, such as go1.24.2.
func goToolchain(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddToolchainStmt(version) })
}

func editGoMod(content []byte, edit func(*modfile.File) error) ([]byte, error) {
	f, err := modfile.Parse("go.mod", content, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidManifest, err)
	}
	if err := edit(f); err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidManifest, err)
	}
	out, err := f.Format()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInvalidManifest, err)
	}
	return out, nil
}
