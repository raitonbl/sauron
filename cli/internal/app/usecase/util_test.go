package usecase

import "errors"

var (
	errBoom  = errors.New("boom")
	errWrite = errors.New("broken pipe")
)
