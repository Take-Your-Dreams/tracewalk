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

## License

MIT. See `LICENSE`.
