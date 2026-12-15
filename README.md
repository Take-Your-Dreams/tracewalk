# tracewalk

`tracewalk` finds bugs in stateful Go code by exploring operation sequences
breadth-first and reporting the shortest sequence that makes a callback
panic, together with the panic value and the stack trace captured inside
the panicking callback.

The `explore` package is the first piece: define a state space with a
`Config` (initial state, applicable operations, a transition function, and
a `uint64` hash), call `Run`, and get back either a clean bill of health
with visit/prune counts or a `Failure` holding the minimal failing
operation sequence.

Two more packages cover the other half of model-based testing: `itf`
parses traces produced by the Quint model checker (`quint run --out-itf
--mbt`), and `replay` replays such a trace against a Go implementation,
comparing model and implementation state after every step and reporting
the exact diverging step.

## Install

```sh
go get github.com/Take-Your-Dreams/tracewalk
```

Requires Go 1.22 or newer. Standard library only.

## Worked example

A bounded queue whose invariant breaks on one specific sequence —
`Push, Push, Pop` — is found automatically; breadth-first order makes the
reported sequence a shortest counterexample:

```go
package main

import (
	"fmt"
	"strings"

	"github.com/Take-Your-Dreams/tracewalk/explore"
)

func main() {
	res := explore.Run(seededBugConfig(4))
	if res.Failure == nil {
		fmt.Println("no failure found")
		return
	}
	names := make([]string, len(res.Failure.Ops))
	for i, op := range res.Failure.Ops {
		names[i] = string(op)
	}
	fmt.Printf("ops: %s\n", strings.Join(names, " "))
	fmt.Printf("stack mentions assertInvariant: %t\n", strings.Contains(res.Failure.Stack, "assertInvariant"))
}
```

Output:

```
ops: Push Push Pop
stack mentions assertInvariant: true
```

This is `ExampleRun` from `explore/example_test.go`, run with
`go test ./...` as part of the test suite.

## Hashing and pruning

Exploration deduplicates states by their `uint64` hash (the initial
state's hash included): a successor whose hash was already seen is pruned
and never expanded, which collapses permutations of commuting operations
into one visit. A hash collision therefore silently prunes a distinct
state — the hash is the caller's responsibility, and a weak hash can hide
bugs. Hash states by value (everything that can differ going forward),
not by identity.

## ITF traces

`itf.Parse` and `itf.ParseBytes` decode Quint ITF traces into a `Trace`
(`Vars`, `Params`, `Loop`, `States`). Values are a sealed sum type —
`Bool`, `String`, `Int`, `List`, `Set`, `Tuple`, `Map`, `Record`,
`Variant`, `Unserializable` — compared structurally by `itf.Equal`
(sets and maps compare irrespective of member order). Integers always go
through `math/big.Int`, never `float64`, so values beyond 2^53
round-trip exactly; `itf.Marshal` writes small integers as plain numbers
and larger ones as `{"#bigint":"..."}`.

With `--mbt`, every state carries `mbt::actionTaken` (the action that
produced the state) and `mbt::nondetPicks` (the nondeterministic choices,
wrapped in Quint `Some`/`None` variants). The parser lifts both into
`State.Action`/`HasAction`/`State.Picks` and keeps them out of
`State.Values`. `itf/testdata/bank.itf.json` is a genuine Quint 0.35.0
fixture; `itf/testdata/README.md` records how to regenerate it.

```go
package main

import (
	"fmt"

	"github.com/Take-Your-Dreams/tracewalk/itf"
)

func main() {
	src := []byte(`{
		"vars": ["x", "mbt::actionTaken"],
		"states": [
			{"#meta": {"index": 0}, "x": {"#bigint": "9007199254740993"}, "mbt::actionTaken": "init"},
			{"#meta": {"index": 1}, "x": {"#bigint": "9007199254740995"}, "mbt::actionTaken": "inc"}
		]
	}`)
	tr, err := itf.ParseBytes(src)
	if err != nil {
		panic(err)
	}
	fmt.Println("vars:", tr.Vars)
	fmt.Println("has mbt:", tr.HasMBT())
	for _, s := range tr.States {
		fmt.Printf("state %d (%s): x = %s\n", s.Index, s.Action, s.Values["x"])
	}
}
```

Output:

```
vars: [x]
has mbt: true
state 0 (init): x = 9007199254740993
state 1 (inc): x = 9007199254740995
```

This is `ExampleParseBytes` from `itf/example_test.go`.

## Replay

`replay.Run` takes a parsed trace and a `Config{Init, Actions, Observe}`:
`Actions` maps each traced action name to a Go function receiving the
state and the step's nondet picks, and `Observe` renders the
implementation state as model variables. The initial state is created by
`Init` and compared first; after every action the observed state is
compared with the model state. The first divergence reports the step,
the action, the differing variables, and the trace up to that step.
Configuration problems (a trace without `--mbt` metadata, an action with
no mapping, nil functions) come back as `ConfigError` and run nothing;
panics are recovered and reported as divergences.

Replaying the committed bank fixture with a correct implementation
matches all 13 states; a version whose `deposit` forgets to update
`accumulated` for bob diverges at exactly step 3 — the first bob
deposit (`ExampleRun_broken` in `replay/example_test.go`):

```
divergence at step 3 (deposit): mismatch
var accumulated: expected 4, actual 3
trace:
  step 0: init
  step 1: interest
  step 2: deposit
  step 3: deposit
```

## License

MIT. See `LICENSE`.
