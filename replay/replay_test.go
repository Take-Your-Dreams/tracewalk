package replay_test

import (
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
	"github.com/Take-Your-Dreams/tracewalk/replay"
)

// bankState mirrors itf/testdata/bank.qnt.
type bankState struct {
	balances     map[string]*big.Int
	accumulated  *big.Int
	recipients   map[string]bool
	lastTransfer [2]string
}

func newBank() *bankState {
	return &bankState{
		balances:     map[string]*big.Int{"alice": big.NewInt(0), "bob": big.NewInt(0)},
		accumulated:  big.NewInt(0),
		recipients:   map[string]bool{},
		lastTransfer: [2]string{"none", "none"},
	}
}

func cloneBank(s *bankState) *bankState {
	out := &bankState{
		balances:     make(map[string]*big.Int, len(s.balances)),
		accumulated:  new(big.Int).Set(s.accumulated),
		recipients:   make(map[string]bool, len(s.recipients)),
		lastTransfer: s.lastTransfer,
	}
	for k, v := range s.balances {
		out.balances[k] = new(big.Int).Set(v)
	}
	for k := range s.recipients {
		out.recipients[k] = true
	}
	return out
}

// pickString extracts a Some("...") pick.
func pickString(picks map[string]itf.Value, name string) (string, error) {
	v, ok := picks[name]
	if !ok {
		return "", errors.New("missing pick " + name)
	}
	variant, ok := v.(itf.Variant)
	if !ok {
		return "", errors.New("pick " + name + " is not a variant")
	}
	if variant.Tag == "None" {
		return "", errors.New("pick " + name + " is None")
	}
	s, ok := variant.Value.(itf.String)
	if !ok {
		return "", errors.New("pick " + name + " is not a string")
	}
	return string(s), nil
}

// pickInt extracts a Some(<int>) pick.
func pickInt(picks map[string]itf.Value, name string) (*big.Int, error) {
	v, ok := picks[name]
	if !ok {
		return nil, errors.New("missing pick " + name)
	}
	variant, ok := v.(itf.Variant)
	if !ok {
		return nil, errors.New("pick " + name + " is not a variant")
	}
	if variant.Tag == "None" {
		return nil, errors.New("pick " + name + " is None")
	}
	iv, ok := variant.Value.(itf.Int)
	if !ok {
		return nil, errors.New("pick " + name + " is not an int")
	}
	return iv.V, nil
}

func bankActions(broken bool) map[string]replay.ActionFunc[*bankState] {
	deposit := func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		out := cloneBank(s)
		acct, err := pickString(picks, "acct")
		if err != nil {
			return s, err
		}
		amt, err := pickInt(picks, "amt")
		if err != nil {
			return s, err
		}
		out.balances[acct].Add(out.balances[acct], amt)
		if broken && acct == "bob" {
			// Seeded bug: deposits to bob forget to update accumulated.
			// In the fixture the first bob deposit is step 3, so the
			// divergence must be reported exactly there.
			out.accumulated = new(big.Int).Set(s.accumulated)
		} else {
			out.accumulated.Add(out.accumulated, amt)
		}
		out.recipients[acct] = true
		return out, nil
	}
	transfer := func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		out := cloneBank(s)
		src, err := pickString(picks, "src")
		if err != nil {
			return s, err
		}
		dst, err := pickString(picks, "dst")
		if err != nil {
			return s, err
		}
		amt, err := pickInt(picks, "amt")
		if err != nil {
			return s, err
		}
		out.balances[src].Sub(out.balances[src], amt)
		out.balances[dst].Add(out.balances[dst], amt)
		out.recipients[dst] = true
		out.lastTransfer = [2]string{src, dst}
		return out, nil
	}
	interest := func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		out := cloneBank(s)
		acct, err := pickString(picks, "acct")
		if err != nil {
			return s, err
		}
		out.balances[acct].Mul(out.balances[acct], big.NewInt(2))
		out.accumulated.Mul(out.accumulated, big.NewInt(2))
		out.accumulated.Add(out.accumulated, big.NewInt(1))
		out.recipients[acct] = true
		return out, nil
	}
	return map[string]replay.ActionFunc[*bankState]{
		"deposit":  deposit,
		"transfer": transfer,
		"interest": interest,
	}
}

