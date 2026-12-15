package itf_test

import (
	"math/big"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

func bigOf(s string) *big.Int {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		panic("bad test bigint")
	}
	return n
}

func TestEqual(t *testing.T) {
	cases := []struct {
		name string
		a, b itf.Value
		want bool
	}{
		{"bool equal", itf.Bool(true), itf.Bool(true), true},
		{"bool unequal", itf.Bool(true), itf.Bool(false), false},
		{"string equal", itf.String("x"), itf.String("x"), true},
		{"int equal", itf.Int{V: bigOf("42")}, itf.Int{V: bigOf("42")}, true},
		{"int unequal", itf.Int{V: bigOf("42")}, itf.Int{V: bigOf("43")}, false},
		{"big int equal", itf.Int{V: bigOf("9007199254740993")}, itf.Int{V: bigOf("9007199254740993")}, true},
		{"int vs string", itf.Int{V: bigOf("1")}, itf.String("1"), false},
		{"list in order", itf.List{itf.Int{V: bigOf("1")}, itf.Int{V: bigOf("2")}}, itf.List{itf.Int{V: bigOf("1")}, itf.Int{V: bigOf("2")}}, true},
		{"list out of order", itf.List{itf.Int{V: bigOf("1")}, itf.Int{V: bigOf("2")}}, itf.List{itf.Int{V: bigOf("2")}, itf.Int{V: bigOf("1")}}, false},
		{"list vs tuple differs", itf.List{itf.Int{V: bigOf("1")}}, itf.Tuple{itf.Int{V: bigOf("1")}}, false},
		{"set order ignored", itf.Set{itf.String("a"), itf.String("b")}, itf.Set{itf.String("b"), itf.String("a")}, true},
		{"set duplicates ignored", itf.Set{itf.String("a"), itf.String("a")}, itf.Set{itf.String("a")}, true},
		{"set unequal", itf.Set{itf.String("a")}, itf.Set{itf.String("b")}, false},
		{"set vs list differs", itf.Set{itf.String("a")}, itf.List{itf.String("a")}, false},
		{"tuple in order", itf.Tuple{itf.String("a"), itf.String("b")}, itf.Tuple{itf.String("a"), itf.String("b")}, true},
		{"tuple out of order", itf.Tuple{itf.String("a"), itf.String("b")}, itf.Tuple{itf.String("b"), itf.String("a")}, false},
		{"map order ignored",
			itf.Map{{Key: itf.String("a"), Value: itf.Int{V: bigOf("1")}}, {Key: itf.String("b"), Value: itf.Int{V: bigOf("2")}}},
			itf.Map{{Key: itf.String("b"), Value: itf.Int{V: bigOf("2")}}, {Key: itf.String("a"), Value: itf.Int{V: bigOf("1")}}},
			true},
		{"map value differs",
			itf.Map{{Key: itf.String("a"), Value: itf.Int{V: bigOf("1")}}},
			itf.Map{{Key: itf.String("a"), Value: itf.Int{V: bigOf("2")}}},
			false},
		{"record equal",
			itf.Record{"x": itf.Int{V: bigOf("1")}, "y": itf.String("s")},
			itf.Record{"y": itf.String("s"), "x": itf.Int{V: bigOf("1")}},
			true},
		{"record missing field",
			itf.Record{"x": itf.Int{V: bigOf("1")}},
			itf.Record{"x": itf.Int{V: bigOf("1")}, "y": itf.String("s")},
			false},
		{"variant equal",
			itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}},
			itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}},
			true},
		{"variant tag differs",
			itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}},
			itf.Variant{Tag: "None", Value: itf.Int{V: bigOf("2")}},
			false},
		{"variant vs record differs",
			itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}},
			itf.Record{"tag": itf.String("Some"), "value": itf.Int{V: bigOf("2")}},
			false},
		{"unserializable equal", itf.Unserializable("f(1)"), itf.Unserializable("f(1)"), true},
		{"unserializable unequal", itf.Unserializable("f(1)"), itf.Unserializable("f(2)"), false},
		{"nested equal",
			itf.Map{{Key: itf.String("k"), Value: itf.Set{itf.Int{V: bigOf("1")}, itf.Int{V: bigOf("2")}}}},
			itf.Map{{Key: itf.String("k"), Value: itf.Set{itf.Int{V: bigOf("2")}, itf.Int{V: bigOf("1")}}}},
			true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := itf.Equal(tc.a, tc.b); got != tc.want {
				t.Errorf("Equal(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
			if got := itf.Equal(tc.b, tc.a); got != tc.want {
				t.Errorf("Equal reversed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStringDeterministic(t *testing.T) {
	r := itf.Record{"b": itf.Int{V: bigOf("2")}, "a": itf.Int{V: bigOf("1")}}
	if got, want := r.String(), `{"a": 1, "b": 2}`; got != want {
		t.Errorf("Record.String() = %q, want %q", got, want)
	}
	s := itf.Set{itf.String("b"), itf.String("a")}
	if got, want := s.String(), `{"b", "a"}`; got != want {
		t.Errorf("Set.String() = %q, want %q", got, want)
	}
	m := itf.Map{{Key: itf.String("alice"), Value: itf.Int{V: bigOf("0")}}}
	if got, want := m.String(), `Map("alice" -> 0)`; got != want {
		t.Errorf("Map.String() = %q, want %q", got, want)
	}
	v := itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}}
	if got, want := v.String(), `Some(2)`; got != want {
		t.Errorf("Variant.String() = %q, want %q", got, want)
	}
	if got := itf.Format(nil); got != "<nil>" {
		t.Errorf("Format(nil) = %q, want <nil>", got)
	}
}
