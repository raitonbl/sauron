package service

import (
	"iter"
	"maps"
	"slices"
	"time"
)

// RunState is a run as its events told it. The zero value is a run that has not started.
// Apply is not safe for concurrent use: its owner serialises it.
type RunState struct {
	ID, Name, Path string
	// State is "" until RunStartedEvent.
	State                                State
	Err                                  error
	StartDate, DrainDate, CompletionDate time.Time
	Count                                ScenarioCount
	// Features are in the order written.
	Features []*FeatureState
	// Groups are by name, the ungrouped rest ("") last.
	Groups []*GroupState

	scenarios  []*ScenarioState
	byLocation map[string]*ScenarioState
	byID       map[string]*ScenarioState
	features   map[string]*FeatureState
	groups     map[string]*GroupState
}

type GroupState struct {
	// Name is "" for the ungrouped rest.
	Name                      string
	StartDate, CompletionDate time.Time
}

type FeatureState struct {
	PlannedFeature
	State State
	// StartDate is its first scenario's.
	StartDate time.Time
	// CompletionDate is its last scenario's, set while none of its scenarios waits or runs.
	CompletionDate time.Time
	Count          ScenarioCount
	Scenarios      []*ScenarioState
}

type ScenarioState struct {
	PlannedScenario
	State  State
	Reason OutcomeReason
	// Err is an error no step holds (setup, cleanup, no steps); nil when FailedStep's says it all.
	Err error
	// FailedStep is the index of the first FAILED, ERRORED or CANCELLED step, -1 when none.
	FailedStep                             int
	WaitingDate, StartDate, CompletionDate time.Time
	Duration                               time.Duration
	TraceID                                string
	Activity                               EngineActivity
	Steps                                  []StepState
}

type StepState struct {
	Index         int
	Line          int64
	Keyword, Text string
	// State is "" until it started.
	State     State
	StartDate time.Time
	Duration  time.Duration
	SpanID    string
	Err       error
}

// RunChange names what an event changed. Its pointers are into the state and are valid until
// the next Apply.
type RunChange struct {
	// Execution is the execution's state, dates or error.
	Execution bool
	// Counts are the execution's and a feature's scenario counts.
	Counts bool
	// Scenarios is every scenario on RunStartedEvent, else the one the event is about.
	Scenarios []*ScenarioState
	// ScenarioState says those scenarios' state changed (waiting, started, finished).
	ScenarioState bool
	// Step is the step that started or finished.
	Step     *StepState
	Activity bool
	// Group is the group that started or finished.
	Group *GroupState
	// Feature is the feature a feature event is about: the event changed nothing in it.
	Feature *FeatureState
}

func (s *RunState) Apply(e Event) RunChange {
	if started, ok := e.(RunStartedEvent); ok {
		return s.start(started)
	}
	if s.State == "" {
		return RunChange{}
	}
	switch e := e.(type) {
	case ScenarioStartedEvent:
		return s.scenarioStarted(e)
	case StepStartedEvent:
		return s.stepStarted(e)
	case StepFinishedEvent:
		return s.stepFinished(e)
	case ScenarioEngineActivityChangedEvent:
		return s.activityChanged(e)
	case ScenarioFinishedEvent:
		return s.scenarioFinished(e)
	case RunDrainingEvent:
		return s.draining(e)
	case RunCancellingEvent:
		return s.cancelling()
	case RunFinishedEvent:
		return s.runFinished(e)
	case GroupStartedEvent:
		return s.groupStarted(e)
	case GroupFinishedEvent:
		return s.groupFinished(e)
	case FeatureStartedEvent:
		return RunChange{Feature: s.features[e.FeatureID]}
	case FeatureFinishedEvent:
		return RunChange{Feature: s.features[e.FeatureID]}
	}
	return RunChange{}
}

// Feature is nil when unknown.
func (s *RunState) Feature(id string) *FeatureState {
	return s.features[id]
}

// Scenario is nil when unknown.
func (s *RunState) Scenario(id string) *ScenarioState {
	return s.byID[id]
}

// Scenarios are in the order written.
func (s *RunState) Scenarios() iter.Seq[*ScenarioState] {
	return func(yield func(*ScenarioState) bool) {
		for _, sc := range s.scenarios {
			if !yield(sc) {
				return
			}
		}
	}
}

func (s *RunState) Draining() bool {
	return !s.DrainDate.IsZero()
}

