package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/pnpm"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// installer is what differs between npm and pnpm. The phases around it are the same.
type installer struct {
	// fetch runs outside the trace, in order, and no package code may run in any of it.
	fetch []fetchStep
	// rebuild runs the dependencies' install scripts, offline and traced.
	rebuild []string
	members []string // workspace members named by the lockfile, relative to the subdir
	// afterFetch, if set, edits the run's copy between the fetch and the traced phases.
	afterFetch func() error
	// emptyStore gives the rebuild an empty folder at the store's path: pnpm makes one if there is
	// none, and the downloaded store is not shown to package code.
	emptyStore bool
	test       []string          // the default test command
	env        map[string]string // added to the environment of the traced phases
}

type fetchStep struct {
	command []string
	network bool
}

// npmInstaller also removes the project's .npmrc files from the run's copy.
func npmInstaller(ctx context.Context, tools Tools, ws, subdir, home string) (installer, error) {
	npm := filepath.Join(tools.Bin, "npm")
	// No project or output .npmrc can apply.
	if _, err := NpmVersion(ctx, tools, home); err != nil {
		return installer{}, err
	}
	if err := dropNpmrc(ws, subdir); err != nil {
		return installer{}, err
	}
	return installer{
		fetch: []fetchStep{{[]string{npm, "ci", "--ignore-scripts", "--allow-git=none", "--no-audit", "--no-fund", "--cache", sandbox.CacheDir}, true}},
		// The project's .npmrc is gone and the flags outrank package.json, so scripts stay on and use
		// this shell. npm is kept off the fake ~/.npmrc, so that a package reading it stands out. Scripts
		// inherit that setting, so one that finds the file through npm_config_userconfig is not seen.
		rebuild: []string{npm, "rebuild", "--userconfig=/dev/null", "--global=false", "--location=project", "--offline", "--foreground-scripts", "--ignore-scripts=false",
			"--script-shell=" + sandbox.ScriptShell, "--dangerously-allow-all-scripts", "--no-audit", "--no-fund"},
		test: []string{"npm", "test"},
	}, nil
}

// pnpmProject says whether subdir is installed with pnpm. npm's lockfiles win, as they did before
// pnpm was supported.
func pnpmProject(ws, subdir string) bool {
	d := filepath.Join(ws, subdir)
	return exists(filepath.Join(d, "pnpm-lock.yaml")) &&
		!exists(filepath.Join(d, "package-lock.json")) && !exists(filepath.Join(d, "npm-shrinkwrap.json"))
}

// pnpmInstaller refuses a lockfile that reaches past the registry and cleans the settings in the
// run's copy, before pnpm is started on it.
func pnpmInstaller(ctx context.Context, tools Tools, ws, subdir, home string) (installer, error) {
	major, err := PnpmVersion(ctx, tools, home)
	if err != nil {
		return installer{}, err
	}
	members, err := preparePnpm(ws, subdir)
	if err != nil {
		return installer{}, err
	}
	bin := filepath.Join(tools.Bin, "pnpm")
	// Without these pnpm would swap itself for the version the project names.
	common := []string{"--config.manage-package-manager-versions=false"}
	if major >= 12 {
		common = []string{"--pm-on-fail=ignore", "--config.runtime=false"}
	}
	step := func(args ...string) []string {
		return append(append([]string{bin}, args...), common...)
	}
	download := []string{"--ignore-scripts", "--ignore-pnpmfile", "--store-dir=" + sandbox.CacheDir, "--registry=https://registry.npmjs.org/"}
	i := installer{
		fetch: []fetchStep{
			{step(append([]string{"fetch"}, download...)...), true},
			// Copied out of the store, which the later phases do not see.
			{step(append([]string{"install", "--offline", "--frozen-lockfile", "--config.package-import-method=copy"}, download...)...), false},
		},
		rebuild: step("rebuild", "--store-dir="+sandbox.CacheDir, "--config.side-effects-cache=false", "--config.ignore-scripts=false",
			"--config.dangerously-allow-all-builds=true", "--config.ignore-pnpmfile=true"),
		members:    members,
		emptyStore: true,
		test:       []string{"pnpm", "test"},
		env:        map[string]string{},
	}
	// Without this pnpm 10 skips the members' dependencies and reports success.
	if len(members) > 0 {
		i.rebuild = append(i.rebuild, "--recursive")
	}
	// pnpm 12 asks the registry about every lockfile entry again, which fails without a network. The
	// fetch, which has one, keeps the check.
	if major >= 12 {
		i.rebuild = append(i.rebuild, "--config.trust-lockfile=true")
	}
	// pnpm 10 does not use the setting for dependencies' scripts: a failing one fails the rebuild,
	// unless the package is optional, and then pnpm says nothing.
	if major < 12 {
		i.afterFetch = func() error { return requireAll(ws, subdir) }
	}
	if major >= 12 {
		i.rebuild = append(i.rebuild, "--config.script-shell="+sandbox.ScriptShell)
	}
	// For the tests, and any pnpm they start: no install on its own, and no other pnpm. pnpm 10 reads
	// the npm_config_ names, later ones pnpm_config_.
	for _, prefix := range []string{"npm_config_", "pnpm_config_"} {
		for k, v := range map[string]string{"verify_deps_before_run": "false", "ignore_scripts": "false",
			"ignore_pnpmfile": "true", "manage_package_manager_versions": "false", "pm_on_fail": "ignore",
			"trust_lockfile": "true", "store_dir": sandbox.CacheDir} {
			i.env[prefix+k] = v
		}
	}
	return i, nil
}

