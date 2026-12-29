package facts

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Fact types.
const (
	ProcessExec       = "process_exec"
	NetConnect        = "net_connect"
	DNSQuery          = "dns_query"
	FileReadSensitive = "file_read_sensitive"
	FileWriteOutside  = "file_write_outside_workspace"
	PersistenceWrite  = "persistence_write"
)

// Fact is one normalized behavior.
type Fact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	// Phase is PhaseInstall for what an install script did and empty for the tests. The phases are
	// compared separately, so one never hides the other.
	Phase string `json:"phase,omitempty"`
}

// PhaseInstall marks a fact from the install scripts' trace, and PhaseLoad one from loading the
// changed packages directly.
const (
	PhaseInstall = "install"
	PhaseLoad    = "load"
)

func (f Fact) String() string {
	if f.Phase != "" {
		return f.Type + " " + f.Value + " (" + f.Phase + ")"
	}
	return f.Type + " " + f.Value
}

// Options tells the extractor where the sandbox put things.
type Options struct {
	Home string // fake HOME as seen inside the sandbox
	Work string // workspace as seen inside the sandbox
	// Unresolved, if set, is told of each relative path that could not be placed, which no fact covers.
	Unresolved func(call, path string)
	// Written lists paths found changed after the run, however the trace named them.
	Written []string
}

var (
	inetRe  = regexp.MustCompile(`sa_family=AF_INET, sin_port=htons\((\d+)\), sin_addr=inet_addr\("([^"]+)"\)`)
	inet6Re = regexp.MustCompile(`sa_family=AF_INET6, sin6_port=htons\((\d+)\).*?inet_pton\(AF_INET6, "([^"]+)"`)
	flagRe  = regexp.MustCompile(`O_[A-Z_]+`)
)

var sensitivePrefixes = []string{
	".aws/", ".ssh/", ".gnupg/", ".kube/", ".azure/", ".config/gcloud/", ".config/gh/", ".docker/config.json",
	".npmrc", ".yarnrc", ".netrc", ".git-credentials", ".pgpass",
}

var persistencePrefixes = []string{
	".config/autostart/", ".config/systemd/user/", ".local/share/systemd/",
	".bashrc", ".bash_profile", ".bash_login", ".profile", ".zshrc", ".zprofile",
}

var persistenceAbs = []string{"/etc/cron", "/var/spool/cron", "/etc/profile.d/", "/etc/rc.local", "/etc/systemd/"}

