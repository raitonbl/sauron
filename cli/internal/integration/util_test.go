package integration

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	builtinmock "github.com/delfimarime/sauron/cli/internal/integration/builtin/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

var errBoom = errors.New("boom")

var (
	gitCI    = config.Configuration{Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"}
	argo     = config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}}, EngineName: "argo"}
	replicas = map[string]config.Type{"replicas": {Type: config.TypeInteger, Maximum: new(5.0)}}
)

var (
	typeOfRepository = reflect.TypeFor[service.Repository]()
	typeOfEngine     = reflect.TypeFor[service.Engine]()
	typeOfGitEngine  = reflect.TypeFor[service.GitEngine]()
	typeOfDownloader = reflect.TypeFor[service.Downloader]()
	typeOfChecksum   = reflect.TypeFor[service.Checksum]()
	typeOfArchive    = reflect.TypeFor[service.Archive]()
	typeOfArtifacts  = reflect.TypeFor[service.Artifacts]()
	typeOfPackages   = reflect.TypeFor[service.Packages]()
	typeOfFiles      = reflect.TypeFor[service.Files]()
	typeOfImages     = reflect.TypeFor[service.Images]()
	typeOfRuns       = reflect.TypeFor[service.Commands]()
	typeOfContainers = reflect.TypeFor[service.Containers]()
)

func typesOf(t *testing.T, cfg config.Configuration) runtime.Types {
	t.Helper()
	types, err := newTypes(cfg)
	require.NoError(t, err)
	return types
}

func declared(t *testing.T, types runtime.Types, plugin string, bind func(Scope) runtime.Invoker, texts ...string) []Definition {
	t.Helper()
	out := make([]Definition, len(texts))
	for i, text := range texts {
		d, err := runtime.Declare(expression.MustParse(text), types)
		require.NoError(t, err)
		out[i] = Definition{Keyword: "Then", Text: text, Source: plugin, Declaration: d, Bind: bind}
	}
	return out
}

func sourceOf(t *testing.T, definitions []Definition, err error) *MockBasedSource {
	t.Helper()
	s := &MockBasedSource{}
	s.On("Definitions", mock.Anything, mock.Anything).Return(definitions, err).Once()
	t.Cleanup(func() { s.AssertExpectations(t) })
	return s
}

func loaded(t *testing.T, cfg config.Configuration, sources ...Source) *catalog {
	t.Helper()
	c := &catalog{}
	require.NoError(t, c.load(t.Context(), cfg, typesOf(t, cfg), sources))
	return c
}

// driverOf is a test driver of repository, engine and cleaner, a GitEngine when engine is one.
func driverOf(repository service.Repository, engine service.Engine, cleaner Cleaner) builtin.Driver {
	if g, ok := engine.(service.GitEngine); ok {
		return struct {
			service.Repository
			service.GitEngine
			Cleaner
			service.ArtifactSource
		}{repository, g, cleaner, &servicemock.MockBasedArtifactSource{}}
	}
	return struct {
		service.Repository
		service.Engine
		Cleaner
		service.ArtifactSource
	}{repository, engine, cleaner, &servicemock.MockBasedArtifactSource{}}
}

func idleCleaner() *MockBasedCleaner {
	c := &MockBasedCleaner{}
	c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Maybe()
	return c
}

// scopeOf returns a scope whose driver (a GitEngine when git) and tools answer every
// method, and the mock that answers each contract's methods.
func scopeOf(git bool) (Scope, map[reflect.Type]*mock.Mock) {
	repository := &servicemock.MockBasedRepository{}
	expectEvery(&repository.Mock, typeOfRepository)
	tools := &builtinmock.MockBasedToolkit{}
	expectEvery(&tools.MockBasedDownloader.Mock, typeOfDownloader)
	expectEvery(&tools.MockBasedChecksum.Mock, typeOfChecksum)
	expectEvery(&tools.MockBasedArchive.Mock, typeOfArchive)
	expectEvery(&tools.MockBasedArtifacts.Mock, typeOfArtifacts)
	expectEvery(&tools.MockBasedPackages.Mock, typeOfPackages)
	expectEvery(&tools.MockBasedFiles.Mock, typeOfFiles)
	expectEvery(&tools.MockBasedImages.Mock, typeOfImages)
	expectEvery(&tools.MockBasedCommands.Mock, typeOfRuns)
	expectEvery(&tools.MockBasedContainers.Mock, typeOfContainers)
	mocks := map[reflect.Type]*mock.Mock{
		typeOfRepository: &repository.Mock,
		typeOfDownloader: &tools.MockBasedDownloader.Mock,
		typeOfChecksum:   &tools.MockBasedChecksum.Mock,
		typeOfArchive:    &tools.MockBasedArchive.Mock,
		typeOfArtifacts:  &tools.MockBasedArtifacts.Mock,
		typeOfPackages:   &tools.MockBasedPackages.Mock,
		typeOfFiles:      &tools.MockBasedFiles.Mock,
		typeOfImages:     &tools.MockBasedImages.Mock,
		typeOfRuns:       &tools.MockBasedCommands.Mock,
		typeOfContainers: &tools.MockBasedContainers.Mock,
	}
	if !git {
		e := &servicemock.MockBasedEngine{}
		expectEvery(&e.Mock, typeOfEngine)
		mocks[typeOfEngine] = &e.Mock
		return Scope{Driver: driverOf(repository, e, idleCleaner()), Tools: tools}, mocks
	}
	e := &servicemock.MockBasedGitEngine{}
	expectEvery(&e.Mock, typeOfGitEngine)
	mocks[typeOfEngine], mocks[typeOfGitEngine] = &e.Mock, &e.Mock
	return Scope{Driver: driverOf(repository, e, idleCleaner()), Tools: tools}, mocks
}

type recorder map[string]any

func (r recorder) Step(expr, stepFunc any) {
	r[expr.(*regexp.Regexp).String()] = stepFunc //nolint:forcetypeassert // the catalog passes compiled matchers
}

func expectEvery(m *mock.Mock, api reflect.Type) {
	for method := range api.Methods() {
		args := make([]any, method.Type.NumIn())
		for i := range args {
			args[i] = mock.Anything
		}
		call := m.On(method.Name, args...)
		if method.Type.NumOut() == 2 {
			call.Return(nil, nil)
		} else {
			call.Return(nil)
		}
	}
}

func godogTable(rows [][]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		cells := make([]*messages.PickleTableCell, len(r))
		for i, c := range r {
			cells[i] = &messages.PickleTableCell{Value: c}
		}
		t.Rows = append(t.Rows, &messages.PickleTableRow{Cells: cells})
	}
	return t
}

// callStep calls step as godog does, with t's context first, and returns what it returns.
func callStep(t *testing.T, step any, args ...any) (context.Context, error) {
	t.Helper()
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for _, a := range args {
		in = append(in, reflect.ValueOf(a))
	}
	out := reflect.ValueOf(step).Call(in)
	ctx, _ := out[0].Interface().(context.Context)
	err, _ := out[1].Interface().(error)
	return ctx, err
}
