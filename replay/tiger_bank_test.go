package replay_test

// Black-box half of the #907 Tiger assertions for replay: the bank
// fixture numerics named in tiger.md (OK with Steps 13; broken
// implementation diverging at Step 3 with Steps 3), plus the
// divergence shapes of TestReplayBrokenDivergesAtStep3, TestReplayPanic
// and TestReplayActionError. The white-box invariant checkers live in
// tiger_test.go (package replay).

import (
	"errors"
	"strings"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
	"github.com/Take-Your-Dreams/tracewalk/replay"
)

func TestTigerRunBankFixtureNumerics(t *testing.T) {
	tr := loadFixture(t)
	if len(tr.States) != 13 {
		t.Fatalf("fixture states = %d, want 13", len(tr.States))
	}

	// Correct implementation: OK with Steps 13, no divergence.
	okRes := replay.Run(tr, bankConfig(false))
	if okRes.ConfigError != nil {
		t.Fatalf("correct run config error: %v", okRes.ConfigError)
	}
	if !okRes.OK || okRes.Steps != 13 || okRes.Divergence != nil {
		t.Fatalf("correct run = %+v, want OK Steps 13 no divergence", okRes)
	}

	// Broken implementation: Divergence.Step 3 with Steps 3, exactly
	// one diff (accumulated), four-line trace prefix.
	badRes := replay.Run(tr, bankConfig(true))
	if badRes.ConfigError != nil {
		t.Fatalf("broken run config error: %v", badRes.ConfigError)
	}
	if badRes.OK || badRes.Divergence == nil {
		t.Fatalf("broken run = %+v, want divergence", badRes)
	}
	d := badRes.Divergence
	if d.Step != 3 || badRes.Steps != 3 {
		t.Fatalf("Step=%d Steps=%d, want 3 and 3", d.Step, badRes.Steps)
	}
	if d.Kind != replay.KindMismatch {
		t.Errorf("Kind = %q, want mismatch", d.Kind)
	}
	if len(d.Diffs) != 1 || d.Diffs[0].Var != "accumulated" {
		t.Errorf("Diffs = %+v, want exactly accumulated", d.Diffs)
	}
	if len(d.Trace) != 4 {
		t.Errorf("Trace lines = %d, want 4", len(d.Trace))
	}
}

func TestTigerPanicAndActionErrorShapes(t *testing.T) {
	tr := loadFixture(t)

	// Panic (cf. TestReplayPanic): step 1 interest is fine, step 2 is
	// the first deposit. Divergence carries an error and a stack, no
	// diffs, and Steps == Step.
	panicCfg := bankConfig(false)
	panicCfg.Actions["deposit"] = func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		panic("boom in deposit")
	}
	pres := replay.Run(tr, panicCfg)
	if pres.Divergence == nil {
		t.Fatalf("panic run = %+v, want divergence (cfg err %v)", pres, pres.ConfigError)
	}
	pd := pres.Divergence
	if pd.Kind != replay.KindPanic {
		t.Errorf("panic Kind = %q, want panic", pd.Kind)
	}
	if pd.Step != 2 || pres.Steps != 2 {
		t.Errorf("panic Step=%d Steps=%d, want 2 and 2", pd.Step, pres.Steps)
	}
	if pd.Err == nil || !strings.Contains(pd.Err.Error(), "boom in deposit") {
		t.Errorf("panic Err = %v, want it to mention the panic", pd.Err)
	}
	if pd.Stack == "" {
		t.Error("panic Stack is empty")
	}
	if len(pd.Diffs) != 0 {
		t.Errorf("panic Diffs = %+v, want none", pd.Diffs)
	}
	if len(pd.Trace) != 3 {
		t.Errorf("panic Trace lines = %d, want 3", len(pd.Trace))
	}

	// Action error (cf. TestReplayActionError): interest at step 1
	// fails. Divergence wraps the sentinel, no diffs, Steps == Step.
	errCfg := bankConfig(false)
	sentinel := errors.New("cannot apply")
	errCfg.Actions["interest"] = func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		return s, sentinel
	}
	eres := replay.Run(tr, errCfg)
	if eres.Divergence == nil {
		t.Fatalf("action-error run = %+v, want divergence", eres)
	}
	ed := eres.Divergence
	if ed.Kind != replay.KindActionError {
		t.Errorf("Kind = %q, want action-error", ed.Kind)
	}
	if ed.Step != 1 || eres.Steps != 1 {
		t.Errorf("Step=%d Steps=%d, want 1 and 1", ed.Step, eres.Steps)
	}
	if !errors.Is(ed.Err, sentinel) {
		t.Errorf("Err = %v, want it to wrap the sentinel", ed.Err)
	}
	if len(ed.Diffs) != 0 {
		t.Errorf("Diffs = %+v, want none", ed.Diffs)
	}
	if len(ed.Trace) != 2 {
		t.Errorf("Trace lines = %d, want 2", len(ed.Trace))
	}
}