func (s *RunState) start(e RunStartedEvent) RunChange {
	if s.State != "" {
		return RunChange{}
	}
	s.ID, s.Name, s.Path = e.RunID, e.Name, e.Path
	s.State = StateRunning
	s.StartDate = e.At
	s.features = make(map[string]*FeatureState, len(e.Features))
	s.byLocation = make(map[string]*ScenarioState, len(e.Scenarios))
	s.byID = make(map[string]*ScenarioState, len(e.Scenarios))
	for _, f := range e.Features {
		fs := &FeatureState{PlannedFeature: f, State: StateWaiting}
		s.Features = append(s.Features, fs)
		s.features[f.ID] = fs
	}
	for _, p := range e.Scenarios {
		sc := &ScenarioState{PlannedScenario: p, FailedStep: -1, WaitingDate: e.At, Steps: plannedSteps(p)}
		if f := s.features[p.FeatureID]; f != nil {
			f.Scenarios = append(f.Scenarios, sc)
		}
		s.scenarios = append(s.scenarios, sc)
		s.byLocation[p.Scenario.Location()] = sc
		if p.Scenario.Pickle != nil {
			s.byID[p.Scenario.Id] = sc
		}
		s.move(sc, StateWaiting)
	}
	s.planGroups(e.Scenarios)
	return RunChange{Execution: true, Counts: true, ScenarioState: true, Scenarios: s.scenarios}
}

func (s *RunState) planGroups(planned []PlannedScenario) {
	s.groups = make(map[string]*GroupState)
	for _, p := range planned {
		if s.groups[p.Group] == nil {
			s.groups[p.Group] = &GroupState{Name: p.Group}
		}
	}
	names := slices.Sorted(maps.Keys(s.groups))
	// "" sorts first: the ungrouped rest goes last.
	if len(names) > 0 && names[0] == "" {
		names = append(names[1:], "")
	}
	for _, name := range names {
		s.Groups = append(s.Groups, s.groups[name])
	}
}

func plannedSteps(p PlannedScenario) []StepState {
	if p.Scenario.Pickle == nil || len(p.Scenario.Steps) == 0 {
		return nil
	}
	steps := make([]StepState, len(p.Scenario.Steps))
	for i, step := range p.Scenario.Steps {
		steps[i] = StepState{Index: i, Text: step.Text}
		if i < len(p.Lines) {
			steps[i].Line = p.Lines[i]
		}
		if i < len(p.Keywords) {
			steps[i].Keyword = p.Keywords[i]
		}
	}
	return steps
}

