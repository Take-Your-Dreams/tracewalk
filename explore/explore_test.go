package explore_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Take-Your-Dreams/tracewalk/explore"
)

// qop is one operation on the seeded-bug bounded queue.
type qop string

const (
	opPush  qop = "Push"
	opPop   qop = "Pop"
	opReset qop = "Reset"
)

// queueState is the bounded queue: its contents plus the operation history
// that built it, so the seeded invariant can name the exact sequence.
type queueState struct {
	items []int
	seq   []qop
}

// assertInvariant panics on the one seeded-bug sequence: Push, Push, Pop.
//go:noinline
func assertInvariant(s queueState) {
	if len(s.seq) == 3 && s.seq[0] == opPush && s.seq[1] == opPush && s.seq[2] == opPop {
		panic("seeded bug: Push Push Pop broke the queue invariant")
	}
}

// queueHash hashes queue contents only, so histories reaching the same
// contents prune against each other.
func queueHash(s queueState) uint64 {
	h := uint64(1469598103934665603)
	for _, v := range s.items {
		h ^= uint64(v + 1)
		h *= 1099511628211
	}
	h ^= uint64(len(s.items) + 1000)
	return h
}

// seededBugConfig is the bounded-queue model of TestSeededBug and
// ExampleRun: capacity two, operations in Push/Pop/Reset order.
func seededBugConfig(maxDepth int) explore.Config[queueState, qop] {
	return explore.Config[queueState, qop]{
		Init: func() queueState { return queueState{} },
		Ops:  func(queueState) []qop { return []qop{opPush, opPop, opReset} },
		Apply: func(s queueState, op qop) queueState {
			next := queueState{items: append([]int(nil), s.items...), seq: append([]qop(nil), s.seq...)}
			switch op {
			case opPush:
				if len(next.items) < 2 {
					next.items = append(next.items, len(next.items)+1)
				}
			case opPop:
				if len(next.items) > 0 {
					next.items = next.items[1:]
				}
			case opReset:
				next.items = nil
			}
			next.seq = append(next.seq, op)
			assertInvariant(next)
			return next
		},
		Hash:     queueHash,
		MaxDepth: maxDepth,
	}
}

// bruteForceBug enumerates operation sequences shortest-first (ties in Ops
// order), replays each from the initial state, and returns the first
// sequence whose replay panics.
func bruteForceBug(t *testing.T, cfg explore.Config[queueState, qop]) []qop {
	t.Helper()
	ops := cfg.Ops(cfg.Init())
	replay := func(seq []qop) (panicked bool) {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		s := cfg.Init()
		for _, op := range seq {
			s = cfg.Apply(s, op)
		}
		return false
	}
	var search func(prefix []qop, depth int) []qop
	search = func(prefix []qop, depth int) []qop {
		if len(prefix) == depth {
			if replay(prefix) {
				return append([]qop(nil), prefix...)
			}
			return nil
		}
		for _, op := range ops {
			if got := search(append(prefix, op), depth); got != nil {
				return got
			}
		}
		return nil
	}
	for depth := 0; depth <= cfg.MaxDepth; depth++ {
		if got := search(nil, depth); got != nil {
			return got
		}
	}
	return nil
}

func TestSeededBug(t *testing.T) {
	cfg := seededBugConfig(4)
	res := explore.Run(cfg)
	if res.Failure == nil {
		t.Fatal("Run: no failure, want the seeded Push Push Pop bug")
	}
	want := []qop{opPush, opPush, opPop}
	if !reflect.DeepEqual(res.Failure.Ops, want) {
		t.Errorf("Failure.Ops = %v, want %v", res.Failure.Ops, want)
	}
	if got := bruteForceBug(t, cfg); !reflect.DeepEqual(res.Failure.Ops, got) {
		t.Errorf("Failure.Ops = %v, brute-force shortest = %v", res.Failure.Ops, got)
	}
	if !strings.Contains(res.Failure.Stack, "assertInvariant") {
		t.Errorf("Failure.Stack does not mention assertInvariant:\n%s", res.Failure.Stack)
	}
	if fmt.Sprint(res.Failure.Panic) == "" {
		t.Error("Failure.Panic is empty")
	}
}

