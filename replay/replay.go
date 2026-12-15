package replay

import (
	"fmt"
	"os"
	"runtime/debug"
	"sort"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

// ActionFunc applies one traced action to the implementation state. picks
// holds the state's nondet picks as decoded by the itf package (Quint
// Some/None variants kept as-is). It returns the new state, or an error
// if the action cannot be applied.
type ActionFunc[S any] func(S, map[string]itf.Value) (S, error)

// Config describes how to replay a trace against an implementation of
// state type S.
type Config[S any] struct {
	// Init constructs the initial implementation state. It is called
	// once, before the trace's first state is compared.
	Init func() S
	// Actions maps each trace action name (from mbt::actionTaken) to the
	// function applying it. The initial state's action (usually "init")
	// is never looked up.
	Actions map[string]ActionFunc[S]
	// Observe renders the implementation state as model variables for
	// comparison with the trace.
	Observe func(S) (map[string]itf.Value, error)
	// Vars, when non-empty, restricts comparison to these variables.
	// When empty, the variables returned by Observe are compared.
	Vars []string
}

// Kind classifies a Divergence.
type Kind string

const (
	// KindMismatch means the observed state differs from the model.
	KindMismatch Kind = "mismatch"
	// KindActionError means an action function returned an error.
	KindActionError Kind = "action-error"
	// KindObserveError means Observe returned an error.
	KindObserveError Kind = "observe-error"
	// KindPanic means an action or Observe panicked.
	KindPanic Kind = "panic"
)

// VarDiff is one differing variable at a diverging step.
type VarDiff struct {
	Var      string
	Expected string // model value from the trace, or "<missing>"
	Actual   string // observed value, or "<missing>"
}

// Divergence describes the first step where replay diverged from the
// trace.
type Divergence struct {
	// Step is the zero-based position of the diverging state in the
	// trace (its index in Trace.States).
	Step int
	// Action is the action taken at that step ("init" for step 0).
	Action string
	// Kind classifies the divergence.
	Kind Kind
	// Diffs lists the differing variables, sorted by name. Empty unless
	// Kind is KindMismatch.
	Diffs []VarDiff
	// Err is the error or panic value that caused the divergence, when
	// the kind is not KindMismatch.
	Err error
	// Stack is the goroutine stack for panics.
	Stack string
	// Trace lists every state of the trace up to and including the
	// diverging step, one line per state.
	Trace []string
}

// Result is the outcome of a Run.
type Result struct {
	// OK reports whether the whole trace replayed without divergence.
	OK bool
	// Steps counts the states successfully compared (including the
	// initial state) before any divergence.
	Steps int
	// Divergence is set when replay stopped at a diverging step.
	Divergence *Divergence
	// ConfigError is set when the configuration or trace is unusable;
	// nothing was run in that case.
	ConfigError error
}

func (r Result) String() string {
	if r.ConfigError != nil {
		return "configuration error: " + r.ConfigError.Error()
	}
	if r.Divergence != nil {
		return r.Divergence.String()
	}
	return fmt.Sprintf("OK: %d steps matched", r.Steps)
}

// Run replays tr against the implementation described by cfg. See the
// package documentation for the semantics.
func Run[S any](tr *itf.Trace, cfg Config[S]) Result {
	if cfgErr := validateTrace(tr); cfgErr != nil {
		return Result{ConfigError: cfgErr}
	}
	if cfg.Init == nil {
		return Result{ConfigError: fmt.Errorf("replay: Config.Init is nil")}
	}
	if cfg.Observe == nil {
		return Result{ConfigError: fmt.Errorf("replay: Config.Observe is nil")}
	}
	if cfgErr := validateActions(tr, cfg); cfgErr != nil {
		return Result{ConfigError: cfgErr}
	}

	var state S
	panicked, panicVal, stack := guard(func() {
		state = cfg.Init()
	})
	if panicked {
		return Result{Divergence: newDivergence(tr, 0, "init", KindPanic, nil, fmt.Errorf("init panicked: %v", panicVal), stack)}
	}

	steps := 0
	for i, want := range tr.States {
		action := want.Action
		if i == 0 {
			action = "init"
		}
		if i > 0 {
			var err error
			panicked, panicVal, stack := guard2(func() (S, error) {
				return cfg.Actions[want.Action](state, want.Picks)
			}, &state, &err)
			if panicked {
				return Result{Steps: steps, Divergence: newDivergence(tr, i, want.Action, KindPanic, nil, fmt.Errorf("action %q panicked: %v", want.Action, panicVal), stack)}
			}
			if err != nil {
				return Result{Steps: steps, Divergence: newDivergence(tr, i, want.Action, KindActionError, nil, fmt.Errorf("action %q failed: %w", want.Action, err), "")}
			}
		}
		observed, err := observe(cfg, state)
		if err.panicked {
			return Result{Steps: steps, Divergence: newDivergence(tr, i, action, KindPanic, nil, fmt.Errorf("observe panicked: %v", err.val), err.stack)}
		}
		if err.err != nil {
			return Result{Steps: steps, Divergence: newDivergence(tr, i, action, KindObserveError, nil, fmt.Errorf("observe failed: %w", err.err), "")}
		}
		diffs := compare(tr, want, observed, cfg.Vars)
		if len(diffs) > 0 {
			return Result{Steps: steps, Divergence: newDivergence(tr, i, action, KindMismatch, diffs, nil, "")}
		}
		steps++
	}
	return Result{OK: true, Steps: steps}
}

// RunBytes parses data as an ITF trace and replays it. A parse failure is
// reported as a ConfigError.
func RunBytes[S any](data []byte, cfg Config[S]) Result {
	tr, err := itf.ParseBytes(data)
	if err != nil {
		return Result{ConfigError: err}
	}
	return Run(tr, cfg)
}

// RunFile reads path, parses it as an ITF trace, and replays it. A read
// or parse failure is reported as a ConfigError.
func RunFile[S any](path string, cfg Config[S]) Result {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{ConfigError: err}
	}
	return RunBytes(data, cfg)
}

