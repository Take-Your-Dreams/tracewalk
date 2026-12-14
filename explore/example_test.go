package explore_test

import (
	"fmt"
	"strings"

	"github.com/Take-Your-Dreams/tracewalk/explore"
)

// ExampleRun explores the seeded-bug bounded queue and prints the shortest
// failing operation sequence with whether the captured stack names the
// invariant that panicked.
func ExampleRun() {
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
	// Output:
	// ops: Push Push Pop
	// stack mentions assertInvariant: true
}