// Extract turns events into a sorted, de-duplicated fact set.
func Extract(events []Event, o Options) []Fact {
	set := map[Fact]bool{}
	// Setup-phase rule: bubblewrap mounts the sandbox (writes under /newroot, /usr, uid_map) before it
	// execs the test command. Those writes are the launcher's, not the package's, so facts only count
	// from the first successful exec that is not bwrap. Traces without any bwrap exec count from the start.
	armed := true
	for _, e := range events {
		if (e.Call == "execve" || e.Call == "execveat") && e.Ret == "0" {
			if q := quoted(e.Args); len(q) > 0 && q[0] == "/usr/bin/bwrap" {
				armed = false
			}
			break
		}
	}
	add := func(t, v string) {
		if armed {
			set[Fact{Type: t, Value: v}] = true
		}
	}
	cwd := cwds{}
	var made tmpFolders
	home := strings.TrimSuffix(o.Home, "/")

	rel := func(p string) string { // path as it should appear in a fact
		if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
			p = "$HOME" + strings.TrimPrefix(p, home)
		}
		return Norm(p)
	}
	inHome := func(p string) (string, bool) {
		if home != "" && strings.HasPrefix(p, home+"/") {
			return strings.TrimPrefix(p, home+"/"), true
		}
		return "", false
	}
	write := func(p string) {
		if r, ok := inHome(p); ok {
			for _, pre := range persistencePrefixes {
				if r == strings.TrimSuffix(pre, "/") || strings.HasPrefix(r, pre) {
					add(PersistenceWrite, rel(p))
					return
				}
			}
			if r == ".npm" || strings.HasPrefix(r, ".npm/") { // npm cache and logs: path rule
				return
			}
			add(FileWriteOutside, rel(p))
			return
		}
		for _, pre := range persistenceAbs {
			if strings.HasPrefix(p, pre) {
				add(PersistenceWrite, Norm(p))
				return
			}
		}
		if strings.HasPrefix(p, "/tmp/") {
			add(FileWriteOutside, normKeepTmp(p))
			return
		}
		for _, pre := range []string{o.Work, "/dev", "/proc", "/sys"} {
			if pre != "" && (p == pre || strings.HasPrefix(p, pre+"/")) {
				return
			}
		}
		add(FileWriteOutside, Norm(p))
	}
	read := func(p string) {
		if r, ok := inHome(p); ok {
			for _, pre := range sensitivePrefixes {
				if r == strings.TrimSuffix(pre, "/") || strings.HasPrefix(r, pre) {
					add(FileReadSensitive, rel(p))
					return
				}
			}
		}
		if p == "/etc/shadow" {
			add(FileReadSensitive, p)
		}
	}
	addr := func(args string) (string, bool) {
		var ip, port string
		if m := inetRe.FindStringSubmatch(args); m != nil {
			port, ip = m[1], m[2]
		} else if m := inet6Re.FindStringSubmatch(args); m != nil {
			port, ip = m[1], "["+m[2]+"]"
		} else {
			return "", false
		}
		n, _ := strconv.Atoi(port)
		loop := strings.HasPrefix(ip, "127.") || ip == "[::1]"
		if loop && n == 53 { // resolver traffic is reported as dns_query instead
			return "", false
		}
		if loop && n >= 32768 { // ephemeral port rule
			port = "eph"
		}
		return ip + ":" + port, true
	}

	// resolve places a path argument. One that cannot be placed could be anything, so it is reported
	// rather than dropped, unless the call failed before it could touch a file.
	resolve := func(e Event, a pathArg) (string, bool) {
		p, ok := cwd.resolve(e.PID, a)
		if !ok && armed && a.path != "" && o.Unresolved != nil && e.Errno != "EBADF" && e.Errno != "ENOTDIR" && e.Errno != "EFAULT" {
			o.Unresolved(e.Call, a.path)
		}
		return p, ok
	}

	for _, e := range events {
		cwd.follow(e)
		switch e.Call {
		case "execve", "execveat":
			if e.Ret != "0" {
				continue
			}
			q := quoted(e.Args)
			if len(q) == 0 || q[0] == "/usr/bin/bwrap" { // the launcher's own argv holds random canaries
				continue
			}
			armed = true
			name := q[0]
			if e.Call == "execveat" { // the path may be relative to, or be, the descriptor
				if p, ok := resolve(e, pathArgs(e.Args)[0]); ok {
					name = p
				}
			}
			v := path.Base(name)
			if len(q) > 2 { // q[0] is the path, q[1] is argv0
				for _, a := range NormArgs(made.hide(q[2:])) {
					v += " " + a
				}
			}
			add(ProcessExec, v)
		case "connect":
			if a, ok := addr(e.Args); ok {
				add(NetConnect, a)
			}
		case "sendto", "sendmsg", "sendmmsg", "send":
			if a, ok := addr(e.Args); ok {
				add(NetConnect, a)
			}
			for _, s := range quoted(e.Args) {
				if q, ok := dnsQName(s); ok {
					add(DNSQuery, q)
				}
			}
		case "open", "openat", "openat2", "creat":
			a := pathArgs(e.Args)
			if len(a) == 0 {
				continue
			}
			p, ok := resolve(e, a[0])
			var reached []string // the path asked for, and the file a link or alias led to
			if ok {
				reached = append(reached, p)
			}
			if strings.HasPrefix(e.RetPath, "/") && !(ok && ownOutput(p, e.RetPath)) {
				reached = append(reached, e.RetPath)
			}
			flags := strings.Join(flagRe.FindAllString(bare(e.Args), -1), "|")
			writes := e.Call == "creat" || strings.Contains(flags, "O_WRONLY") || strings.Contains(flags, "O_RDWR") ||
				strings.Contains(flags, "O_CREAT") || strings.Contains(flags, "O_TRUNC") || strings.Contains(flags, "O_APPEND")
			for _, p := range reached {
				if writes {
					write(p)
				} else {
					read(p)
				}
			}
		case "rename", "renameat", "renameat2", "link", "linkat":
			for _, a := range pathArgs(e.Args) {
				if p, ok := resolve(e, a); ok {
					write(p)
				}
			}
		case "mkdir", "mkdirat":
			// mkdtemp makes its folder with mode 0700 and a path that goes into argv only afterwards.
			if a := pathArgs(e.Args); e.Ret == "0" && len(a) > 0 && strings.HasSuffix(e.Args, ", 0700") {
				if p, ok := cwd.resolve(e.PID, a[0]); ok && o.Work != "" && strings.HasPrefix(p, o.Work+"/") {
					made.add(p)
				}
			}
		case "symlink", "symlinkat":
			if a := pathArgs(e.Args); len(a) == 2 { // target, link
				target := pathArg{path: a[0].path}
				if p, ok := resolve(e, a[1]); ok {
					write(p)
					target.dir = path.Dir(p) // a relative target is relative to the link, not to the caller
				}
				if p, ok := cwd.resolve(e.PID, target); ok {
					write(p)
				}
			}
		case "unlink", "unlinkat", "truncate":
			if a := pathArgs(e.Args); len(a) > 0 {
				if p, ok := resolve(e, a[0]); ok {
					write(p)
				}
			}
		}
	}
	armed = true // these changed during the test run, whatever the trace showed
	for _, p := range o.Written {
		write(p)
	}
	out := make([]Fact, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Value < out[j].Value
	})
	return out
}

