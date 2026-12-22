package check

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"behaviordiff/internal/facts"
)

const (
	maxListed = 100
	maxValue  = 500
)

// clean makes a string safe for one line of an indented code block. Fact values and test paths are
// chosen by the package under test and the report may be posted as a PR comment, so nothing may add a
// line or hide text.
func clean(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == maxValue {
			b.WriteString(" ...(truncated, see report.json)")
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
		}
		n++
	}
	return b.String()
}

func list(b *strings.Builder, title string, fs []facts.Fact) {
	if len(fs) == 0 {
		return
	}
	fmt.Fprintf(b, "\n### %s (%d)\n\n", title, len(fs))
	for i, f := range fs {
		if i == maxListed {
			fmt.Fprintf(b, "    ...and %d more, see report.json\n", len(fs)-maxListed)
			break
		}
		fmt.Fprintf(b, "    %-30s %s\n", f.Type, clean(f.Value))
	}
}

// Markdown renders the report as a PR comment.
func Markdown(r Report) string {
	var b strings.Builder
	b.WriteString("## behaviordiff\n\n")
	switch {
	case len(r.Added) > 0:
		fmt.Fprintf(&b, "**The new lockfile added %d behavior(s).**\n", len(r.Added))
	case r.Inconclusive:
		b.WriteString("**Inconclusive.** Nothing added was found, but not every test run succeeded, so this is not a clean result.\n")
	default:
		b.WriteString("**No added behavior** in what the tests exercised.\n")
	}
	list(&b, "Added: in every new run, in no old run", r.Added)
	if r.Inconclusive {
		fmt.Fprintf(&b, "\n### Runs that failed or timed out (%d)\n\n", len(r.Reasons))
		for _, s := range r.Reasons {
			fmt.Fprintf(&b, "    %s\n", clean(s))
		}
		if r.Jobs > 1 {
			b.WriteString("\nParallel runs can make time-sensitive tests fail. Try `--jobs 1`.\n")
		}
	}
	list(&b, "Removed (informational)", r.Removed)
	list(&b, "Only in some old runs (not flagged)", r.UnstableOld)
	list(&b, "Only in some new runs (not flagged)", r.UnstableNew)

	fmt.Fprintf(&b, "\n%d run(s) per side, %d at a time.", r.Runs, r.Jobs)
	if r.Runs < 5 {
		b.WriteString(" Fewer than 5 runs per side has not been measured.")
	}
	b.WriteString("\n\nLimits: only what the tests exercise is seen; writes under the workspace and `/tmp` are ignored; " +
		"versions in process arguments are not compared. This is a behavior diff, not a malware verdict.\n")
	return b.String()
}
