package check

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pnpmLock is a lockfile where the project depends on foo at direct, and bar on foo at transitive.
func pnpmLock(direct, transitive string) string {
	lock := "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      bar:\n        specifier: 1.0.0\n        version: 1.0.0\n" +
		"      foo:\n        specifier: " + direct + "\n        version: " + direct + "\npackages:\n  bar@1.0.0:\n    resolution: {integrity: sha512-bar}\n" +
		"  foo@1.0.0:\n    resolution: {integrity: sha512-one}\n  foo@2.0.0:\n    resolution: {integrity: sha512-two}\n"
	return lock + "snapshots:\n  bar@1.0.0:\n    dependencies:\n      foo: " + transitive + "\n  foo@1.0.0: {}\n  foo@2.0.0: {}\n"
}

// The version a dependency moves to can already be installed for another one. Its code is then used
// in a new place, so it has to be exercised, and the old side loads what was used there before.
func TestPnpmMoveToAnInstalledVersionIsAChange(t *testing.T) {
	const one, two = "node_modules/.pnpm/foo@1.0.0/node_modules/foo", "node_modules/.pnpm/foo@2.0.0/node_modules/foo"
	for name, c := range map[string]struct{ base, head string }{
		"a direct dependency":    {pnpmLock("1.0.0", "2.0.0"), pnpmLock("2.0.0", "2.0.0")},
		"a dependency's own one": {pnpmLock("2.0.0", "1.0.0"), pnpmLock("2.0.0", "2.0.0")},
	} {
		d := t.TempDir()
		base := write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), c.base)
		head := write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), c.head)
		got := cover(base, head, nil, "/work")
		if !slices.Equal(got.Changed, []string{two}) || !got.notExercised() {
			t.Errorf("%s: changed %v, unknown %v", name, got.Changed, got.Unknown)
		}
		if l := loadLists(base, head); !slices.Equal(l[0], []string{one}) || !slices.Equal(l[1], []string{two}) {
			t.Errorf("%s: loads %v", name, l)
		}
		if same := cover(base, base, nil, "/work"); len(same.Changed) != 0 || same.notExercised() {
			t.Errorf("%s against itself: %v", name, same.Changed)
		}
	}
}

// Lockfiles that cannot be read for certain leave coverage unknown, which is never clean.
func TestPnpmLockfileThatCannotBeFollowedIsUnknown(t *testing.T) {
	head := pnpmLock("1.0.0", "2.0.0")
	for name, lock := range map[string]string{
		"a snapshot without a package": head + "  baz@1.0.0: {}\n",
		"two snapshots in one folder": strings.Replace(head, "snapshots:\n", "  x@file:a/b:\n    resolution: {type: directory, directory: a/b}\n"+
			"  x@file:a+b:\n    resolution: {type: directory, directory: a+b}\nsnapshots:\n  x@file:a/b: {}\n  x@file:a+b: {}\n", 1),
	} {
		d := t.TempDir()
		p := write(t, filepath.Join(d, "pnpm-lock.yaml"), lock)
		if c := cover(p, p, nil, "/work"); !c.Unknown {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

// A path with a parenthesis in it is part of the name, not the start of a peer suffix.
func TestPnpmParenthesisInAPathKeepsTheIntegrity(t *testing.T) {
	lock := func(integrity string) string {
		return "lockfileVersion: '9.0'\npackages:\n  x@file:v (1)/x.tgz:\n    resolution: {integrity: " + integrity +
			", tarball: 'file:v (1)/x.tgz'}\n    version: 1.0.0\n  y@1.0.0:\n    resolution: {integrity: sha512-y}\nsnapshots:\n  x@file:v (1)/x.tgz(y@1.0.0): {}\n  y@1.0.0: {}\n"
	}
	d := t.TempDir()
	base := write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), lock("sha512-a"))
	head := write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), lock("sha512-b"))
	if c := cover(base, head, nil, "/work"); c.Unknown || len(c.Changed) != 1 {
		t.Errorf("%+v", c)
	}
}

// Two versions of one package that swap what they depend on leave the same packages and names.
func TestPnpmSwappedDependenciesAreAChange(t *testing.T) {
	lock := func(one, two string) string {
		out := "lockfileVersion: '9.0'\npackages:\n"
		for _, p := range []string{"foo@1.0.0", "foo@2.0.0", "bar@1.0.0", "bar@2.0.0"} {
			out += "  " + p + ":\n    resolution: {integrity: sha512-" + p + "}\n"
		}
		return out + "snapshots:\n  foo@1.0.0:\n    dependencies:\n      bar: " + one + "\n  foo@2.0.0:\n    dependencies:\n      bar: " + two +
			"\n  bar@1.0.0: {}\n  bar@2.0.0: {}\n"
	}
	d := t.TempDir()
	base := write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), lock("1.0.0", "2.0.0"))
	for name, head := range map[string]string{"swapped": lock("2.0.0", "1.0.0"), "one moved": lock("2.0.0", "2.0.0")} {
		p := write(t, filepath.Join(d, name, "pnpm-lock.yaml"), head)
		if c := cover(base, p, nil, "/work"); len(c.Changed) == 0 || !c.notExercised() {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

// pnpm reaches a dependency through a link beside the asking package or in node_modules. Such a
// path is as changed as what it points to, and one the lockfile does not give is changed.
func TestPnpmLinksAreWhatTheyPointTo(t *testing.T) {
	d := t.TempDir()
	lock := func(two string) string {
		return strings.Replace(pnpmLock("2.0.0", "1.0.0"), "sha512-two", two, 1)
	}
	c := cover(write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), lock("sha512-two")),
		write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), lock("sha512-new")), nil, "/work")
	for path, want := range map[string]bool{
		"node_modules/bar": true,
		"node_modules/.pnpm/bar@1.0.0/node_modules/foo": true,
		"node_modules/foo":                    false, // foo 2 changed
		"node_modules/elsewhere":              false,
		"node_modules/.pnpm/node_modules/foo": false,
	} {
		if c.unchanged(path) != want {
			t.Errorf("%s: unchanged %v", path, !want)
		}
	}
}

