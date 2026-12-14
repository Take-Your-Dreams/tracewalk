// Package explore searches operation sequences breadth-first for a panic.
//
// Run explores the state space defined by a Config: it starts from Init,
// repeatedly applies Ops to a state, and checks every successor by running
// Apply under a recover guard. The first callback that panics ends the
// search and is reported as a Failure carrying the operation sequence that
// reached it and the stack trace inside the panicking callback.
//
// Exploration is breadth-first, so the reported sequence is a shortest
// failing sequence; ties break by the order Ops returns operations, which
// makes the result deterministic for a deterministic Config. States are
// deduplicated by their uint64 Hash (the initial state's hash included):
// a successor whose hash was already seen is counted as pruned and never
// enqueued. That pruning is only as sound as the caller's Hash: a hash
// collision silently prunes a distinct state, and that is the caller's
// responsibility.
package explore

import "runtime/debug"

// Config defines a state space to explore. All callbacks are required and
// are invoked only by Run, under a panic guard: a panic in any of them is
// reported as a Failure rather than propagating.
type Config[S, O any] struct {
	// Init returns the initial state.
	Init func() S
	// Ops returns the operations applicable in state. It is not called on
	// states at depth MaxDepth.
	Ops func(S) []O
	// Apply returns the state reached by applying op in state.
	Apply func(S, O) S
	// Hash returns the deduplication hash of a state. Two states with the
	// same hash are treated as the same state.
	Hash func(S) uint64
	// MaxDepth bounds the search: operation sequences longer than MaxDepth
	// are never generated. MaxDepth 0 explores only the initial state.
	MaxDepth int
}

// Failure is a panic found during exploration: Panic is the recovered value
// and Stack the trace captured inside the deferred recover, so it contains
// the panicking callback's frames.
type Failure[O any] struct {
	// Ops is the operation sequence that reached the panic: the prefix is
	// the sequence that built the current state, plus the operation being
	// applied when Apply panicked. It is empty when Init panicked and the
	// bare prefix when Ops or Hash panicked.
	Ops []O
	// Panic is the recovered panic value.
	Panic any
	// Stack is the goroutine stack trace at the moment of the panic.
	Stack string
}

// Result is the outcome of a Run.
type Result[O any] struct {
	// Failure is non-nil when a callback panicked; Run stops at the first
	// panic.
	Failure *Failure[O]
	// StatesVisited counts the distinct states enqueued, including the
	// initial state.
	StatesVisited int
	// StatesPruned counts successors dropped because their hash was
	// already seen.
	StatesPruned int
}

// node is one queued state with the sequence and depth that reached it.
type node[S, O any] struct {
	state S
	ops   []O
	depth int
}

// Run explores cfg breadth-first up to cfg.MaxDepth operations deep,
// returning the shortest failing operation sequence if any callback
// panics. It panics before invoking any callback when a callback is nil
// or MaxDepth is negative.
func Run[S, O any](cfg Config[S, O]) Result[O] {
	if cfg.Init == nil {
		panic("explore: Config.Init is nil")
	}
	if cfg.Ops == nil {
		panic("explore: Config.Ops is nil")
	}
	if cfg.Apply == nil {
		panic("explore: Config.Apply is nil")
	}
	if cfg.Hash == nil {
		panic("explore: Config.Hash is nil")
	}
	if cfg.MaxDepth < 0 {
		panic("explore: Config.MaxDepth is negative")
	}

	var res Result[O]
	fail := func(ops []O, pan any, stack string) Result[O] {
		res.Failure = &Failure[O]{Ops: ops, Panic: pan, Stack: stack}
		return res
	}

	// Init and its Hash run as one guarded unit: either panicking yields
	// an empty operation sequence.
	initState, pan, stack := guard(func() S { return cfg.Init() })
	if pan != nil {
		return fail(nil, pan, stack)
	}
	initHash, pan, stack := guard(func() uint64 { return cfg.Hash(initState) })
	if pan != nil {
		return fail(nil, pan, stack)
	}

	seen := map[uint64]struct{}{initHash: {}}
	queue := []node[S, O]{{state: initState}}
	res.StatesVisited++

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= cfg.MaxDepth {
			continue
		}
		ops, pan, stack := guard(func() []O { return cfg.Ops(cur.state) })
		if pan != nil {
			return fail(copyOps(cur.ops), pan, stack)
		}
		for _, op := range ops {
			next, pan, stack := guard(func() S { return cfg.Apply(cur.state, op) })
			if pan != nil {
				return fail(appendCopy(cur.ops, op), pan, stack)
			}
			h, pan, stack := guard(func() uint64 { return cfg.Hash(next) })
			if pan != nil {
				return fail(appendCopy(cur.ops, op), pan, stack)
			}
			if _, ok := seen[h]; ok {
				res.StatesPruned++
				continue
			}
			seen[h] = struct{}{}
			res.StatesVisited++
			queue = append(queue, node[S, O]{
				state: next,
				ops:   appendCopy(cur.ops, op),
				depth: cur.depth + 1,
			})
		}
	}
	return res
}

// guard runs fn under a deferred recover. The stack is captured inside the
// deferred function, while the panicking frames are still on the stack, so
// the trace names the code that panicked rather than the recover site.
func guard[T any](fn func() T) (val T, pan any, stack string) {
	defer func() {
		if r := recover(); r != nil {
			pan = r
			stack = string(debug.Stack())
		}
	}()
	val = fn()
	return val, nil, ""
}

// copyOps returns a copy of ops, or nil for an empty sequence.
func copyOps[O any](ops []O) []O {
	if len(ops) == 0 {
		return nil
	}
	out := make([]O, len(ops))
	copy(out, ops)
	return out
}

// appendCopy returns ops plus op without aliasing ops's backing array.
func appendCopy[O any](ops []O, op O) []O {
	out := make([]O, len(ops)+1)
	copy(out, ops)
	out[len(ops)] = op
	return out
}
