package service

import "io"

type discardLogs struct{}

func (discardLogs) Open(Scenario) (io.WriteCloser, error) {
	return nopCloser{io.Discard}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
