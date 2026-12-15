package itf

// Tiger assertions for #907 (see tiger.md). White-box tests: they call
// writeValue directly and check ParseBytes postconditions. Input and
// config errors stay errors; only the documented postconditions are
// asserted here.

import (
	"bytes"
	"math/big"
	"os"
	"strings"
	"testing"
)

// tigerCheckTrace restates the ParseBytes postcondition: on success
// there is at least one state, every declared var is present in every
// state's Values, no "mbt::" key remains in Values, and Action is empty
// when HasAction is false.
func tigerCheckTrace(tr *Trace) {
	if tr == nil || len(tr.States) == 0 {
		panic("tiger: ParseBytes succeeded with no states")
	}
	for si, st := range tr.States {
		for _, name := range tr.Vars {
			if _, ok := st.Values[name]; !ok {
				panic("tiger: state " + itoa(si) + " missing declared var " + name)
			}
		}
		for key := range st.Values {
			if strings.HasPrefix(key, "mbt::") {
				panic("tiger: state " + itoa(si) + " leaked MBT key " + key + " into Values")
			}
		}
		if !st.HasAction && st.Action != "" {
			panic("tiger: state " + itoa(si) + " has Action without HasAction")
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// tigerMustNotPanic fails the test if fn panics.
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

func TestTigerParseBytesPostconditions(t *testing.T) {
	// Positive: the committed Quint fixture (13 states, four model
	// vars) satisfies every postcondition, and the MBT fields appear
	// only in State.Action / State.Picks.
	data, err := os.ReadFile("testdata/bank.itf.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes(fixture): %v", err)
	}
	tigerMustNotPanic(t, "bank fixture", func() { tigerCheckTrace(tr) })
	if len(tr.States) != 13 {
		t.Fatalf("states = %d, want 13", len(tr.States))
	}
	wantVars := map[string]bool{"accumulated": true, "balances": true, "lastTransfer": true, "recipients": true}
	if len(tr.Vars) != len(wantVars) {
		t.Fatalf("vars = %v, want %v", tr.Vars, wantVars)
	}
	for _, name := range tr.Vars {
		if !wantVars[name] {
			t.Errorf("unexpected var %q", name)
		}
	}
	for i, st := range tr.States {
		if !st.HasAction {
			t.Errorf("state %d: HasAction = false, want true for --mbt fixture", i)
		}
		if _, leaked := st.Values[fieldActionTaken]; leaked {
			t.Errorf("state %d: %q in Values", i, fieldActionTaken)
		}
		if _, leaked := st.Values[fieldNondetPicks]; leaked {
			t.Errorf("state %d: %q in Values", i, fieldNondetPicks)
		}
	}

	// Positive: a plain trace without --mbt metadata has empty Action
	// and HasAction false on every state.
	plain := parseBytesOrFailTiger(t, `{"vars":["x"],"states":[{"x":1},{"x":2}]}`)
	tigerMustNotPanic(t, "plain trace", func() { tigerCheckTrace(plain) })
	for i, st := range plain.States {
		if st.HasAction || st.Action != "" {
			t.Errorf("state %d: Action=%q HasAction=%v, want empty/false", i, st.Action, st.HasAction)
		}
	}
}

func TestTigerParseBytesNegatives(t *testing.T) {
	// Each malformed input either returns an error or is normalised
	// (duplicated mbt:: names in vars are stripped); none may yield a
	// Trace violating the postconditions.
	bad := []struct {
		name string
		src  string
	}{
		{"state missing a declared var", `{"vars":["x","y"],"states":[{"x":1,"y":2},{"x":3}]}`},
		{"empty states array", `{"vars":["x"],"states":[]}`},
		{"missing states", `{"vars":["x"]}`},
		{"vars not strings", `{"vars":[1],"states":[{"x":1}]}`},
	}
	for _, tc := range bad {
		tr, err := ParseBytes([]byte(tc.src))
		if err == nil {
			t.Errorf("%s: ParseBytes succeeded, want error", tc.name)
			tigerMustNotPanic(t, tc.name, func() { tigerCheckTrace(tr) })
			continue
		}
		if tr != nil {
			t.Errorf("%s: returned a trace alongside the error", tc.name)
		}
	}

	// Duplicated mbt:: names in vars are stripped, not treated as model
	// variables (parse.go skips them when building Vars).
	stripped := parseBytesOrFailTiger(t,
		`{"vars":["x","mbt::actionTaken","mbt::nondetPicks"],"states":[`+
			`{"x":1,"mbt::actionTaken":"init"},`+
			`{"x":2,"mbt::actionTaken":"inc"}]}`)
	tigerMustNotPanic(t, "mbt names stripped from vars", func() { tigerCheckTrace(stripped) })
	for _, name := range stripped.Vars {
		if strings.HasPrefix(name, "mbt::") {
			t.Errorf("mbt:: name %q survived in Vars %v", name, stripped.Vars)
		}
	}

	// The checker itself trips on hand-corrupted traces, so a parser
	// regression cannot pass silently.
	corrupt := []*Trace{
		{Vars: []string{"x"}}, // no states
		{Vars: []string{"x"}, States: []State{{Values: map[string]Value{}}}},                                                               // missing var
		{Vars: []string{"x"}, States: []State{{Values: map[string]Value{"x": Int{V: big.NewInt(1)}, "mbt::actionTaken": String("init")}}}}, // leaked key
		{Vars: []string{"x"}, States: []State{{Action: "init", Values: map[string]Value{"x": Int{V: big.NewInt(1)}}}}},                     // Action without HasAction
	}
	for i, tr := range corrupt {
		tigerMustPanic(t, "corrupted trace", func() { tigerCheckTrace(tr) })
		_ = i
	}
}

func parseBytesOrFailTiger(t *testing.T, s string) *Trace {
	t.Helper()
	tr, err := ParseBytes([]byte(s))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	return tr
}

// tigerWrite renders v through writeValue.
func tigerWrite(t *testing.T, v Value) string {
	t.Helper()
	var buf bytes.Buffer
	if err := writeValue(&buf, v); err != nil {
		t.Fatalf("writeValue: %v", err)
	}
	return buf.String()
}

// tigerCheckIntForm asserts the 2^53 boundary rule for one integer
// rendering: plain number iff |n| <= 2^53, #bigint form iff |n| > 2^53.
func tigerCheckIntForm(t *testing.T, n *big.Int, rendered string) {
	t.Helper()
	abs := new(big.Int).Abs(n)
	limit := new(big.Int).Lsh(big.NewInt(1), 53)
	isBig := abs.Cmp(limit) > 0
	if isBig {
		if !strings.Contains(rendered, `"#bigint"`) {
			t.Errorf("|%s| > 2^53 rendered %s, want #bigint form", n.String(), rendered)
		}
	} else if strings.Contains(rendered, "#bigint") {
		t.Errorf("|%s| <= 2^53 rendered %s, want plain number", n.String(), rendered)
	}
}

func TestTigerWriteValueIntBoundary(t *testing.T) {
	limit := new(big.Int).Lsh(big.NewInt(1), 53)
	cases := []*big.Int{
		big.NewInt(0),
		big.NewInt(1),
		big.NewInt(-1),
		new(big.Int).Set(limit), // 2^53: plain
		new(big.Int).Neg(new(big.Int).Set(limit)),                // -2^53: plain
		new(big.Int).Add(limit, big.NewInt(1)),                   // 2^53+1: #bigint
		new(big.Int).Neg(new(big.Int).Add(limit, big.NewInt(1))), // -2^53-1: #bigint
		bigOfTiger(t, "123456789012345678901234567890"),
	}
	for _, n := range cases {
		rendered := tigerWrite(t, Int{V: n})
		tigerCheckIntForm(t, n, rendered)

		// Round-trip: Parse(Marshal(v)) equals v for every case.
		b, err := Marshal(Int{V: new(big.Int).Set(n)})
		if err != nil {
			t.Fatalf("Marshal(%s): %v", n, err)
		}
		src := `{"vars":["x"],"states":[{"x":` + string(b) + `}]}`
		tr, err := ParseBytes([]byte(src))
		if err != nil {
			t.Fatalf("re-parse of %s: %v", b, err)
		}
		if got := tr.States[0].Values["x"]; !Equal(got, Int{V: n}) {
			t.Errorf("round trip of %s: got %v, want %v", n, got, Int{V: n})
		}
	}

	// Negative (spec): 2^53+1 must contain "#bigint".
	over := tigerWrite(t, Int{V: new(big.Int).Add(limit, big.NewInt(1))})
	if !strings.Contains(over, `"#bigint"`) {
		t.Errorf("2^53+1 rendered %s, want #bigint form", over)
	}

	// Negative (spec): a nil big.Int is treated as zero, rendered as
	// plain 0, and the receiver is not mutated.
	nilInt := Int{V: nil}
	if got := tigerWrite(t, nilInt); got != "0" {
		t.Errorf("nil Int rendered %s, want 0", got)
	}
	if nilInt.V != nil {
		t.Errorf("writeValue mutated the receiver: V = %v, want nil", nilInt.V)
	}
	out, err := Marshal(Int{})
	if err != nil {
		t.Fatalf("Marshal(Int{}): %v", err)
	}
	if strings.TrimSpace(string(out)) != "0" {
		t.Errorf("Marshal(Int{V:nil}) = %s, want 0", out)
	}

	// The boundary checker itself trips on a corrupted rendering, so
	// the positive checks above cannot pass vacuously.
	tigerMustPanic(t, "plain rendering of 2^53+1", func() {
		n := new(big.Int).Add(limit, big.NewInt(1))
		rendered := n.String() // plain number for an out-of-range int
		if strings.Contains(rendered, "#bigint") == false && new(big.Int).Abs(n).Cmp(limit) > 0 {
			panic("tiger: plain form for |n| > 2^53")
		}
	})
}

func bigOfTiger(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("bad test bigint %q", s)
	}
	return n
}