func (s *RunState) scenarioStarted(e ScenarioStartedEvent) RunChange {
	sc := s.scenarioAt(e.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.StartDate = e.At
	sc.TraceID = e.TraceID
	if f := s.features[sc.FeatureID]; f != nil && f.StartDate.IsZero() {
		f.StartDate = e.At
	}
	s.move(sc, StateRunning)
	return RunChange{Counts: true, ScenarioState: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) activityChanged(e ScenarioEngineActivityChangedEvent) RunChange {
	sc := s.scenarioAt(e.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.Activity = e.Activity
	return RunChange{Activity: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) draining(e RunDrainingEvent) RunChange {
	if s.finished() || !s.DrainDate.IsZero() {
		return RunChange{}
	}
	s.DrainDate = e.At
	return RunChange{Execution: true}
}

func (s *RunState) cancelling() RunChange {
	if s.State != StateRunning {
		return RunChange{}
	}
	s.State = StateCancelling
	return RunChange{Execution: true}
}

func (s *RunState) stepStarted(e StepStartedEvent) RunChange {
	sc, step := s.stepAt(e.Scenario, e.Index)
	// godog still starts the steps it then skips.
	if step == nil || sc.stoppedAtStep() {
		return RunChange{}
	}
	step.State = StateRunning
	step.StartDate = e.At
	step.SpanID = e.SpanID
	return RunChange{Scenarios: []*ScenarioState{sc}, Step: step}
}

func (s *RunState) stepFinished(e StepFinishedEvent) RunChange {
	sc, step := s.stepAt(e.Scenario, e.Index)
	if step == nil {
		return RunChange{}
	}
	step.State = State(e.Status)
	step.Err = e.Err
	switch {
	case step.State == StateSkipped:
		step.StartDate, step.Duration, step.SpanID = time.Time{}, 0, ""
	case !step.StartDate.IsZero():
		step.Duration = e.At.Sub(step.StartDate)
	}
	if sc.FailedStep < 0 && failedState(step.State) {
		sc.FailedStep = step.Index
	}
	return RunChange{Scenarios: []*ScenarioState{sc}, Step: step}
}

func (s *RunState) scenarioFinished(e ScenarioFinishedEvent) RunChange {
	sc := s.scenarioAt(e.Result.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.Reason = e.Result.Reason
	sc.CompletionDate = e.At
	sc.Duration = e.Result.Duration
	to := State(e.Result.Outcome)
	sc.Err = nil
	if failedState(to) && e.Result.Err != nil &&
		(sc.FailedStep < 0 || !sameText(sc.Steps[sc.FailedStep].Err, e.Result.Err)) {
		sc.Err = e.Result.Err
	}
	s.move(sc, to)
	return RunChange{Counts: true, ScenarioState: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) runFinished(e RunFinishedEvent) RunChange {
	if s.finished() {
		return RunChange{}
	}
	s.CompletionDate = e.At
	s.Err = e.Err
	switch {
	case s.State == StateCancelling:
		s.State = StateCancelled
	case e.Err != nil:
		s.State = StateErrored
	case s.Count.Passed == s.Count.Total():
		s.State = StatePassed
	default:
		s.State = StateFailed
	}
	return RunChange{Execution: true}
}

func (s *RunState) groupStarted(e GroupStartedEvent) RunChange {
	g := s.groups[e.Group]
	if g == nil {
		return RunChange{}
	}
	g.StartDate = e.At
	return RunChange{Group: g}
}

func (s *RunState) groupFinished(e GroupFinishedEvent) RunChange {
	g := s.groups[e.Group]
	if g == nil {
		return RunChange{}
	}
	g.CompletionDate = e.At
	return RunChange{Group: g}
}

func (s *RunState) finished() bool {
	return s.State != StateRunning && s.State != StateCancelling
}

// scenarioAt finds the plan's scenario by location: godog's pickle ids are not the plan's.
func (s *RunState) scenarioAt(sc Scenario) *ScenarioState {
	return s.byLocation[sc.Location()]
}

func (s *RunState) stepAt(sc Scenario, index int) (*ScenarioState, *StepState) {
	state := s.scenarioAt(sc)
	if state == nil || index < 0 || index >= len(state.Steps) {
		return nil, nil
	}
	return state, &state.Steps[index]
}

// move puts the scenario in to, moving the execution's and its feature's counts, and works out
// its feature's state.
func (s *RunState) move(sc *ScenarioState, to State) {
	from := sc.State
	sc.State = to
	s.Count.move(from, to)
	f := s.features[sc.FeatureID]
	if f == nil {
		return
	}
	f.Count.move(from, to)
	f.State = featureState(f.Count)
	f.CompletionDate = time.Time{}
	if f.Count.Waiting == 0 && f.Count.Running == 0 {
		f.CompletionDate = sc.CompletionDate
	}
}

func featureState(c ScenarioCount) State {
	switch {
	case c.Running > 0:
		return StateRunning
	case c.Waiting == c.Total():
		return StateWaiting
	case c.Waiting > 0:
		return StateRunning
	case c.Failed > 0:
		return StateFailed
	case c.Errored > 0:
		return StateErrored
	case c.Cancelled > 0:
		return StateCancelled
	case c.Skipped > 0:
		return StateSkipped
	default:
		return StatePassed
	}
}

func failedState(s State) bool {
	return s == StateFailed || s == StateErrored || s == StateCancelled
}

func sameText(a, b error) bool {
	return a != nil && b != nil && a.Error() == b.Error()
}

// stoppedAtStep says whether a step of it finished other than PASSED, SKIPPED included.
func (s *ScenarioState) stoppedAtStep() bool {
	for _, step := range s.Steps {
		if step.State != "" && step.State != StateRunning && step.State != StatePassed {
			return true
		}
	}
	return false
}

func (s *ScenarioState) Tags() []string {
	if s.Scenario.Pickle == nil || len(s.Scenario.Tags) == 0 {
		return nil
	}
	tags := make([]string, 0, len(s.Scenario.Tags))
	for _, t := range s.Scenario.Tags {
		tags = append(tags, t.Name)
	}
	return tags
}

// CurrentStep is the RUNNING step's index, -1 when none.
func (s *ScenarioState) CurrentStep() int {
	for i, step := range s.Steps {
		if step.State == StateRunning {
			return i
		}
	}
	return -1
}

func (s *ScenarioState) FinishedStepCount() int {
	n := 0
	for _, step := range s.Steps {
		if step.State != "" && step.State != StateRunning {
			n++
		}
	}
	return n
}

// SetupFailed says whether it failed or errored and no step ran.
func (s *ScenarioState) SetupFailed() bool {
	if !s.failedOrErrored() {
		return false
	}
	for _, step := range s.Steps {
		if step.State != "" && step.State != StateSkipped {
			return false
		}
	}
	return true
}

// CleanupFailed says whether it failed or errored and its last step PASSED.
func (s *ScenarioState) CleanupFailed() bool {
	return s.failedOrErrored() && len(s.Steps) > 0 && s.Steps[len(s.Steps)-1].State == StatePassed
}

func (s *ScenarioState) failedOrErrored() bool {
	return s.State == StateFailed || s.State == StateErrored
}
