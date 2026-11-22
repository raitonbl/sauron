// Package wire is the model of an operation call, its Request and Response with the
// shared Values, and the codec that maps it to extensionpb. Package extension serves it
// to plugin authors and package protocol gives the host its half of the codec; keeping
// both halves here lets each mapping be round-trip tested in one place.
package wire