func bankObserve(s *bankState) (map[string]itf.Value, error) {
	balPairs := make(itf.Map, 0, len(s.balances))
	for _, acct := range []string{"alice", "bob"} {
		balPairs = append(balPairs, itf.MapEntry{Key: itf.String(acct), Value: itf.Int{V: s.balances[acct]}})
	}
	set := make(itf.Set, 0, len(s.recipients))
	for acct := range s.recipients {
		set = append(set, itf.String(acct))
	}
	return map[string]itf.Value{
		"balances":     balPairs,
		"accumulated":  itf.Int{V: s.accumulated},
		"recipients":   set,
		"lastTransfer": itf.Tuple{itf.String(s.lastTransfer[0]), itf.String(s.lastTransfer[1])},
	}, nil
}

func bankConfig(broken bool) replay.Config[*bankState] {
	return replay.Config[*bankState]{
		Init:    newBank,
		Actions: bankActions(broken),
		Observe: bankObserve,
	}
}

func loadFixture(t *testing.T) *itf.Trace {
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

func TestReplayCorrectImplementation(t *testing.T) {
	tr := loadFixture(t)
	res := replay.Run(tr, bankConfig(false))
	if res.ConfigError != nil {
		t.Fatalf("config error: %v", res.ConfigError)
	}
	if !res.OK {
		t.Fatalf("not OK: %s", res.Divergence)
	}
	if res.Steps != 13 {
		t.Errorf("Steps = %d, want 13", res.Steps)
	}
	if res.Divergence != nil {
		t.Errorf("Divergence = %v, want nil", res.Divergence)
	}
}

func TestReplayBrokenDivergesAtStep3(t *testing.T) {
	tr := loadFixture(t)
	res := replay.Run(tr, bankConfig(true))
	if res.ConfigError != nil {
		t.Fatalf("config error: %v", res.ConfigError)
	}
	if res.OK || res.Divergence == nil {
		t.Fatalf("want divergence, got OK=%v div=%v", res.OK, res.Divergence)
	}
	d := res.Divergence
	if d.Step != 3 {
		t.Errorf("Step = %d, want literally 3", d.Step)
	}
	if d.Action != "deposit" {
		t.Errorf("Action = %q, want deposit", d.Action)
	}
	if d.Kind != replay.KindMismatch {
		t.Errorf("Kind = %q, want %q", d.Kind, replay.KindMismatch)
	}
	found := false
	for _, diff := range d.Diffs {
		if diff.Var == "accumulated" {
			found = true
			if diff.Expected != "4" || diff.Actual != "3" {
				t.Errorf("accumulated diff = expected %s actual %s, want 4 vs 3", diff.Expected, diff.Actual)
			}
		}
	}
	if !found {
		t.Errorf("no accumulated diff in %v", d.Diffs)
	}
	// Trace listing ends at the diverging step.
	if len(d.Trace) != 4 {
		t.Errorf("len(Trace) = %d, want 4 (steps 0..3): %v", len(d.Trace), d.Trace)
	}
	if !strings.Contains(d.String(), "step 3") || !strings.Contains(d.String(), "deposit") {
		t.Errorf("report missing step/action:\n%s", d.String())
	}
}

func TestReplayPanic(t *testing.T) {
	tr := loadFixture(t)
	cfg := bankConfig(false)
	cfg.Actions["deposit"] = func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		panic("boom in deposit")
	}
	res := replay.Run(tr, cfg)
	if res.Divergence == nil || res.Divergence.Kind != replay.KindPanic {
		t.Fatalf("want panic divergence, got %v (cfg err %v)", res.Divergence, res.ConfigError)
	}
	// Step 1 is interest (fine), step 2 is the first deposit.
	if res.Divergence.Step != 2 {
		t.Errorf("panic Step = %d, want 2", res.Divergence.Step)
	}
	if res.Divergence.Stack == "" {
		t.Error("panic divergence has empty stack")
	}
	if !strings.Contains(res.Divergence.Err.Error(), "boom in deposit") {
		t.Errorf("panic error = %v", res.Divergence.Err)
	}
}

func TestReplayActionError(t *testing.T) {
	tr := loadFixture(t)
	cfg := bankConfig(false)
	sentinel := errors.New("cannot apply")
	cfg.Actions["interest"] = func(s *bankState, picks map[string]itf.Value) (*bankState, error) {
		return s, sentinel
	}
	res := replay.Run(tr, cfg)
	if res.Divergence == nil || res.Divergence.Kind != replay.KindActionError {
		t.Fatalf("want action-error divergence, got %v", res.Divergence)
	}
	if res.Divergence.Step != 1 {
		t.Errorf("Step = %d, want 1 (first interest)", res.Divergence.Step)
	}
	if !errors.Is(res.Divergence.Err, sentinel) {
		t.Errorf("Err = %v, want wrapping sentinel", res.Divergence.Err)
	}
}

