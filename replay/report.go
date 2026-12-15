package replay

import (
	"fmt"
	"strings"
)

// String renders the divergence deterministically: the diverging step and
// action, then either the error or the sorted variable diffs, then the
// trace up to the diverging step.
func (d *Divergence) String() string {
	if d == nil {
		return "<no divergence>"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "divergence at step %d (%s): %s\n", d.Step, d.Action, d.Kind)
	if d.Err != nil {
		fmt.Fprintf(&b, "error: %v\n", d.Err)
	}
	for _, diff := range d.Diffs {
		fmt.Fprintf(&b, "var %s: expected %s, actual %s\n", diff.Var, diff.Expected, diff.Actual)
	}
	if len(d.Trace) > 0 {
		b.WriteString("trace:\n")
		for _, line := range d.Trace {
			b.WriteString("  " + line + "\n")
		}
	}
	if d.Stack != "" {
		b.WriteString("stack:\n")
		b.WriteString(d.Stack)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Report is an alias for String, for call sites that read better with it.
func (d *Divergence) Report() string { return d.String() }