func validateTrace(tr *itf.Trace) error {
	if tr == nil {
		return fmt.Errorf("replay: trace is nil")
	}
	if len(tr.States) == 0 {
		return fmt.Errorf("replay: trace has no states")
	}
	if !tr.HasMBT() {
		return fmt.Errorf("replay: trace carries no --mbt metadata (mbt::actionTaken); regenerate with `quint run --mbt`")
	}
	return nil
}

func validateActions[S any](tr *itf.Trace, cfg Config[S]) error {
	for name, fn := range cfg.Actions {
		if fn == nil {
			return fmt.Errorf("replay: Config.Actions[%q] is nil", name)
		}
	}
	for i, st := range tr.States {
		if i == 0 {
			continue
		}
		if _, ok := cfg.Actions[st.Action]; !ok {
			return fmt.Errorf("replay: no action mapped for %q (first needed at step %d)", st.Action, i)
		}
	}
	return nil
}

// compare returns the sorted variable diffs between the model state want
// and the observed implementation state.
func compare(tr *itf.Trace, want itf.State, observed map[string]itf.Value, cfgVars []string) []VarDiff {
	vars := cfgVars
	if len(vars) == 0 {
		set := map[string]bool{}
		for name := range observed {
			set[name] = true
		}
		for _, name := range tr.Vars {
			set[name] = true
		}
		vars = make([]string, 0, len(set))
		for name := range set {
			vars = append(vars, name)
		}
		sort.Strings(vars)
	}
	var diffs []VarDiff
	for _, name := range vars {
		expVal, hasExp := want.Values[name]
		actVal, hasAct := observed[name]
		switch {
		case hasExp && hasAct:
			if !itf.Equal(expVal, actVal) {
				diffs = append(diffs, VarDiff{Var: name, Expected: expVal.String(), Actual: actVal.String()})
			}
		case hasExp:
			diffs = append(diffs, VarDiff{Var: name, Expected: expVal.String(), Actual: "<missing>"})
		case hasAct:
			diffs = append(diffs, VarDiff{Var: name, Expected: "<missing>", Actual: actVal.String()})
		}
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].Var < diffs[j].Var })
	return diffs
}

type observeOutcome struct {
	panicked bool
	val      any
	stack    string
	err      error
}

func observe[S any](cfg Config[S], state S) (map[string]itf.Value, observeOutcome) {
	var (
		obs map[string]itf.Value
		err error
	)
	panicked, val, stack := guard(func() {
		obs, err = cfg.Observe(state)
	})
	if panicked {
		return nil, observeOutcome{panicked: true, val: val, stack: stack}
	}
	if err != nil {
		return nil, observeOutcome{err: err}
	}
	return obs, observeOutcome{}
}

// guard runs fn, recovering any panic. It mirrors explore.guard.
func guard(fn func()) (panicked bool, val any, stack string) {
	stack = ""
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			val = r
			stack = string(debug.Stack())
		}
	}()
	fn()
	return false, nil, ""
}

func guard2[S any](fn func() (S, error), out *S, err *error) (panicked bool, val any, stack string) {
	stack = ""
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			val = r
			stack = string(debug.Stack())
		}
	}()
	*out, *err = fn()
	return false, nil, ""
}

func newDivergence(tr *itf.Trace, step int, action string, kind Kind, diffs []VarDiff, err error, stack string) *Divergence {
	d := &Divergence{Step: step, Action: action, Kind: kind, Diffs: diffs, Err: err, Stack: stack}
	for i := 0; i <= step && i < len(tr.States); i++ {
		st := tr.States[i]
		name := st.Action
		if i == 0 {
			if name == "" {
				name = "init"
			}
		}
		d.Trace = append(d.Trace, fmt.Sprintf("step %d: %s", i, name))
	}
	return d
}
