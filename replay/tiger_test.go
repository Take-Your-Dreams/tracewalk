package replay

// Tiger assertions for #907 (see tiger.md). These are white-box tests:
// they call the unexported helpers (compare, newDivergence) directly and
// pass hand-corrupted Result/Divergence values to invariant checkers, as
// the tiger spec instructs. Config and input errors stay errors; only
// the documented postconditions are asserted here. Bank-fixture Run
// outcomes are covered by tiger_bank_test.go (package replay_test),
// which can see the bank helpers in replay_test.go.

import (
	"errors"
	"math/big"
	"os"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

// tigerMustNotPanic fails the test if fn panics; used to state the
// positive half of an assertion.
func tigerMustNotPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: invariant check panicked: %v", what, r)
		}
	}()
	fn()
}

// tigerMustPanic fails the test unless fn panics.
func tigerMustPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: corrupted value passed the invariant check", what)
		}
	}()
	fn()
}

// tigerCheckResult restates the Run postcondition from replay.go Run:
// on a ConfigError nothing ran. Otherwise OK implies no divergence and
// Steps == len(tr.States); a divergence implies Divergence.Step ==
// Steps (states successfully compared before it) and
// 0 <= Step < len(tr.States).
func tigerCheckResult(tr *itf.Trace, res Result) {
	if tr == nil || len(tr.States) == 0 {
		panic("tiger: checker needs a nonempty trace")
	}
	if res.ConfigError != nil {
		if res.OK || res.Divergence != nil || res.Steps != 0 {
			panic("tiger: config-error result ran something")
		}
		return
	}
	if res.OK {
		if res.Divergence != nil {
			panic("tiger: OK result carries a divergence")
		}
		if res.Steps != len(tr.States) {
			panic("tiger: OK Steps != len(States)")
		}
		return
	}
	if res.Divergence == nil {
		panic("tiger: non-OK result without divergence or config error")
	}
	if res.Divergence.Step != res.Steps {
		panic("tiger: Divergence.Step != Steps")
	}
	if res.Divergence.Step < 0 || res.Divergence.Step >= len(tr.States) {
		panic("tiger: Divergence.Step out of range")
	}
}

// tigerCheckDivergence restates the newDivergence contract: the step is
// inside the trace, the trace prefix has exactly step+1 lines, a
// mismatch carries at least one diff, and every other kind carries the
// error that caused it.
func tigerCheckDivergence(tr *itf.Trace, d *Divergence) {
	if d == nil {
		panic("tiger: nil divergence")
	}
	if d.Step < 0 || d.Step >= len(tr.States) {
		panic("tiger: step outside [0, len(States))")
	}
	if len(d.Trace) != d.Step+1 {
		panic("tiger: len(Trace) != step+1")
	}
	switch d.Kind {
	case KindMismatch:
		if len(d.Diffs) == 0 {
			panic("tiger: mismatch divergence without diffs")
		}
	case KindActionError, KindObserveError, KindPanic:
		if d.Err == nil {
			panic("tiger: failure divergence without an error")
		}
	default:
		panic("tiger: unknown divergence kind")
	}
}

// tigerCheckDiffs restates the compare contract: diffs are strictly
// sorted by Var (hence no duplicate Var) and every diff's two sides
// render differently. A "<missing>" placeholder never equals a rendered
// value, so missing-side diffs differ too.
func tigerCheckDiffs(diffs []VarDiff) {
	for i, d := range diffs {
		if d.Expected == d.Actual {
			panic("tiger: diff has identical Expected and Actual: " + d.Var)
		}
		if i > 0 && diffs[i-1].Var >= d.Var {
			panic("tiger: diffs not strictly sorted by Var: " + diffs[i-1].Var + " then " + d.Var)
		}
	}
}

