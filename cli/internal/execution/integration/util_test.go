package integration

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

var errBoom = errors.New("boom")

var (
	gitCI    = config.Configuration{Repository: config.Repository{Kind: config.KindGitLab}, Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"}
	githubCI = config.Configuration{Repository: config.Repository{Kind: config.KindGitHub}, Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"}
	argo     = config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}}, EngineName: "argo"}
	replicas = map[string]config.Type{"replicas": {Type: config.TypeInteger, Maximum: new(5.0)}}
)

var (
	typeOfRepository          = reflect.TypeFor[service.Repository]()
	typeOfEngine              = reflect.TypeFor[service.Engine]()
	typeOfGitEngine           = reflect.TypeFor[service.GitEngine]()
	typeOfMergeRequestStarter = reflect.TypeFor[service.MergeRequestStarter]()
	typeOfDownloader          = reflect.TypeFor[service.Downloader]()
	typeOfChecksum            = reflect.TypeFor[service.Checksums]()
	typeOfArchive             = reflect.TypeFor[service.Archives]()
	typeOfArtifacts           = reflect.TypeFor[service.Artifacts]()
	typeOfPackages            = reflect.TypeFor[service.Packages]()
	typeOfFiles               = reflect.TypeFor[service.Files]()
	typeOfImages              = reflect.TypeFor[service.Images]()
	typeOfRuns                = reflect.TypeFor[service.Commands]()
	typeOfContainers          = reflect.TypeFor[service.Containers]()
)

func typesOf(t *testing.T, cfg config.Configuration) runtime.ParameterTypes {
	t.Helper()
	types, err := newParameterTypes(cfg)
	require.NoError(t, err)
	return types
}

func declared(t *testing.T, types runtime.ParameterTypes, plugin string, bind func(ScenarioScope) runtime.Invoker, texts ...string) []SentenceDefinition {
	t.Helper()
	out := make([]SentenceDefinition, len(texts))
	for i, text := range texts {
		d, err := runtime.Declare(expression.MustParse(text), types)
		require.NoError(t, err)
		out[i] = SentenceDefinition{Keyword: "Then", Text: text, Source: plugin, Declaration: d, Bind: bind}
	}
	return out
}

func sourceOf(t *testing.T, definitions []SentenceDefinition, err error) *MockBasedSentenceSource {
	t.Helper()
	s := &MockBasedSentenceSource{}
	s.On("Definitions", mock.Anything, mock.Anything).Return(definitions, err).Once()
	t.Cleanup(func() { s.AssertExpectations(t) })
	return s
}

func loaded(t *testing.T, cfg config.Configuration, sources ...sentenceSource) *sentenceCatalog {
	t.Helper()
	c := &sentenceCatalog{cfg: cfg}
	require.NoError(t, c.load(t.Context(), cfg, typesOf(t, cfg), sources))
	return c
}

type mergeRequestCI struct {
	service.GitEngine
	service.MergeRequestStarter
}

func driverOf(repository service.Repository, engine service.Engine, cleaner Cleaner) builtin.Driver {
	g, git := engine.(service.GitEngine)
	m, mergeRequest := engine.(service.MergeRequestStarter)
	switch {
	case git && mergeRequest:
		return struct {
			service.Repository
			service.GitEngine
			service.MergeRequestStarter
			Cleaner
			service.ArtifactSource
		}{repository, g, m, cleaner, &servicemock.MockBasedArtifactSource{}}
	case git:
		return struct {
			service.Repository
			service.GitEngine
			Cleaner
			service.ArtifactSource
		}{repository, g, cleaner, &servicemock.MockBasedArtifactSource{}}
	default:
		return struct {
			service.Repository
			service.Engine
			Cleaner
			service.ArtifactSource
		}{repository, engine, cleaner, &servicemock.MockBasedArtifactSource{}}
	}
}

func idleCleaner() *MockBasedCleaner {
	c := &MockBasedCleaner{}
	c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Maybe()
	return c
}

// A MergeRequestStarter's driver is also a GitEngine, as GitLab's CI is.
func scopeOf(engine reflect.Type) (ScenarioScope, map[reflect.Type]*mock.Mock) {
	repository := &servicemock.MockBasedRepository{}
	expectEvery(&repository.Mock, typeOfRepository)
	tools := &builtinmock.MockBasedToolkit{}
	expectEvery(&tools.MockBasedDownloader.Mock, typeOfDownloader)
	expectEvery(&tools.MockBasedChecksums.Mock, typeOfChecksum)
	expectEvery(&tools.MockBasedArchives.Mock, typeOfArchive)
	expectEvery(&tools.MockBasedArtifacts.Mock, typeOfArtifacts)
	expectEvery(&tools.MockBasedPackages.Mock, typeOfPackages)
	expectEvery(&tools.MockBasedFiles.Mock, typeOfFiles)
	expectEvery(&tools.MockBasedImages.Mock, typeOfImages)
	expectEvery(&tools.MockBasedCommands.Mock, typeOfRuns)
	expectEvery(&tools.MockBasedContainers.Mock, typeOfContainers)
	mocks := map[reflect.Type]*mock.Mock{
		typeOfRepository: &repository.Mock,
		typeOfDownloader: &tools.MockBasedDownloader.Mock,
		typeOfChecksum:   &tools.MockBasedChecksums.Mock,
		typeOfArchive:    &tools.MockBasedArchives.Mock,
		typeOfArtifacts:  &tools.MockBasedArtifacts.Mock,
		typeOfPackages:   &tools.MockBasedPackages.Mock,
		typeOfFiles:      &tools.MockBasedFiles.Mock,
		typeOfImages:     &tools.MockBasedImages.Mock,
		typeOfRuns:       &tools.MockBasedCommands.Mock,
		typeOfContainers: &tools.MockBasedContainers.Mock,
	}
	switch engine {
	case typeOfEngine:
		e := &servicemock.MockBasedEngine{}
		expectEvery(&e.Mock, typeOfEngine)
		mocks[typeOfEngine] = &e.Mock
		return ScenarioScope{Driver: driverOf(repository, e, idleCleaner()), Tools: tools}, mocks
	case typeOfGitEngine, typeOfMergeRequestStarter:
		e := &servicemock.MockBasedGitEngine{}
		expectEvery(&e.Mock, typeOfGitEngine)
		mocks[typeOfEngine], mocks[typeOfGitEngine] = &e.Mock, &e.Mock
		if engine == typeOfGitEngine {
			return ScenarioScope{Driver: driverOf(repository, e, idleCleaner()), Tools: tools}, mocks
		}
		m := &servicemock.MockBasedMergeRequestStarter{}
		expectEvery(&m.Mock, typeOfMergeRequestStarter)
		mocks[typeOfMergeRequestStarter] = &m.Mock
		return ScenarioScope{Driver: driverOf(repository, mergeRequestCI{e, m}, idleCleaner()), Tools: tools}, mocks
	default:
		panic(fmt.Sprintf("scopeOf: no test driver for %v", engine))
	}
}

func newStepRegistry() *MockBasedStepRegistry {
	r := &MockBasedStepRegistry{}
	r.On("Step", mock.Anything, mock.Anything)
	return r
}

// The step functions r was given, by the pattern of their matcher.
func stepsOf(r *MockBasedStepRegistry) map[string]any {
	steps := make(map[string]any, len(r.Calls))
	for _, call := range r.Calls {
		steps[call.Arguments.Get(0).(*regexp.Regexp).String()] = call.Arguments.Get(1) //nolint:forcetypeassert // the catalog passes compiled matchers
	}
	return steps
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