// incConfig is the commuting counter model of the pruning tests: three
// increments hashed by value, so permutations of distinct counts collapse.
func incConfig(hash func([3]int) uint64, maxDepth int) explore.Config[[3]int, string] {
	return explore.Config[[3]int, string]{
		Init: func() [3]int { return [3]int{} },
		Ops:  func([3]int) []string { return []string{"IncA", "IncB", "IncC"} },
		Apply: func(s [3]int, op string) [3]int {
			switch op {
			case "IncA":
				s[0]++
			case "IncB":
				s[1]++
			case "IncC":
				s[2]++
			}
			return s
		},
		Hash:     hash,
		MaxDepth: maxDepth,
	}
}

func valueHash(s [3]int) uint64 {
	return uint64(s[0])<<40 | uint64(s[1])<<20 | uint64(s[2])
}

// binom3 is C(k+3, 3): the number of value-distinct states within MaxDepth k
// of the commuting increments.
func binom3(k int) int { return (k + 3) * (k + 2) * (k + 1) / 6 }

func TestPruning(t *testing.T) {
	const k = 4
	res := explore.Run(incConfig(valueHash, k))
	if res.Failure != nil {
		t.Fatalf("Run: unexpected failure %+v", res.Failure)
	}
	if want := binom3(k); res.StatesVisited != want {
		t.Errorf("StatesVisited = %d, want C(%d+3,3) = %d", res.StatesVisited, k, want)
	}
	if res.StatesPruned == 0 {
		t.Error("StatesPruned = 0, want > 0: revisits were not pruned")
	}
	naive := 0
	for i, pow := 0, 1; i <= k; i, pow = i+1, pow*3 {
		naive += pow
	}
	if res.StatesVisited >= naive {
		t.Errorf("StatesVisited = %d, want far below naive %d", res.StatesVisited, naive)
	}
}

func TestPruningControl(t *testing.T) {
	const k = 3
	calls := 0
	unique := func([3]int) uint64 {
		calls++
		return uint64(calls)
	}
	res := explore.Run(incConfig(unique, k))
	if res.Failure != nil {
		t.Fatalf("Run: unexpected failure %+v", res.Failure)
	}
	naive := 0
	for i, pow := 0, 1; i <= k; i, pow = i+1, pow*3 {
		naive += pow
	}
	if res.StatesVisited != naive {
		t.Errorf("StatesVisited = %d, want full naive tree %d", res.StatesVisited, naive)
	}
	if res.StatesPruned != 0 {
		t.Errorf("StatesPruned = %d, want 0 with a unique-per-call hash", res.StatesPruned)
	}
}

func TestNoBug(t *testing.T) {
	cfg := explore.Config[int, string]{
		Init:     func() int { return 0 },
		Ops:      func(int) []string { return []string{"Inc"} },
		Apply:    func(s int, _ string) int { return s + 1 },
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 5,
	}
	res := explore.Run(cfg)
	if res.Failure != nil {
		t.Fatalf("Run: unexpected failure %+v", res.Failure)
	}
	if res.StatesVisited != 6 {
		t.Errorf("StatesVisited = %d, want 6 (depths 0..5)", res.StatesVisited)
	}
	if res.StatesPruned != 0 {
		t.Errorf("StatesPruned = %d, want 0", res.StatesPruned)
	}
}

func TestMaxDepthRespected(t *testing.T) {
	opsCalls := 0
	cfg := explore.Config[int, string]{
		Init: func() int { return 0 },
		Ops: func(int) []string {
			opsCalls++
			return []string{"Inc"}
		},
		Apply:    func(s int, _ string) int { return s + 1 },
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 3,
	}
	res := explore.Run(cfg)
	if res.Failure != nil {
		t.Fatalf("Run: unexpected failure %+v", res.Failure)
	}
	if res.StatesVisited != 4 {
		t.Errorf("StatesVisited = %d, want 4 (depths 0..3)", res.StatesVisited)
	}
	if opsCalls != 3 {
		t.Errorf("Ops called %d times, want 3: depth-MaxDepth states must not expand", opsCalls)
	}
}