// tigerLoadFixture loads the committed Quint bank fixture.
func tigerLoadFixture(t *testing.T) *itf.Trace {
	t.Helper()
	data, err := os.ReadFile("../itf/testdata/bank.itf.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := itf.ParseBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// tigerCounterTrace is a four-state inc trace over one integer var x.
func tigerCounterTrace(t *testing.T) *itf.Trace {
	t.Helper()
	tr, err := itf.ParseBytes([]byte(
		`{"vars":["x"],"states":[` +
			`{"x":0,"mbt::actionTaken":"init"},` +
			`{"x":1,"mbt::actionTaken":"inc"},` +
			`{"x":2,"mbt::actionTaken":"inc"},` +
			`{"x":3,"mbt::actionTaken":"inc"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.States) != 4 {
		t.Fatalf("counter trace states = %d, want 4", len(tr.States))
	}
	return tr
}

// tigerCounterConfig returns a config for tigerCounterTrace. With
// broken=true the inc action leaves x unchanged, diverging at step 1.
func tigerCounterConfig(broken bool) Config[int] {
	inc := func(s int, picks map[string]itf.Value) (int, error) {
		if broken {
			return s, nil
		}
		return s + 1, nil
	}
	return Config[int]{
		Init:    func() int { return 0 },
		Actions: map[string]ActionFunc[int]{"inc": inc},
		Observe: func(s int) (map[string]itf.Value, error) {
			return map[string]itf.Value{"x": itf.Int{V: big.NewInt(int64(s))}}, nil
		},
	}
}

func TestTigerRunInvariantMiniTrace(t *testing.T) {
	tr := tigerCounterTrace(t)

	// Positive: correct run -> OK, Steps == 4.
	okRes := Run(tr, tigerCounterConfig(false))
	tigerMustNotPanic(t, "correct counter run", func() { tigerCheckResult(tr, okRes) })
	if !okRes.OK || okRes.Steps != 4 || okRes.Divergence != nil {
		t.Fatalf("correct run = %+v, want OK Steps 4 no divergence", okRes)
	}

	// Positive: broken run -> divergence at step 1 with Steps 1.
	badRes := Run(tr, tigerCounterConfig(true))
	tigerMustNotPanic(t, "broken counter run", func() { tigerCheckResult(tr, badRes) })
	if badRes.Divergence == nil || badRes.Divergence.Step != 1 || badRes.Steps != 1 {
		t.Fatalf("broken run = %+v, want Step 1 Steps 1", badRes)
	}
	tigerMustNotPanic(t, "broken divergence", func() { tigerCheckDivergence(tr, badRes.Divergence) })
	tigerMustNotPanic(t, "broken diffs", func() { tigerCheckDiffs(badRes.Divergence.Diffs) })
}

func TestTigerRunInvariantRejectsCorruption(t *testing.T) {
	// The tiger spec's negative cases, checked against a real
	// 13-state trace: OK true with Divergence set, and Step 4 with
	// Steps 3, each trip the checker.
	tre := tigerLoadFixture(t)
	if len(tre.States) != 13 {
		t.Fatalf("fixture states = %d, want 13", len(tre.States))
	}
	synthetic := []struct {
		name string
		res  Result
	}{
		{"OK true with Divergence set", Result{
			OK: true, Steps: 13,
			Divergence: &Divergence{Step: 3, Action: "deposit", Kind: KindMismatch,
				Diffs: []VarDiff{{Var: "accumulated", Expected: "4", Actual: "3"}}},
		}},
		{"Step 4 with Steps 3", Result{
			Steps: 3,
			Divergence: &Divergence{Step: 4, Action: "deposit", Kind: KindMismatch,
				Diffs: []VarDiff{{Var: "accumulated", Expected: "4", Actual: "3"}}},
		}},
		{"Step at len(States) with matching Steps", Result{
			Steps: 13,
			Divergence: &Divergence{Step: 13, Action: "deposit", Kind: KindMismatch,
				Diffs: []VarDiff{{Var: "accumulated", Expected: "4", Actual: "3"}}},
		}},
		{"OK with short Steps", Result{OK: true, Steps: 12}},
		{"not OK without divergence", Result{Steps: 3}},
	}
	for _, tc := range synthetic {
		tigerMustPanic(t, tc.name, func() { tigerCheckResult(tre, tc.res) })
	}

	// Corruptions of a real Run outcome trip it too.
	tr := tigerCounterTrace(t)
	good := Run(tr, tigerCounterConfig(true))
	if good.Divergence == nil {
		t.Fatal("want a divergence to corrupt")
	}
	mutated := []struct {
		name string
		mut  func(*Result)
	}{
		{"real: OK flipped true", func(r *Result) { r.OK = true }},
		{"real: Step moved ahead of Steps", func(r *Result) { r.Divergence.Step = r.Steps + 1 }},
		{"real: Step moved behind Steps", func(r *Result) { r.Divergence.Step = r.Steps - 1 }},
		{"real: divergence dropped", func(r *Result) { r.Divergence = nil }},
	}
	for _, tc := range mutated {
		res := good
		res.Divergence = cloneDivergence(good.Divergence)
		tc.mut(&res)
		tigerMustPanic(t, tc.name, func() { tigerCheckResult(tr, res) })
	}
}

func TestTigerNewDivergenceInvariant(t *testing.T) {
	tr := tigerLoadFixture(t)

	// Positive: mismatch with diffs, and each failure kind with an
	// error, construct valid divergences.
	diffs := []VarDiff{{Var: "accumulated", Expected: "4", Actual: "3"}}
	valid := []*Divergence{
		newDivergence(tr, 3, "deposit", KindMismatch, diffs, nil, ""),
		newDivergence(tr, 3, "deposit", KindActionError, nil, errors.New("cannot apply"), ""),
		newDivergence(tr, 0, "init", KindObserveError, nil, errors.New("cannot observe"), ""),
		newDivergence(tr, 2, "transfer", KindPanic, nil, errors.New("panicked: boom"), "goroutine stack"),
	}
	for _, d := range valid {
		tigerMustNotPanic(t, "valid divergence", func() { tigerCheckDivergence(tr, d) })
	}
	if got := valid[0]; len(got.Trace) != 4 {
		t.Fatalf("mismatch trace lines = %d, want 4", len(got.Trace))
	}

	// Negative: each corrupted divergence trips the checker. The first
	// two are the cases the tiger spec names explicitly.
	base := newDivergence(tr, 3, "deposit", KindMismatch, diffs, nil, "")
	bad := []struct {
		name string
		mut  func(*Divergence)
	}{
		{"mismatch with nil diffs", func(d *Divergence) { d.Diffs = nil }},
		{"step 99 on a 13-state trace", func(d *Divergence) { d.Step = 99 }},
		{"action-error without error", func(d *Divergence) { d.Kind = KindActionError; d.Err = nil }},
		{"panic without error", func(d *Divergence) { d.Kind = KindPanic; d.Err = nil }},
		{"negative step", func(d *Divergence) { d.Step = -1 }},
		{"trace prefix too short", func(d *Divergence) { d.Trace = d.Trace[:len(d.Trace)-1] }},
		{"trace prefix too long", func(d *Divergence) { d.Trace = append(d.Trace, "step 99: deposit") }},
	}
	for _, tc := range bad {
		d := cloneDivergence(base)
		tc.mut(d)
		tigerMustPanic(t, tc.name, func() { tigerCheckDivergence(tr, d) })
	}
}

func TestTigerCompareDiffsSortedStable(t *testing.T) {
	tr, err := itf.ParseBytes([]byte(
		`{"vars":["z","balances","accumulated"],"states":[` +
			`{"z":0,"accumulated":1,"balances":{"#map":[["alice",1],["bob",2]]},` +
			`"mbt::actionTaken":"init"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := tr.States[0]

	// Model and observation differ in accumulated and balances; z is
	// equal and must yield no diff.
	observed := map[string]itf.Value{
		"z":           itf.Int{V: big.NewInt(0)},
		"accumulated": itf.Int{V: big.NewInt(9)},
		"balances": itf.Map{
			{Key: itf.String("alice"), Value: itf.Int{V: big.NewInt(1)}},
			{Key: itf.String("bob"), Value: itf.Int{V: big.NewInt(7)}},
		},
	}
	// cfg.Vars deliberately unsorted: ordering must come from compare,
	// not from the input order.
	vars := []string{"z", "balances", "accumulated"}

	first := compare(tr, want, observed, vars)
	tigerMustNotPanic(t, "two-diff compare", func() { tigerCheckDiffs(first) })
	if len(first) != 2 || first[0].Var != "accumulated" || first[1].Var != "balances" {
		t.Fatalf("diffs = %+v, want accumulated then balances", first)
	}

	// 50 runs: map iteration order must never leak into the result.
	for run := 0; run < 50; run++ {
		got := compare(tr, want, observed, vars)
		if len(got) != len(first) {
			t.Fatalf("run %d: %d diffs, want %d", run, len(got), len(first))
		}
		for i := range got {
			if got[i] != first[i] {
				t.Fatalf("run %d: diff %d = %+v, want %+v", run, i, got[i], first[i])
			}
		}
	}

	// Union path (empty cfg.Vars): keys are the union of model vars and
	// observed keys, still sorted and deduplicated.
	union := compare(tr, want, observed, nil)
	tigerMustNotPanic(t, "union compare", func() { tigerCheckDiffs(union) })
	if len(union) != 2 || union[0].Var != "accumulated" || union[1].Var != "balances" {
		t.Fatalf("union diffs = %+v, want accumulated then balances", union)
	}

	// An extra observed variable appears as a "<missing>" expected diff
	// and sorts among the rest.
	extra := map[string]itf.Value{
		"z":           itf.Int{V: big.NewInt(0)},
		"accumulated": itf.Int{V: big.NewInt(1)},
		"balances":    want.Values["balances"],
		"mid":         itf.Int{V: big.NewInt(5)},
	}
	withExtra := compare(tr, want, extra, nil)
	tigerMustNotPanic(t, "compare with extra var", func() { tigerCheckDiffs(withExtra) })
	if len(withExtra) != 1 || withExtra[0].Var != "mid" || withExtra[0].Expected != "<missing>" {
		t.Fatalf("diffs = %+v, want only mid with <missing> expected", withExtra)
	}

	// Negative: an observation equal on every compared variable yields
	// no diffs — equal values never produce a diff.
	equal := compare(tr, want, map[string]itf.Value{
		"z":           itf.Int{V: big.NewInt(0)},
		"accumulated": itf.Int{V: big.NewInt(1)},
		"balances":    want.Values["balances"],
	}, nil)
	if len(equal) != 0 {
		t.Fatalf("equal observation produced diffs: %+v", equal)
	}
}

// cloneDivergence deep-copies the slice fields the corruption tests
// mutate, leaving the rest shared.
func cloneDivergence(d *Divergence) *Divergence {
	out := *d
	out.Diffs = append([]VarDiff(nil), d.Diffs...)
	out.Trace = append([]string(nil), d.Trace...)
	return &out
}
