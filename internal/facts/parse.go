// Package facts turns a raw strace trace into a set of normalized behavior facts and compares sets.
package facts

import (
	"bufio"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Event is one completed system call from the trace.
type Event struct {
	PID     int
	Call    string
	Args    string
	Ret     string
	RetPath string // the file a returned descriptor refers to, as -y prints it
	Errno   string
	// Guessed marks a process creation whose child was paired by order of appearance.
	Guessed bool
}

// supersededCall is an event ParseTrace adds when thread Ret takes over the process PID.
const supersededCall = "superseded"

// ambiguousCall is an event ParseTrace adds when it cannot tell which call started a process.
const ambiguousCall = "ambiguous"

// Ambiguous reports whether the trace left open which process started which, so that relative paths
// may have been resolved against the wrong directory or not at all.
func Ambiguous(events []Event) bool {
	return slices.ContainsFunc(events, func(e Event) bool { return e.Call == ambiguousCall })
}

var (
	lineRe = regexp.MustCompile(`^(\d+)\s+([a-z_0-9]+)\((.*)\)\s+=\s+(-?\d+|0x[0-9a-f]+|\?)(?:\s+/\* (\d+) in strace's PID NS \*/)?(?:\s+([A-Z][A-Z0-9_]+))?`)
	// cutOffRe reads the first half of a call that never returned.
	cutOffRe     = regexp.MustCompile(`^\d+\s+([a-z_0-9]+)\((.*)$`)
	forkRe       = regexp.MustCompile(`^\d+\s+(?:clone3?|v?fork)\(`)
	unfinishedRe = regexp.MustCompile(`^(\d+)\s+(.*)\s<(?:unfinished|pid changed to \d+) \.\.\.>$`)
	// supersededRe: a thread called execve, and the call returns under the main thread's pid.
	supersededRe = regexp.MustCompile(`^(\d+)\s+\+\+\+ superseded by execve in pid (\d+) \+\+\+$`)
	resumedRe    = regexp.MustCompile(`^(\d+)\s+<\.\.\. [a-z_0-9]+ resumed>(.*)$`)
	// retPathRe matches the path strace -y appends to a returned descriptor. A directory name in it can
	// look like the end of the call, so it is cut off before lineRe runs.
	retPathRe = regexp.MustCompile(`(\)\s+=\s+\d+)<([^<>]*)>(?:\(deleted\))?$`)
)

// ParseTrace reads strace -f output and joins "<unfinished ...>" and "<... resumed>" halves.
func ParseTrace(r io.Reader) ([]Event, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	pending := map[int]string{}
	// A new process can run before the call that created it returns, so that call takes its place in
	// the order where it started.
	slots := map[int]int{}
	// strace cannot translate the returned pid of a child that is already gone. Such a child is paired
	// with its call after the whole trace is read, because a later line may name it for another call.
	seen := map[int]bool{}
	type appearance struct { // one lifetime of a pid number
		pid           int
		calls         []int // places in out of the calls pending when it appeared
		named, exited bool
	}
	last := map[int]int{} // pid to its latest appearance
	var appeared []appearance
	untranslated := map[int]bool{} // places in out of successful calls with no translated pid
	var out []Event
	for sc.Scan() {
		line := sc.Text()
		if f := strings.Fields(line); len(f) > 1 {
			if pid, err := strconv.Atoi(f[0]); err == nil {
				if !seen[pid] && len(slots) > 0 {
					n := appearance{pid: pid}
					for _, i := range slots {
						n.calls = append(n.calls, i)
					}
					last[pid] = len(appeared)
					appeared = append(appeared, n)
				}
				// An exit frees the pid for reuse. "superseded" does not: that pid lives on.
				seen[pid] = !(len(f) > 2 && f[1] == "+++" && (f[2] == "exited" || f[2] == "killed"))
				if k, ok := last[pid]; ok && !seen[pid] {
					appeared[k].exited = true
				}
			}
		}
		if m := unfinishedRe.FindStringSubmatch(line); m != nil {
			pid, _ := strconv.Atoi(m[1])
			pending[pid] = m[1] + " " + m[2]
			delete(slots, pid)
			if forkRe.MatchString(line) {
				slots[pid] = len(out)
				out = append(out, Event{})
			}
			continue
		}
		if m := supersededRe.FindStringSubmatch(line); m != nil {
			pid, _ := strconv.Atoi(m[1])
			thread, _ := strconv.Atoi(m[2])
			if head, ok := pending[thread]; ok {
				delete(pending, thread)
				// The thread's number is free now, as after an exit.
				seen[thread] = false
				if k, ok := last[thread]; ok {
					appeared[k].exited = true
				}
				// If the main thread was starting a process, that call never returns, but the
				// process may exist and still needs to be paired with it.
				if i, ok := slots[pid]; ok {
					if c := cutOffRe.FindStringSubmatch(pending[pid]); c != nil {
						out[i] = Event{PID: pid, Call: c[1], Args: c[2]}
						untranslated[i] = true
					}
					delete(slots, pid)
				}
				pending[pid] = m[1] + strings.TrimPrefix(head, m[2])
				// The program starts in the thread's directory, which it may not have shared.
				out = append(out, Event{PID: pid, Call: supersededCall, Ret: m[2]})
			}
			continue
		}
		if m := resumedRe.FindStringSubmatch(line); m != nil {
			pid, _ := strconv.Atoi(m[1])
			head, ok := pending[pid]
			if !ok {
				continue
			}
			delete(pending, pid)
			line = head + m[2]
		}
		m := lineRe.FindStringSubmatch(retPathRe.ReplaceAllString(line, "$1"))
		if m == nil {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		e := Event{PID: pid, Call: m[2], Args: m[3], Ret: m[4], Errno: m[6]}
		if r := retPathRe.FindStringSubmatch(line); r != nil {
			e.RetPath = unescape(r[2])
		}
		if m[5] != "" { // the call returned a pid as seen inside the sandbox; lines carry this one
			e.Ret = m[5]
			if forkRe.MatchString(line) { // this child has a parent
				child, _ := strconv.Atoi(m[5])
				// The name belongs to the child's current lifetime: one that appeared during this
				// call, or else one still to appear.
				k, ok := last[child]
				i, split := slots[pid]
				if ok && split && slices.Contains(appeared[k].calls, i) {
					appeared[k].named = true
					seen[child] = !appeared[k].exited
				} else {
					seen[child] = true
				}
			}
		}
		if i, ok := slots[pid]; ok {
			delete(slots, pid)
			if m[5] == "" && e.Errno == "" {
				untranslated[i] = true
			}
			out[i] = e
			continue
		}
		out = append(out, e)
	}
	for _, i := range slots { // calls that never returned could have started a child too
		untranslated[i] = true
	}
	ambiguous := false
	paired := map[int]bool{}
	for _, n := range appeared {
		if n.named {
			continue
		}
		var calls []int
		for _, i := range n.calls {
			if untranslated[i] {
				calls = append(calls, i)
			}
		}
		switch {
		case len(calls) == 0: // not the child of a pending call
		case len(calls) > 1 || paired[calls[0]] || out[calls[0]].Call == "":
			ambiguous = true
		default:
			i := calls[0]
			paired[i] = true
			out[i].Ret, out[i].Guessed = strconv.Itoa(n.pid), true
			// A guessed child gets its own copy of the directory. If it should have shared it, a
			// chdir on either side would be lost, so the trace cannot be trusted.
			ambiguous = ambiguous || strings.Contains(bare(out[i].Args), "CLONE_FS")
		}
	}
	if ambiguous {
		out = append(out, Event{Call: ambiguousCall})
	}
	return out, sc.Err()
}

// tokenRe matches a quoted string, or a descriptor with the path strace -y annotates it with. Strace
// escapes < and > inside that path but not quotes in a way a string match can skip, so both are matched
// in one left to right pass.
var tokenRe = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|\b(AT_FDCWD|\d+)(?:<([^<>]*)>(?:\(deleted\))?)?`)

// quoted returns every quoted string in s, unescaped.
func quoted(s string) []string {
	var out []string
	for _, m := range tokenRe.FindAllStringSubmatchIndex(s, -1) {
		if m[2] >= 0 {
			out = append(out, unescape(s[m[2]:m[3]]))
		}
	}
	return out
}

// bare returns s without strings and descriptors, so that file names are not read as flags.
func bare(s string) string { return tokenRe.ReplaceAllString(s, "") }

// pathArg is one string argument, with the descriptor argument right before it, if there is one.
type pathArg struct {
	path string
	fd   string // "AT_FDCWD", a descriptor number, or "" when the call takes none
	dir  string // the path strace annotated fd with
}

func pathArgs(s string) []pathArg {
	var out []pathArg
	var fd, dir string
	end := -1 // where the last descriptor ended
	for _, m := range tokenRe.FindAllStringSubmatchIndex(s, -1) {
		if m[2] < 0 {
			fd, dir, end = s[m[4]:m[5]], "", m[1]
			if m[6] >= 0 {
				dir = unescape(s[m[6]:m[7]])
			}
			continue
		}
		a := pathArg{path: unescape(s[m[2]:m[3]])}
		if end >= 0 && s[end:m[0]] == ", " {
			a.fd, a.dir = fd, dir
		}
		if a.path == "" && strings.Contains(s[m[1]:], "AT_EMPTY_PATH") { // the descriptor is the file
			a.path = a.dir
		}
		out = append(out, a)
	}
	return out
}

// unescape decodes the C-style escapes strace prints (\n, \x41, \321, \0).
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		i++
		switch d := s[i]; {
		case d == 'n':
			b.WriteByte('\n')
		case d == 't':
			b.WriteByte('\t')
		case d == 'r':
			b.WriteByte('\r')
		case d == 'v':
			b.WriteByte('\v')
		case d == 'f':
			b.WriteByte('\f')
		case d == 'a':
			b.WriteByte(7)
		case d == 'b':
			b.WriteByte(8)
		case d == 'x' && isHex(s, i+1, 2):
			v, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b.WriteByte(byte(v))
			i += 2
		case d >= '0' && d <= '7':
			j := i
			for j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '7' {
				j++
			}
			v, _ := strconv.ParseUint(s[i:j], 8, 16)
			b.WriteByte(byte(v))
			i = j - 1
		default:
			b.WriteByte(d)
		}
	}
	return b.String()
}

func isHex(s string, from, n int) bool {
	if from+n > len(s) {
		return false
	}
	for _, c := range s[from : from+n] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
