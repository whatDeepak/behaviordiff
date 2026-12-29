package facts

import (
	"regexp"
	"sort"
	"strings"
)

// Normalization rules. Each one is justified in docs/decisions.md with the example behind it.
// v0: tmp names, canary tokens, timestamps, hex runs, long numbers.
// v1 (Day 7 iteration): semver strings and the order of --conditions in exec argv.
// pnpmName matches part of a pnpm folder name.
const pnpmName = "[^/\\s\"':;|&$`()<>]+"

var (
	reTmp    = regexp.MustCompile(`/tmp/[^/\s"']+`)
	reCanary = regexp.MustCompile(`CANARY-[0-9a-f]{24}`)
	reHex    = regexp.MustCompile(`[0-9a-f]{12,}`)
	reNpmLog = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T[\d_.:-]+Z?`)
	reNum    = regexp.MustCompile(`\b\d{4,}\b`)
	reVer    = regexp.MustCompile(`\b\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?\b`)
	// The folder pnpm installs one package in, named name@version: no shell syntax, so that code
	// written in its place stays visible. The package's own path follows it.
	rePnpm = regexp.MustCompile("(/\\.pnpm/)" + pnpmName + "@" + pnpmName + "(/node_modules)([/:;\\s\"']|$)")
)

// Norm applies the string rules to one argument or path.
func Norm(s string) string {
	return normKeepTmp(reTmp.ReplaceAllString(s, "/tmp/<tmp>"))
}

// normKeepTmp is Norm without the /tmp rule, for a file written under /tmp: with it, a new file
// there would cancel out against any file the old side wrote.
func normKeepTmp(s string) string {
	s = reCanary.ReplaceAllString(s, "CANARY-<tok>")
	s = reNpmLog.ReplaceAllString(s, "<ts>")
	s = reHex.ReplaceAllString(s, "<hex>")
	s = reNum.ReplaceAllString(s, "<n>")
	return s
}

const condMark = "\x00conditions"

// NormArgs normalizes the argv of an exec fact (argv[1:]). On top of Norm it replaces semver
// strings with <ver>, hides the names of pnpm's package folders and sorts repeated --conditions flags, which Node tools emit in varying order.
func NormArgs(args []string) []string {
	var out, conds []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "--conditions" || a == "-C") && i+1 < len(args):
			conds = append(conds, args[i+1])
			i++
			if len(conds) == 1 {
				out = append(out, condMark)
			}
		case strings.HasPrefix(a, "--conditions="):
			conds = append(conds, strings.TrimPrefix(a, "--conditions="))
			if len(conds) == 1 {
				out = append(out, condMark)
			}
		default:
			a = rePnpm.ReplaceAllString(a, "${1}<folder>${2}${3}")
			out = append(out, Norm(reVer.ReplaceAllString(a, "<ver>")))
		}
	}
	if len(conds) == 0 {
		return out
	}
	sort.Strings(conds)
	var flags []string
	for _, c := range conds {
		flags = append(flags, "--conditions", c)
	}
	res := make([]string, 0, len(out)+len(flags))
	for _, a := range out {
		if a == condMark {
			res = append(res, flags...)
		} else {
			res = append(res, a)
		}
	}
	return res
}
