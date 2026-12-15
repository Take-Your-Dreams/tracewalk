// Package replay replays a Quint ITF trace against a Go implementation.
//
// Run takes a parsed itf.Trace and a Config mapping each traced action
// name to a Go function. The state starts at Config.Init, is compared
// with the trace's first state, and then each subsequent trace state is
// produced by invoking the action named in that state's --mbt metadata
// with the state's nondet picks. After every step the implementation
// state (via Config.Observe) is compared with the model state; the first
// divergence is reported with the step, the action, the differing
// variables, and a listing of the trace up to that step.
//
// Configuration mistakes (missing functions, a trace without --mbt
// metadata, an action with no mapping) are reported as ConfigError and
// run nothing. Action and Observe functions may return errors and may
// panic; panics are recovered and reported as divergences.
package replay
