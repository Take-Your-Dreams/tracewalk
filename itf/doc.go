// Package itf parses and renders Quint ITF (Informal Trace Format) traces.
//
// A trace is a JSON document with a top-level "vars" list and a "states"
// list; each state maps every variable name to its value in that state.
// Values may be booleans, strings, arbitrary-precision integers, and the
// ITF collection forms {"#set":[...]}, {"#tup":[...]},
// {"#map":[[k,v],...]} and {"#bigint":"<decimal>"}, plus records (plain
// JSON objects) and variants ({"tag":...,"value":...}).
//
// Traces produced with `quint run --mbt` carry two extra per-state fields:
// "mbt::actionTaken" naming the action that produced the state and
// "mbt::nondetPicks" holding the nondeterministic choices made for it.
// Parse lifts both out of the state values into State.Action and
// State.Picks, so the remaining values are exactly the model's variables.
//
// Parse and ParseBytes decode integers through math/big.Int and never
// through float64, so integers beyond 2^53 round-trip exactly. Marshal
// renders values back to ITF JSON: small integers as plain numbers and
// larger ones as {"#bigint":"..."}.
package itf
