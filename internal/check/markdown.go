package check

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/whatDeepak/behaviordiff/internal/facts"
)

const (
	maxPerType = 15    // per list, so one noisy type cannot push another out of the report
	maxValue   = 500   // bytes of one value
	maxBytes   = 55000 // GitHub rejects comments over 65536 characters
	maxReasons = 20
)

// clean makes a string safe for one line of an indented code block. Fact values and test paths are
// chosen by the package under test and the report may be posted as a PR comment, so nothing may add a
// line or hide text.
func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= maxValue {
			b.WriteString(" ...(truncated, see report.json)")
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
		}
	}
	return b.String()
}

func isDomain(f facts.Fact) int {
	if f.Type == facts.DNSQuery && strings.HasPrefix(f.Value, "*.") {
		return 1
	}
	return 0
}

func list(b *strings.Builder, title string, fs []facts.Fact) {
	if len(fs) == 0 {
		return
	}
	fmt.Fprintf(b, "\n### %s (%d)\n\n", title, len(fs))
	shown, listed := map[string]int{}, 0
	// Domains first: they stand for names too changeable to list, and names sorting before them must
	// not use up the list.
	fs = slices.Clone(fs)
	slices.SortStableFunc(fs, func(a, b facts.Fact) int { return isDomain(b) - isDomain(a) })
	for _, f := range fs {
		if shown[f.Type] < maxPerType && b.Len() < maxBytes {
			value := clean(f.Value)
			switch f.Phase {
			case facts.PhaseInstall:
				value += "  (install script)"
			case facts.PhaseLoad:
				value += "  (on load)"
			}
			fmt.Fprintf(b, "    %-30s %s\n", f.Type, value)
			shown[f.Type]++
			listed++
		}
	}
	if listed < len(fs) {
		fmt.Fprintf(b, "    ...and %d more, see report.json\n", len(fs)-listed)
	}
}

// coverage says how much of the change the tests reached. Package names come from the lockfile.
func coverage(b *strings.Builder, c Coverage) {
	switch {
	case c.Unknown:
		b.WriteString("\nCould not tell which packages changed.\n")
		return
	case len(c.Changed) > 0:
		fmt.Fprintf(b, "\nThe tests opened files in %d of %d changed package(s).\n", len(c.Opened), len(c.Changed))
	case c.Removed > 0:
		b.WriteString("\nThe change only removes packages; there is no new code to run.\n")
		return
	default:
		b.WriteString("\nNo package changed.\n")
		return
	}
	if len(c.Loaded) > 0 {
		fmt.Fprintf(b, "\n%d more were loaded directly, not by the tests: how they behave when used was not seen.\n", len(c.Loaded))
	}
	var missed []string
	for _, k := range c.Changed {
		if !slices.Contains(c.Opened, k) && !slices.Contains(c.Loaded, k) {
			missed = append(missed, k)
		}
	}
	if len(missed) == 0 {
		return
	}
	fmt.Fprintf(b, "\n### Changed packages not opened (%d)\n\n", len(missed))
	for i, k := range missed {
		if i == maxPerType {
			fmt.Fprintf(b, "    ...and %d more, see report.json\n", len(missed)-maxPerType)
			break
		}
		fmt.Fprintf(b, "    %s\n", clean(k))
	}
}

// Markdown renders the report as a PR comment.
func Markdown(r Report) string {
	var b strings.Builder
	b.WriteString("## behaviordiff\n\n")
	switch {
	case len(r.Added) > 0:
		fmt.Fprintf(&b, "**The new lockfile added %d behavior(s).**\n", len(r.Added))
	case len(r.Reasons) > 0:
		b.WriteString("**Inconclusive.** Nothing added was found, but not every run could be fully checked, so this is not a clean result.\n")
	case r.Coverage.Unknown:
		b.WriteString("**Inconclusive.** Could not tell which packages changed (a lockfile is not version 2 or 3 with a `packages` map), so this is not a clean result.\n")
	case r.Inconclusive:
		fmt.Fprintf(&b, "**Inconclusive.** The tests never opened a file in any of the %d changed package(s), so this is not a clean result.\n", len(r.Coverage.Changed))
	default:
		if len(r.Coverage.Loaded) > 0 {
			b.WriteString("**No added behavior** in what the tests and loading the packages exercised.\n")
		} else {
			b.WriteString("**No added behavior** in what the tests exercised.\n")
		}
	}
	coverage(&b, r.Coverage)
	if r.TestsFailed != "" {
		fmt.Fprintf(&b, "\n%s\n", clean(r.TestsFailed))
	}
	list(&b, "Added: in every new run, in no old run", r.Added)
	if len(r.Reasons) > 0 {
		fmt.Fprintf(&b, "\n### Runs that could not be fully checked (%d)\n\n", len(r.Reasons))
		for i, s := range r.Reasons {
			if i == maxReasons {
				fmt.Fprintf(&b, "    ...and %d more, see report.json\n", len(r.Reasons)-maxReasons)
				break
			}
			fmt.Fprintf(&b, "    %s\n", clean(s))
		}
		if r.Jobs > 1 {
			b.WriteString("\nParallel runs can make time-sensitive tests fail. Try `--jobs 1`.\n")
		}
	}
	if len(r.Warnings) > 0 {
		fmt.Fprintf(&b, "\n### Install scripts that failed before and after (%d)\n\n", len(r.Warnings))
		b.WriteString("Neither these packages nor any package whose files their scripts opened changed. What the scripts would have done after failing was not seen.\n\n")
		for i, s := range r.Warnings {
			if i == maxReasons {
				fmt.Fprintf(&b, "    ...and %d more, see report.json\n", len(r.Warnings)-maxReasons)
				break
			}
			fmt.Fprintf(&b, "    %s\n", clean(s))
		}
	}
	list(&b, "Removed (informational)", r.Removed)
	list(&b, "Only in some old runs (not flagged)", r.UnstableOld)
	list(&b, "Only in some new runs (not flagged)", r.UnstableNew)

	if len(r.Retried) > 0 {
		fmt.Fprintf(&b, "\n%d run(s) whose tests failed were replaced. Those of the new dependencies did nothing that no passing run did.", len(r.Retried))
	}
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(&b, "\n%d run(s) that failed more tests than most were left out, and not replaced. Those of the new dependencies did nothing that no kept run did.", len(r.LeftOut))
	}
	if r.Runs < r.RunsAsked {
		fmt.Fprintf(&b, "\nStopped after %d of %d runs per side: nothing new was seen.", r.Runs, r.RunsAsked)
	}
	fmt.Fprintf(&b, "\n%d run(s) per side, %d at a time.", r.Runs, r.Jobs)
	if max(r.Runs, r.RunsAsked) < 5 {
		b.WriteString(" Fewer than 5 runs per side has not been measured.")
	}
	b.WriteString("\n\nLimits: only what the tests exercise is seen; writes under the workspace are ignored, " +
		"and under `/tmp` a name that differs from run to run is not flagged; " +
		"versions in process arguments are not compared. This is a behavior diff, not a malware verdict.\n")
	return b.String()
}
