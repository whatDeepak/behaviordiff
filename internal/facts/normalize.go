package facts

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Normalization rules. Each one is justified in docs/decisions.md with the example behind it.
// v0: tmp names, canary tokens, timestamps, hex runs, long numbers.
// v1 (Day 7 iteration): semver strings and the order of --conditions in exec argv.
// Later: UUIDs, the folder names of jest's transform cache.
// pnpmName matches part of a pnpm folder name.
const pnpmName = "[^/\\s\"':;|&$`()<>]+"

var (
	reTmp    = regexp.MustCompile(`/tmp/[^/\s"']+`)
	reCanary = regexp.MustCompile(`CANARY-[0-9a-f]{24}`)
	reHex    = regexp.MustCompile(`[0-9a-f]{12,}`)
	reNpmLog = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T[\d_.:-]+Z?`)
	reUUID   = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reNum    = regexp.MustCompile(`\b\d{4,}\b`)
	reVer    = regexp.MustCompile(`\b\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?\b`)
	// A file in jest's transform cache: <cache>/<first two of key>/<source name>_<key>, and what is
	// written next to it. The key is 32 characters of a sha1.
	reJestCache = regexp.MustCompile(`(/jest-transform-cache-[^/]+/)([0-9a-f]{2})(/\w*_([0-9a-f]{32})(?:\.map)?(?:\.\d+)?)$`)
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
	s = hideJestFolder(s)
	s = reCanary.ReplaceAllString(s, "CANARY-<tok>")
	s = reNpmLog.ReplaceAllString(s, "<ts>")
	s = reUUID.ReplaceAllString(s, "<uuid>")
	s = reHex.ReplaceAllString(s, "<hex>")
	s = reNum.ReplaceAllString(s, "<n>")
	return s
}

// hideJestFolder hides the two-character folder of a jest cache file, only where it repeats the
// start of the key in the file's name: it changes whenever the key does.
func hideJestFolder(s string) string {
	m := reJestCache.FindStringSubmatchIndex(s)
	if m == nil || s[m[4]:m[5]] != s[m[8]:m[8]+2] {
		return s
	}
	return s[:m[4]] + "<xx>" + s[m[5]:]
}

// tmpFolders are the temporary folders a trace shows being made under the workspace, where the /tmp
// rule does not reach, longest path first so that one inside another is still found. Only the random
// end of such a name is hidden, and only of a folder seen made.
type tmpFolders []string

// The six characters mkdtemp adds, after at least one of the name's own.
var reTmpName = regexp.MustCompile(`[^/][A-Za-z0-9]{6}$`)

// add records a folder. The random part follows a "-" or has a digit or a capital in it, so that a
// folder such as node_modules keeps its name. Six small letters can be random too.
func (t *tmpFolders) add(dir string) {
	if !reTmpName.MatchString(dir) {
		return
	}
	if dir[len(dir)-7] != '-' && !strings.ContainsAny(dir[len(dir)-6:], "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return
	}
	*t = append(*t, dir)
	slices.SortStableFunc(*t, func(a, b string) int { return len(b) - len(a) })
}

// Where a path may start and end inside an argument. A name is any bytes, so no pattern is built
// from one.
const (
	beforePath = "=:;,\"' \t\n("
	afterPath  = "/:;,\"' \t\n)"
)

func (t tmpFolders) hide(args []string) []string {
	out := slices.Clone(args)
	for i := range out {
		for _, dir := range t {
			out[i] = hideName(out[i], dir)
		}
	}
	return out
}

func hideName(arg, dir string) string {
	var b strings.Builder
	done := 0
	for from := 0; ; {
		at := strings.Index(arg[from:], dir)
		if at < 0 {
			return b.String() + arg[done:]
		}
		at += from
		end := at + len(dir)
		if (at == 0 || strings.IndexByte(beforePath, arg[at-1]) >= 0) && (end == len(arg) || strings.IndexByte(afterPath, arg[end]) >= 0) {
			b.WriteString(arg[done:end-6] + "<tmp>")
			done, from = end, end
			continue
		}
		from = at + 1
	}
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