func TestMaxDepthZero(t *testing.T) {
	opsCalls, applyCalls := 0, 0
	cfg := explore.Config[int, string]{
		Init: func() int { return 0 },
		Ops: func(int) []string {
			opsCalls++
			return []string{"Inc"}
		},
		Apply: func(s int, _ string) int {
			applyCalls++
			return s + 1
		},
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 0,
	}
	res := explore.Run(cfg)
	if res.Failure != nil {
		t.Fatalf("Run: unexpected failure %+v", res.Failure)
	}
	if res.StatesVisited != 1 {
		t.Errorf("StatesVisited = %d, want 1 (initial state only)", res.StatesVisited)
	}
	if opsCalls != 0 || applyCalls != 0 {
		t.Errorf("Ops/Apply called %d/%d times, want 0/0 at MaxDepth 0", opsCalls, applyCalls)
	}
}

func TestInitPanic(t *testing.T) {
	cfg := explore.Config[int, string]{
		Init:     func() int { panic("init boom") },
		Ops:      func(int) []string { return []string{"Inc"} },
		Apply:    func(s int, _ string) int { return s + 1 },
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 2,
	}
	res := explore.Run(cfg)
	if res.Failure == nil {
		t.Fatal("Run: no failure, want the Init panic")
	}
	if len(res.Failure.Ops) != 0 {
		t.Errorf("Failure.Ops = %v, want empty when Init panics", res.Failure.Ops)
	}
	if res.Failure.Panic != "init boom" {
		t.Errorf("Failure.Panic = %v, want %q", res.Failure.Panic, "init boom")
	}
}

func TestOpsPanic(t *testing.T) {
	cfg := explore.Config[int, string]{
		Init:     func() int { return 0 },
		Ops:      func(int) []string { panic("ops boom") },
		Apply:    func(s int, _ string) int { return s + 1 },
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 2,
	}
	res := explore.Run(cfg)
	if res.Failure == nil {
		t.Fatal("Run: no failure, want the Ops panic")
	}
	if len(res.Failure.Ops) != 0 {
		t.Errorf("Failure.Ops = %v, want the bare prefix (empty)", res.Failure.Ops)
	}
	if res.Failure.Panic != "ops boom" {
		t.Errorf("Failure.Panic = %v, want %q", res.Failure.Panic, "ops boom")
	}
}

func TestHashPanic(t *testing.T) {
	cfg := explore.Config[int, string]{
		Init: func() int { return 0 },
		Ops:  func(int) []string { return []string{"Inc"} },
		Apply: func(s int, _ string) int { return s + 1 },
		Hash: func(s int) uint64 {
			if s == 1 {
				panic("hash boom")
			}
			return uint64(s)
		},
		MaxDepth: 3,
	}
	res := explore.Run(cfg)
	if res.Failure == nil {
		t.Fatal("Run: no failure, want the Hash panic")
	}
	if want := []string{"Inc"}; !reflect.DeepEqual(res.Failure.Ops, want) {
		t.Errorf("Failure.Ops = %v, want %v (prefix plus the applied op)", res.Failure.Ops, want)
	}
	if res.Failure.Panic != "hash boom" {
		t.Errorf("Failure.Panic = %v, want %q", res.Failure.Panic, "hash boom")
	}
}

func mustPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: Run did not panic", name)
		}
	}()
	fn()
}

func TestNilConfigPanics(t *testing.T) {
	base := explore.Config[int, string]{
		Init:     func() int { return 0 },
		Ops:      func(int) []string { return []string{"Inc"} },
		Apply:    func(s int, _ string) int { return s + 1 },
		Hash:     func(s int) uint64 { return uint64(s) },
		MaxDepth: 1,
	}
	cases := []struct {
		name   string
		mutate func(*explore.Config[int, string])
	}{
		{"nil Init", func(c *explore.Config[int, string]) { c.Init = nil }},
		{"nil Ops", func(c *explore.Config[int, string]) { c.Ops = nil }},
		{"nil Apply", func(c *explore.Config[int, string]) { c.Apply = nil }},
		{"nil Hash", func(c *explore.Config[int, string]) { c.Hash = nil }},
		{"negative MaxDepth", func(c *explore.Config[int, string]) { c.MaxDepth = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			mustPanic(t, tc.name, func() { explore.Run(cfg) })
		})
	}
}