func TestReplayUnmappedActionConfigError(t *testing.T) {
	tr := loadFixture(t)
	cfg := bankConfig(false)
	delete(cfg.Actions, "transfer")
	res := replay.Run(tr, cfg)
	if res.ConfigError == nil {
		t.Fatal("want config error for unmapped transfer")
	}
	if res.OK || res.Divergence != nil {
		t.Errorf("config error must not run: %+v", res)
	}
	if !strings.Contains(res.ConfigError.Error(), "transfer") {
		t.Errorf("config error %q does not name the action", res.ConfigError)
	}
}

func TestReplayMissingMBTConfigError(t *testing.T) {
	plain := `{"vars":["x"],"states":[{"x":1},{"x":2}]}`
	res := replay.RunBytes([]byte(plain), bankConfig(false))
	if res.ConfigError == nil {
		t.Fatal("want config error for trace without --mbt")
	}
	if !strings.Contains(res.ConfigError.Error(), "mbt") {
		t.Errorf("config error %q does not mention mbt metadata", res.ConfigError)
	}
}

func TestReplayInitMismatchStep0(t *testing.T) {
	tr := loadFixture(t)
	cfg := bankConfig(false)
	cfg.Init = func() *bankState {
		s := newBank()
		s.accumulated = big.NewInt(99)
		return s
	}
	res := replay.Run(tr, cfg)
	if res.Divergence == nil || res.Divergence.Step != 0 || res.Divergence.Action != "init" {
		t.Fatalf("want step-0 init divergence, got %v", res.Divergence)
	}
	if res.Divergence.Kind != replay.KindMismatch {
		t.Errorf("Kind = %q, want mismatch", res.Divergence.Kind)
	}
}

func TestReplayNilConfigFuncs(t *testing.T) {
	tr := loadFixture(t)
	cfg := bankConfig(false)
	cfg.Init = nil
	if res := replay.Run(tr, cfg); res.ConfigError == nil {
		t.Error("nil Init: want config error")
	}
	cfg = bankConfig(false)
	cfg.Observe = nil
	if res := replay.Run(tr, cfg); res.ConfigError == nil {
		t.Error("nil Observe: want config error")
	}
}

func TestReplayBigIntBeyondFloat64(t *testing.T) {
	// Counter beyond 2^53: a float64 anywhere in the pipeline would lose
	// the final +1 and diverge.
	mk := func(v string) itf.Value { return itf.Int{V: bigOf(v)} }
	tr := parseTrace(t, `{"vars":["n","mbt::actionTaken"],"states":[`+
		`{"n":{"#bigint":"9007199254740993"},"mbt::actionTaken":"init"},`+
		`{"n":{"#bigint":"9007199254740995"},"mbt::actionTaken":"inc"},`+
		`{"n":{"#bigint":"9007199254740997"},"mbt::actionTaken":"inc"}]}`)
	cfg := replay.Config[*big.Int]{
		Init: func() *big.Int { n, _ := new(big.Int).SetString("9007199254740993", 10); return n },
		Actions: map[string]replay.ActionFunc[*big.Int]{
			"inc": func(s *big.Int, picks map[string]itf.Value) (*big.Int, error) {
				return new(big.Int).Add(s, big.NewInt(2)), nil
			},
		},
		Observe: func(s *big.Int) (map[string]itf.Value, error) {
			return map[string]itf.Value{"n": mk(s.String())}, nil
		},
	}
	res := replay.Run(tr, cfg)
	if !res.OK {
		t.Fatalf("bigint replay diverged: %s", res.Divergence)
	}
	if res.Steps != 3 {
		t.Errorf("Steps = %d, want 3", res.Steps)
	}
}

func bigOf(s string) *big.Int {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		panic("bad test bigint")
	}
	return n
}

func parseTrace(t *testing.T, src string) *itf.Trace {
	t.Helper()
	tr, err := itf.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestDivergenceReportString(t *testing.T) {
	d := &replay.Divergence{
		Step:   3,
		Action: "deposit",
		Kind:   replay.KindMismatch,
		Diffs: []replay.VarDiff{
			{Var: "accumulated", Expected: "4", Actual: "3"},
		},
		Trace: []string{"step 0: init", "step 1: interest", "step 2: deposit", "step 3: deposit"},
	}
	s := d.String()
	for _, want := range []string{"step 3", "deposit", "mismatch", "accumulated", "expected 4", "actual 3", "trace:"} {
		if !strings.Contains(s, want) {
			t.Errorf("report missing %q:\n%s", want, s)
		}
	}
	if d.Report() != s {
		t.Error("Report() != String()")
	}
}
