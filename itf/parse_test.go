package itf_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

func parseOrFail(t *testing.T, s string) *itf.Trace {
	t.Helper()
	tr, err := itf.ParseBytes([]byte(s))
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	return tr
}

func TestParseQuintFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/bank.itf.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := itf.ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes(fixture): %v", err)
	}
	if !tr.HasMBT() {
		t.Error("HasMBT() = false, want true for --mbt fixture")
	}
	wantVars := []string{"accumulated", "balances", "lastTransfer", "recipients"}
	if len(tr.Vars) != len(wantVars) {
		t.Fatalf("Vars = %v, want %v", tr.Vars, wantVars)
	}
	for i, w := range wantVars {
		if tr.Vars[i] != w {
			t.Errorf("Vars[%d] = %q, want %q", i, tr.Vars[i], w)
		}
	}
	if len(tr.States) != 13 {
		t.Fatalf("len(States) = %d, want 13", len(tr.States))
	}
	// State 0 is init with zeroed variables.
	s0 := tr.States[0]
	if s0.Index != 0 || !s0.HasAction || s0.Action != "init" {
		t.Errorf("state 0 = %+v, want index 0 action init", s0)
	}
	for _, name := range wantVars {
		if _, ok := s0.Values[name]; !ok {
			t.Errorf("state 0 missing value for %q (values: %v)", name, s0.Values)
		}
	}
	if _, leaked := s0.Values["mbt::actionTaken"]; leaked {
		t.Error("state 0 Values leaked mbt::actionTaken")
	}
	if _, leaked := s0.Values["mbt::nondetPicks"]; leaked {
		t.Error("state 0 Values leaked mbt::nondetPicks")
	}
	// Picks are decoded as variants: state 2 is deposit acct=Some("alice").
	s2 := tr.States[2]
	if s2.Action != "deposit" {
		t.Fatalf("state 2 action = %q, want deposit", s2.Action)
	}
	acct, ok := s2.Picks["acct"].(itf.Variant)
	if !ok || acct.Tag != "Some" || acct.Value != itf.String("alice") {
		t.Errorf("state 2 picks[acct] = %v, want Some(\"alice\")", s2.Picks["acct"])
	}
	dst, ok := s2.Picks["dst"].(itf.Variant)
	if !ok || dst.Tag != "None" {
		t.Errorf("state 2 picks[dst] = %v, want None variant", s2.Picks["dst"])
	}
	// Balances decode as a map, recipients as a set, lastTransfer as a tuple.
	if _, ok := s0.Values["balances"].(itf.Map); !ok {
		t.Errorf("balances type %T, want itf.Map", s0.Values["balances"])
	}
	if _, ok := s0.Values["recipients"].(itf.Set); !ok {
		t.Errorf("recipients type %T, want itf.Set", s0.Values["recipients"])
	}
	if _, ok := s0.Values["lastTransfer"].(itf.Tuple); !ok {
		t.Errorf("lastTransfer type %T, want itf.Tuple", s0.Values["lastTransfer"])
	}
	// accumulated at the last state is 21 ({"#bigint":"21"} in the file).
	lastAcc, ok := tr.States[12].Values["accumulated"].(itf.Int)
	if !ok || lastAcc.V == nil || lastAcc.V.String() != "21" {
		t.Errorf("state 12 accumulated = %v, want Int 21", tr.States[12].Values["accumulated"])
	}
}

