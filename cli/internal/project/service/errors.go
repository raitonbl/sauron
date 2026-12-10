package service

import (
	"errors"

	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

// What made git fail, for the use cases, which never import the git client.
var GitCauseOf = git.CauseOf

var (
	ErrGit          = git.ErrGit
	ErrNameTaken    = errors.New("project: name taken")
	ErrNotGit       = errors.New("project: not a Git project")
	ErrFileTooLarge = errors.New("project: the file is larger than 1 MiB")
	// Add's or UpdateRef's sub-path is not a folder at the ref.
	ErrSubPathNotFound = errors.New("project: the sub-path is not a folder at the ref")
	// The file exists but cannot be opened inside the project, as a link that leads out of it.
	ErrFileUnreadable = errors.New("project: the file cannot be opened inside the project")
)