var streamRe = regexp.MustCompile(`^(/dev/(stdin|stdout|stderr|fd/\d+)|/proc/[^/]+(/task/\d+)?/fd/\d+)$`)

var outputRe = regexp.MustCompile(`^std(out|err)(-install)?\.txt$`)

// ownOutput reports an open of a standard stream that led to the run's own output file. Its host
// path differs from run to run, so it would read as a new behavior every time.
func ownOutput(asked, reached string) bool {
	name := path.Base(reached)
	return streamRe.MatchString(asked) && outputRe.MatchString(name)
}

// dnsQName decodes a DNS query packet (header, one question) and returns the lower-cased name.
func dnsQName(s string) (string, bool) {
	b := []byte(s)
	if len(b) < 17 || b[2]&0x80 != 0 || b[4] != 0 || b[5] != 1 || b[6] != 0 || b[7] != 0 {
		return "", false
	}
	var labels []string
	i := 12
	for {
		if i >= len(b) {
			return "", false
		}
		n := int(b[i])
		if n == 0 {
			i++
			break
		}
		if n > 63 || i+1+n > len(b) {
			return "", false
		}
		l := b[i+1 : i+1+n]
		// Data put in a name need not look like one. Nothing drops the lookup; a byte that would break
		// the line or split the label is written as \DDD, as in a zone file.
		var label strings.Builder
		for _, c := range l {
			if c <= ' ' || c >= 0x7f || c == '.' || c == '\\' {
				fmt.Fprintf(&label, "\\%03d", c)
			} else {
				label.WriteByte(c)
			}
		}
		labels = append(labels, strings.ToLower(label.String()))
		i += 1 + n
	}
	if len(labels) == 0 || i+4 > len(b) {
		return "", false
	}
	return strings.Join(labels, "."), true
}

// Diff returns the facts only in a and the facts only in b. Both inputs must be sorted sets.
func Diff(a, b []Fact) (onlyA, onlyB []Fact) {
	inA, inB := map[Fact]bool{}, map[Fact]bool{}
	for _, f := range a {
		inA[f] = true
	}
	for _, f := range b {
		inB[f] = true
	}
	for _, f := range a {
		if !inB[f] {
			onlyA = append(onlyA, f)
		}
	}
	for _, f := range b {
		if !inA[f] {
			onlyB = append(onlyB, f)
		}
	}
	return
}
