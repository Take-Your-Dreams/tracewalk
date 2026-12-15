package itf

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// Value is a single ITF value. The concrete types are Bool, String, Int,
// List, Set, Tuple, Map, Record, Variant and Unserializable; use Equal to
// compare values structurally.
type Value interface {
	isValue()
	// String renders the value in a deterministic ITF-like form: record
	// fields sorted by name, set and map members in file order.
	String() string
}

// Bool is a JSON boolean.
type Bool bool

func (Bool) isValue() {}

func (b Bool) String() string {
	if b {
		return "true"
	}
	return "false"
}

// String is a JSON string.
type String string

func (String) isValue() {}

func (s String) String() string { return strconv.Quote(string(s)) }

// Int is an arbitrary-precision integer decoded via math/big.Int.
type Int struct {
	V *big.Int
}

func (Int) isValue() {}

func (i Int) String() string {
	if i.V == nil {
		return "0"
	}
	return i.V.String()
}

// BigInt returns the integer as a *big.Int (nil when unset).
func (i Int) BigInt() *big.Int { return i.V }

// List is a JSON array.
type List []Value

func (List) isValue() {}

func (l List) String() string {
	parts := make([]string, len(l))
	for i, v := range l {
		parts[i] = v.String()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Set is an ITF {"#set":[...]} value. Members keep file order for display;
// Equal compares sets irrespective of order and duplicates.
type Set []Value

func (Set) isValue() {}

func (s Set) String() string {
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = v.String()
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Tuple is an ITF {"#tup":[...]} value.
type Tuple []Value

func (Tuple) isValue() {}

func (t Tuple) String() string {
	parts := make([]string, len(t))
	for i, v := range t {
		parts[i] = v.String()
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// MapEntry is one key/value pair of a Map.
type MapEntry struct {
	Key   Value
	Value Value
}

// Map is an ITF {"#map":[[k,v],...]} value. Pairs keep file order for
// display; Equal compares maps irrespective of pair order.
type Map []MapEntry

func (Map) isValue() {}

func (m Map) String() string {
	parts := make([]string, len(m))
	for i, e := range m {
		parts[i] = e.Key.String() + " -> " + e.Value.String()
	}
	return "Map(" + strings.Join(parts, ", ") + ")"
}

// Record is a plain JSON object: field name to value.
type Record map[string]Value

func (Record) isValue() {}

func (r Record) String() string {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, strconv.Quote(k)+": "+r[k].String())
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Variant is an ITF {"tag":...,"value":...} value, such as the Some/None
// wrappers Quint emits for --mbt nondet picks.
type Variant struct {
	Tag   string
	Value Value
}

func (Variant) isValue() {}

func (v Variant) String() string {
	if v.Value == nil {
		return v.Tag
	}
	return v.Tag + "(" + v.Value.String() + ")"
}

// Unserializable is an ITF {"#unserializable":"..."} value, kept as the
// raw string Quint emitted.
type Unserializable string

func (Unserializable) isValue() {}

func (u Unserializable) String() string { return "#unserializable(" + strconv.Quote(string(u)) + ")" }

// Equal reports structural equality of two ITF values. Integers compare by
// numeric value. Sets compare irrespective of member order and duplicates,
// and maps irrespective of pair order; every other composite compares
// element-wise in order. Values of different concrete types are never
// equal (a List is not a Tuple, a Set is not a List).
func Equal(a, b Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch av := a.(type) {
	case Bool:
		bv, ok := b.(Bool)
		return ok && av == bv
	case String:
		bv, ok := b.(String)
		return ok && av == bv
	case Int:
		bv, ok := b.(Int)
		if !ok {
			return false
		}
		if av.V == nil || bv.V == nil {
			return av.V == bv.V
		}
		return av.V.Cmp(bv.V) == 0
	case List:
		bv, ok := b.(List)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !Equal(av[i], bv[i]) {
				return false
			}
		}
		return true
	case Tuple:
		bv, ok := b.(Tuple)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !Equal(av[i], bv[i]) {
				return false
			}
		}
		return true
	case Set:
		bv, ok := b.(Set)
		if !ok {
			return false
		}
		return setEqual([]Value(av), []Value(bv))
	case Map:
		bv, ok := b.(Map)
		if !ok || len(av) != len(bv) {
			return false
		}
		used := make([]bool, len(bv))
	outer:
		for _, e := range av {
			for j, f := range bv {
				if !used[j] && Equal(e.Key, f.Key) && Equal(e.Value, f.Value) {
					used[j] = true
					continue outer
				}
			}
			return false
		}
		return true
	case Record:
		bv, ok := b.(Record)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			w, ok := bv[k]
			if !ok || !Equal(v, w) {
				return false
			}
		}
		return true
	case Variant:
		bv, ok := b.(Variant)
		if !ok || av.Tag != bv.Tag {
			return false
		}
		if av.Value == nil || bv.Value == nil {
			return av.Value == nil && bv.Value == nil
		}
		return Equal(av.Value, bv.Value)
	case Unserializable:
		bv, ok := b.(Unserializable)
		return ok && av == bv
	default:
		return false
	}
}

// setEqual compares two value lists as sets: order and duplicates in
// either list are ignored.
func setEqual(a, b []Value) bool {
	contains := func(xs []Value, v Value) bool {
		for _, x := range xs {
			if Equal(x, v) {
				return true
			}
		}
		return false
	}
	for _, v := range a {
		if !contains(b, v) {
			return false
		}
	}
	for _, w := range b {
		if !contains(a, w) {
			return false
		}
	}
	return true
}

// Format renders v exactly as its String method does.
func Format(v Value) string {
	if v == nil {
		return "<nil>"
	}
	return v.String()
}

// typeName returns a short name for the concrete type of v.
func typeName(v Value) string {
	switch v.(type) {
	case Bool:
		return "bool"
	case String:
		return "string"
	case Int:
		return "int"
	case List:
		return "list"
	case Set:
		return "set"
	case Tuple:
		return "tuple"
	case Map:
		return "map"
	case Record:
		return "record"
	case Variant:
		return "variant"
	case Unserializable:
		return "unserializable"
	default:
		return fmt.Sprintf("%T", v)
	}
}

// TypeName returns a short name for the concrete type of v.
func TypeName(v Value) string { return typeName(v) }