// A lockfile can give one name twice. pnpm links only one of them, so the link counts as unchanged
// only if neither changed.
func TestPnpmNameGivenTwiceIsNotVouchedFor(t *testing.T) {
	d := t.TempDir()
	lock := func(two string) string {
		return strings.Replace(pnpmLock("2.0.0", "1.0.0"), "      foo: 1.0.0\n", "      foo: 1.0.0\n    optionalDependencies:\n      foo: 2.0.0\n", 1) +
			"# " + two
	}
	base := write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), lock("a"))
	head := write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), strings.Replace(lock("b"), "sha512-two", "sha512-new", 1))
	if cover(base, head, nil, "/work").unchanged("node_modules/.pnpm/bar@1.0.0/node_modules/foo") {
		t.Error("vouched for")
	}
}

// Two installs of one version beside different peers can swap what they depend on.
func TestPnpmSwapBetweenPeerVariants(t *testing.T) {
	lock := func(one, two string) string {
		out := "lockfileVersion: '9.0'\npackages:\n"
		for _, p := range []string{"foo@1.0.0", "bar@1.0.0", "bar@2.0.0", "peer@1.0.0", "peer@2.0.0"} {
			out += "  " + p + ":\n    resolution: {integrity: sha512-" + p + "}\n"
		}
		return out + "snapshots:\n  foo@1.0.0(peer@1.0.0):\n    dependencies:\n      bar: " + one +
			"\n  foo@1.0.0(peer@2.0.0):\n    dependencies:\n      bar: " + two + "\n  bar@1.0.0: {}\n  bar@2.0.0: {}\n  peer@1.0.0: {}\n  peer@2.0.0: {}\n"
	}
	d := t.TempDir()
	c := cover(write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), lock("1.0.0", "2.0.0")),
		write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), lock("2.0.0", "1.0.0")), nil, "/work")
	if len(c.Changed) != 2 || !c.notExercised() {
		t.Errorf("%+v", c.Changed)
	}
}

// The text of a snapshot's key is the lockfile writer's choice, so what a dependency gets is followed
// from the importers, not looked up by key.
func TestPnpmRewiringIsFollowedWhateverTheKeys(t *testing.T) {
	packages := "lockfileVersion: '9.0'\npackages:\n"
	for _, p := range []string{"foo@1.0.0", "bar@1.0.0", "bar@2.0.0"} {
		packages += "  " + p + ":\n    resolution: {integrity: sha512-" + p + "}\n"
	}
	// Members a and b each use foo, under the given keys; one and two are what those foos get.
	members := func(a, b, one, two string) string {
		member := func(n, v string) string {
			return "  " + n + ":\n    dependencies:\n      foo: {specifier: 1.0.0, version: \"" + v + "\"}\n"
		}
		return packages + "importers:\n" + member("a", a) + member("b", b) + "snapshots:\n  \"foo@" + a + "\":\n    dependencies: {bar: " + one +
			"}\n  \"foo@" + b + "\":\n    dependencies: {bar: " + two + "}\n  bar@1.0.0: {}\n  bar@2.0.0: {}\n"
	}
	root := func(foo string) string {
		return packages + "importers:\n  .:\n    dependencies:\n      foo: {specifier: 1.0.0, version: \"" + foo +
			"\"}\n      bar: {specifier: 2.0.0, version: 2.0.0}\nsnapshots:\n  \"foo@" + foo + "\":\n    dependencies: {bar: "
	}
	base := members("1.0.0(x)", "1.0.0(y)", "1.0.0", "2.0.0")
	for name, c := range map[string]struct{ base, head string }{
		"a newline in a key":     {root("1.0.0") + "1.0.0}\n  bar@1.0.0: {}\n  bar@2.0.0: {}\n", root(`1.0.0(\n)`) + "2.0.0}\n  bar@1.0.0: {}\n  bar@2.0.0: {}\n"},
		"renamed peer suffixes":  {base, members("1.0.0(p)", "1.0.0(q)", "2.0.0", "1.0.0")},
		"members trade variants": {base, members("1.0.0(y)", "1.0.0(x)", "2.0.0", "1.0.0")},
	} {
		d := t.TempDir()
		got := cover(write(t, filepath.Join(d, "base", "pnpm-lock.yaml"), c.base),
			write(t, filepath.Join(d, "head", "pnpm-lock.yaml"), c.head), nil, "/work")
		if got.Unknown || len(got.Changed) == 0 || !got.notExercised() {
			t.Errorf("%s: changed %v, unknown %v", name, got.Changed, got.Unknown)
		}
	}
}