// preparePnpm checks the lockfile and rewrites the settings files of the run's copy.
func preparePnpm(ws, subdir string) (members []string, err error) {
	for _, d := range dirs(ws, subdir) {
		// pnpm would take a workspace further up, and its lockfile, for this folder's.
		if d != filepath.Join(ws, subdir) && exists(filepath.Join(d, "pnpm-workspace.yaml")) {
			return nil, fmt.Errorf("--subdir %s is inside a pnpm workspace: point --project at that folder", subdir)
		}
	}
	root := filepath.Join(ws, subdir)
	lock, err := readRegular(filepath.Join(root, "pnpm-lock.yaml"))
	if err != nil {
		return nil, err
	}
	checked, err := pnpm.CheckLock(lock)
	if err != nil {
		return nil, err
	}
	// pnpm is given what was checked, written out again.
	if err := os.WriteFile(filepath.Join(root, "pnpm-lock.yaml"), checked, 0o644); err != nil {
		return nil, err
	}
	members, err = pnpm.Members(checked)
	if err != nil {
		return nil, err
	}
	if err := rewrite(filepath.Join(root, "pnpm-workspace.yaml"), pnpm.CleanWorkspace); err != nil {
		return nil, err
	}
	for _, m := range append([]string{"."}, members...) {
		rel := filepath.Join(subdir, m)
		if _, err := folder(ws, rel, false); err != nil {
			return nil, err
		}
		// pnpm would read package.yaml or package.json5 in its place, which are not cleaned.
		if _, err := readRegular(filepath.Join(ws, rel, "package.json")); err != nil {
			return nil, fmt.Errorf("pnpm project %s needs a package.json: %w", filepath.ToSlash(rel), err)
		}
		if m != "." {
			// A member's installed packages would be a stale copy.
			if err := os.RemoveAll(filepath.Join(ws, rel, "node_modules")); err != nil {
				return nil, err
			}
		}
		if err := rewrite(filepath.Join(ws, rel, "package.json"), pnpm.CleanManifest); err != nil {
			return nil, err
		}
	}
	// Any .npmrc can send a scope to another host, and pnpm reads members' ones too.
	return members, filepath.WalkDir(ws, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".npmrc" {
			return os.RemoveAll(p)
		}
		return nil
	})
}

// requireAll unmarks optional packages in the lockfile of what was installed, which rebuild reads.
func requireAll(ws, subdir string) error {
	rel := filepath.Join(subdir, "node_modules", ".pnpm")
	if ok, err := folder(ws, rel, false); err != nil || !ok {
		return err
	}
	return rewrite(filepath.Join(ws, rel, "lock.yaml"), pnpm.Required)
}

func readRegular(p string) ([]byte, error) {
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file (symlinks are refused)", p)
	}
	return os.ReadFile(p)
}

// rewrite filters a file in place, if it is there.
func rewrite(p string, filter func([]byte) ([]byte, error)) error {
	b, err := readRegular(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	out, err := filter(b)
	if err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	if bytes.Equal(out, b) {
		return nil
	}
	return os.WriteFile(p, out, 0o644)
}

// PnpmVersion asks the pnpm beside node for its version and returns the major one, from a directory
// where no project settings apply.
func PnpmVersion(ctx context.Context, t Tools, home string) (int, error) {
	bin := filepath.Join(t.Bin, "pnpm")
	real, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return 0, fmt.Errorf("pnpm is not beside node in %s: install it into the same Node (npm install -g pnpm@10 or pnpm@12), or pass --tool-root", t.Bin)
	}
	// It has to be visible inside the sandbox, which sees /usr and the tool folders only.
	visible := within("/usr", real) || within(t.Bin, real)
	for _, dir := range t.Mounts {
		if d, err := filepath.EvalSymlinks(dir); err == nil {
			visible = visible || within(d, real)
		}
	}
	if !visible {
		return 0, fmt.Errorf("%s points outside the Node install, to %s: install pnpm into the same Node, or pass --tool-root", bin, real)
	}
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=" + t.Bin + ":" + basePath, "HOME=" + home,
		"npm_config_manage_package_manager_versions=false", "pnpm_config_pm_on_fail=ignore"}
	b, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("pnpm --version: %w", err)
	}
	v := strings.TrimSpace(string(b))
	if major, ok := supportedPnpm(v); ok {
		return major, nil
	}
	return 0, fmt.Errorf("pnpm %s is not supported: 10.34 or later of 10, or 12.31 or later of 12, is needed", v)
}

// supportedPnpm allows the versions that were tried: later minors of 10 and of 12.
func supportedPnpm(version string) (major int, ok bool) {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return major, err1 == nil && err2 == nil && (major == 10 && minor >= 34 || major == 12 && minor >= 31)
}