func TestParseForms(t *testing.T) {
	src := `{"vars":["b","s","i","l","t","m","r","v","u"],"states":[` +
		`{"#meta":{"index":5},"b":true,"s":"hi","i":-7,"l":[1,2],"t":{"#tup":["a",1]},` +
		`"m":{"#map":[["k",{"#bigint":"9007199254740993"}]]},"r":{"x":1,"y":false},` +
		`"v":{"tag":"Some","value":3},"u":{"#unserializable":"f(1)"}}]}`
	tr := parseOrFail(t, src)
	if len(tr.States) != 1 {
		t.Fatalf("states = %d, want 1", len(tr.States))
	}
	st := tr.States[0]
	if st.Index != 5 {
		t.Errorf("Index = %d, want 5 from #meta.index", st.Index)
	}
	if got := st.Values["b"]; got != itf.Bool(true) {
		t.Errorf("b = %v", got)
	}
	if got := st.Values["s"]; got != itf.String("hi") {
		t.Errorf("s = %v", got)
	}
	if iv, ok := st.Values["i"].(itf.Int); !ok || iv.V.String() != "-7" {
		t.Errorf("i = %v, want Int -7", st.Values["i"])
	}
	if _, ok := st.Values["l"].(itf.List); !ok {
		t.Errorf("l type %T, want List", st.Values["l"])
	}
	// Bigint beyond 2^53 must survive exactly (never via float64).
	m, ok := st.Values["m"].(itf.Map)
	if !ok || len(m) != 1 {
		t.Fatalf("m = %v, want single-entry Map", st.Values["m"])
	}
	big, ok := m[0].Value.(itf.Int)
	if !ok || big.V.String() != "9007199254740993" {
		t.Errorf("map value = %v, want 9007199254740993", m[0].Value)
	}
	if _, ok := st.Values["r"].(itf.Record); !ok {
		t.Errorf("r type %T, want Record", st.Values["r"])
	}
	if v, ok := st.Values["v"].(itf.Variant); !ok || v.Tag != "Some" {
		t.Errorf("v = %v, want Some variant", st.Values["v"])
	}
	if u, ok := st.Values["u"].(itf.Unserializable); !ok || string(u) != "f(1)" {
		t.Errorf("u = %v, want Unserializable f(1)", st.Values["u"])
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string // substring required in the error
	}{
		{"empty states", `{"vars":["x"],"states":[]}`, "empty"},
		{"missing vars", `{"states":[{"x":1}]}`, "vars"},
		{"missing variable", `{"vars":["x","y"],"states":[{"x":1}]}`, "state 0"},
		{"missing variable names it", `{"vars":["x","y"],"states":[{"x":1}]}`, `"y"`},
		{"non-integer number", `{"vars":["x"],"states":[{"x":1.5}]}`, "not an integer"},
		{"fraction via exponent", `{"vars":["x"],"states":[{"x":1e3}]}`, "not an integer"},
		{"malformed bigint", `{"vars":["x"],"states":[{"x":{"#bigint":"12a"}}]}`, "malformed"},
		{"bigint names variable", `{"vars":["x"],"states":[{"x":{"#bigint":"12a"}}]}`, "state 0: x"},
		{"unknown hash key", `{"vars":["x"],"states":[{"x":{"#bogus":1}}]}`, "#bogus"},
		{"hash key with sibling", `{"vars":["x"],"states":[{"x":{"#set":[],"extra":1}}]}`, "exactly one key"},
		{"invalid json", `{"vars":`, "invalid JSON"},
		{"trailing data", `{"vars":["x"],"states":[{"x":1}]} {"more":1}`, "trailing"},
		{"state not object", `{"vars":["x"],"states":[42]}`, "not an object"},
		{"map entry not pair", `{"vars":["x"],"states":[{"x":{"#map":[[1]]}}]}`, "pair"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := itf.ParseBytes([]byte(tc.src))
			if err == nil {
				t.Fatal("ParseBytes succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestParseMBTStripping(t *testing.T) {
	src := `{"vars":["x","mbt::actionTaken","mbt::nondetPicks","mbt::actionTaken"],"states":[` +
		`{"#meta":{"index":0},"x":1,"mbt::actionTaken":"init","mbt::nondetPicks":{"a":{"tag":"None","value":{"#tup":[]}}}},` +
		`{"#meta":{"index":1},"x":2,"mbt::actionTaken":"inc","mbt::nondetPicks":{"a":{"tag":"Some","value":{"#bigint":"5"}}}}]}`
	tr := parseOrFail(t, src)
	if !tr.HasMBT() {
		t.Fatal("HasMBT() = false")
	}
	if len(tr.Vars) != 1 || tr.Vars[0] != "x" {
		t.Fatalf("Vars = %v, want [x]", tr.Vars)
	}
	if tr.States[0].Action != "init" || tr.States[1].Action != "inc" {
		t.Errorf("actions = %q, %q", tr.States[0].Action, tr.States[1].Action)
	}
	if _, ok := tr.States[1].Values["mbt::actionTaken"]; ok {
		t.Error("mbt::actionTaken leaked into Values")
	}
	pick, ok := tr.States[1].Picks["a"].(itf.Variant)
	if !ok || pick.Tag != "Some" {
		t.Errorf("picks[a] = %v, want Some variant", tr.States[1].Picks["a"])
	}

	// A trace without --mbt has no action metadata.
	plain := parseOrFail(t, `{"vars":["x"],"states":[{"x":1},{"x":2}]}`)
	if plain.HasMBT() {
		t.Error("plain trace HasMBT() = true")
	}
	if plain.States[1].HasAction {
		t.Error("plain state 1 HasAction = true")
	}
	// Index falls back to position when #meta.index is absent.
	if plain.States[1].Index != 1 {
		t.Errorf("plain state 1 Index = %d, want 1", plain.States[1].Index)
	}
}
