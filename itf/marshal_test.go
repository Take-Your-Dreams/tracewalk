package itf_test

import (
	"strings"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

// roundTrip marshals v, embeds it as the single variable of a one-state
// trace, re-parses, and requires the result to be Equal to v.
func roundTrip(t *testing.T, v itf.Value) {
	t.Helper()
	b, err := itf.Marshal(v)
	if err != nil {
		t.Fatalf("Marshal(%v): %v", v, err)
	}
	src := `{"vars":["x"],"states":[{"x":` + string(b) + `}]}`
	tr, err := itf.ParseBytes([]byte(src))
	if err != nil {
		t.Fatalf("re-parse of %s: %v", b, err)
	}
	got := tr.States[0].Values["x"]
	if !itf.Equal(got, v) {
		t.Errorf("round trip: Marshal=%s parsed=%v want equal to %v", b, got, v)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	values := []itf.Value{
		itf.Bool(true),
		itf.Bool(false),
		itf.String("hello"),
		itf.Int{V: bigOf("0")},
		itf.Int{V: bigOf("-42")},
		itf.Int{V: bigOf("9007199254740992")},  // exactly 2^53
		itf.Int{V: bigOf("9007199254740993")},  // 2^53 + 1 -> #bigint
		itf.Int{V: bigOf("-9007199254740993")}, // below -2^53
		itf.Int{V: bigOf("123456789012345678901234567890")},
		itf.List{},
		itf.List{itf.Int{V: bigOf("1")}, itf.String("a"), itf.Bool(true)},
		itf.Set{},
		itf.Set{itf.String("a"), itf.Int{V: bigOf("1")}},
		itf.Tuple{},
		itf.Tuple{itf.String("alice"), itf.String("bob")},
		itf.Map{},
		itf.Map{{Key: itf.String("alice"), Value: itf.Int{V: bigOf("0")}}},
		itf.Record{},
		itf.Record{"b": itf.Int{V: bigOf("2")}, "a": itf.String("x")},
		itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}},
		itf.Variant{Tag: "None", Value: itf.Tuple{}},
		itf.Unserializable("someFunction(1, 2)"),
		itf.Map{{Key: itf.String("k"), Value: itf.Set{itf.Int{V: bigOf("1")}}}},
		itf.Record{"nested": itf.Map{{Key: itf.Int{V: bigOf("1")}, Value: itf.Tuple{itf.Bool(false)}}}},
	}
	for i, v := range values {
		t.Run(string(rune('a'+i))+"_"+v.String(), func(t *testing.T) {
			roundTrip(t, v)
		})
	}
}

func TestMarshalSmallVsBig(t *testing.T) {
	small, err := itf.Marshal(itf.Int{V: bigOf("9007199254740992")})
	if err != nil {
		t.Fatal(err)
	}
	if string(small) != "9007199254740992" {
		t.Errorf("2^53 marshals as %s, want plain number", small)
	}
	big, err := itf.Marshal(itf.Int{V: bigOf("9007199254740993")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(big), `"#bigint":"9007199254740993"`) {
		t.Errorf("2^53+1 marshals as %s, want #bigint form", big)
	}
	neg, err := itf.Marshal(itf.Int{V: bigOf("-9007199254740993")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(neg), `"#bigint":"-9007199254740993"`) {
		t.Errorf("-(2^53+1) marshals as %s, want #bigint form", neg)
	}
}

func TestMarshalForms(t *testing.T) {
	cases := []struct {
		v    itf.Value
		want string
	}{
		{itf.Set{itf.String("a")}, `{"#set":["a"]}`},
		{itf.Tuple{itf.String("a")}, `{"#tup":["a"]}`},
		{itf.Map{{Key: itf.String("k"), Value: itf.Int{V: bigOf("1")}}}, `{"#map":[["k",1]]}`},
		{itf.Variant{Tag: "Some", Value: itf.Int{V: bigOf("2")}}, `{"tag":"Some","value":2}`},
		{itf.Unserializable("g(1)"), `{"#unserializable":"g(1)"}`},
		{itf.Record{"b": itf.Int{V: bigOf("2")}, "a": itf.Int{V: bigOf("1")}}, `{"a":1,"b":2}`},
	}
	for _, tc := range cases {
		b, err := itf.Marshal(tc.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != tc.want {
			t.Errorf("Marshal(%v) = %s, want %s", tc.v, b, tc.want)
		}
	}
}
