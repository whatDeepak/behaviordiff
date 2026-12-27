// Package pnpm reads the two project files that can make pnpm fetch or run something nobody meant to:
// the lockfile, and the settings in pnpm-workspace.yaml and package.json. Both are filtered by what is
// known to be harmless, so that an entry or a setting never seen before is refused or dropped.
package pnpm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const registry = "https://registry.npmjs.org/"

const oddBreaks = "\u0085\u2028\u2029"

// documents decodes a YAML file that uses none of what pnpm never writes: anchors, aliases, merge
// keys, custom tags and the line breaks only old YAML knows, written out or as escapes. pnpm parses
// with other libraries, which read some of those differently.
func documents(data []byte) ([]*yaml.Node, error) {
	if !utf8.Valid(data) || bytes.ContainsAny(data, oddBreaks) {
		return nil, errors.New("not UTF-8, or has a U+0085, U+2028 or U+2029 character")
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	var out []*yaml.Node
	for {
		var n yaml.Node
		err := d.Decode(&n)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if err := plain(&n); err != nil {
			return nil, err
		}
		// Refuses duplicate keys, which parsing into nodes alone does not.
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, &n)
	}
}

func plain(n *yaml.Node) error {
	switch {
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		return fmt.Errorf("line %d: anchors and aliases are refused", n.Line)
	case n.Tag == "!!merge":
		return fmt.Errorf("line %d: merge keys are refused", n.Line)
	case strings.ContainsAny(n.Value, oddBreaks):
		return fmt.Errorf("line %d: a value holds a U+0085, U+2028 or U+2029 character", n.Line)
	case n.Style&yaml.TaggedStyle != 0:
		return fmt.Errorf("line %d: tags are refused", n.Line)
	}
	for _, c := range n.Content {
		if err := plain(c); err != nil {
			return err
		}
	}
	return nil
}

type lockfile struct {
	Version   string                    `yaml:"lockfileVersion"`
	Importers map[string]yaml.Node      `yaml:"importers"`
	Packages  map[string]map[string]any `yaml:"packages"`
	Snapshots map[string]any            `yaml:"snapshots"`
}

// encode writes checked documents back out as JSON, which is YAML that every parser reads alike.
// What pnpm is given therefore holds exactly the values that were checked, and no comments.
func encode(docs []*yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	for _, n := range docs {
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return nil, err
		}
		if len(docs) > 1 {
			out.WriteString("---\n")
		}
		out.Write(append(b, '\n'))
	}
	return out.Bytes(), nil
}

func readLock(data []byte) ([]lockfile, error) {
	docs, err := documents(data)
	if err != nil {
		return nil, fmt.Errorf("pnpm-lock.yaml: %w", err)
	}
	return decodeLock(docs)
}

func decodeLock(docs []*yaml.Node) ([]lockfile, error) {
	if len(docs) == 0 {
		return nil, errors.New("pnpm-lock.yaml is empty")
	}
	out := make([]lockfile, len(docs))
	for i, n := range docs {
		if err := n.Decode(&out[i]); err != nil {
			return nil, fmt.Errorf("pnpm-lock.yaml: %w", err)
		}
		if out[i].Version != "9.0" {
			return nil, fmt.Errorf("pnpm-lock.yaml has lockfileVersion %q: only 9.0 is supported", out[i].Version)
		}
	}
	return out, nil
}

// CheckLock refuses a lockfile that would make pnpm fetch anything but registry packages: every
// entry must be one of those with its integrity hash, or a local file or directory. It returns the
// lockfile written again from what was checked, which is what pnpm must be given.
func CheckLock(data []byte) ([]byte, error) {
	docs, err := documents(data)
	if err != nil {
		return nil, fmt.Errorf("pnpm-lock.yaml: %w", err)
	}
	locks, err := decodeLock(docs)
	if err != nil {
		return nil, err
	}
	for _, l := range locks {
		for name, entry := range l.Packages {
			if !allowed(entry["resolution"]) {
				return nil, fmt.Errorf("pnpm-lock.yaml: %s is not a registry package or a local one (git, URL and runtime dependencies are refused)", name)
			}
		}
	}
	return encode(docs)
}

// Required returns the lockfile with no package marked optional. pnpm says nothing when the install
// script of an optional one fails.
func Required(data []byte) ([]byte, error) {
	docs, err := documents(data)
	if err != nil {
		return nil, err
	}
	var drop func(*yaml.Node)
	drop = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			var kept []*yaml.Node
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value != "optional" || n.Content[i+1].Tag != "!!bool" {
					kept = append(kept, n.Content[i], n.Content[i+1])
				}
			}
			n.Content = kept
		}
		for _, c := range n.Content {
			drop(c)
		}
	}
	for _, n := range docs {
		drop(n)
	}
	return encode(docs)
}

func allowed(resolution any) bool {
	r, ok := resolution.(map[string]any)
	if !ok {
		return false
	}
	has := map[string]string{}
	for k, v := range r {
		s, ok := v.(string)
		if !ok || (k != "integrity" && k != "tarball" && k != "type" && k != "directory") {
			return false
		}
		has[k] = s
	}
	if has["type"] != "" || has["directory"] != "" {
		return has["type"] == "directory" && has["directory"] != "" && has["integrity"] == "" && has["tarball"] == ""
	}
	switch t := has["tarball"]; {
	case strings.HasPrefix(t, "file:"):
		return true
	case t == "" || strings.HasPrefix(t, registry):
		return has["integrity"] != ""
	}
	return false
}

// Members returns a workspace's member folders, relative to the lockfile. Whoever wrote the lockfile
// chose these paths, so one that is not a plain path below it is refused.
func Members(data []byte) ([]string, error) {
	docs, err := readLock(data)
	if err != nil {
		return nil, err
	}
	var out []string
	// The project's own document is the last one.
	for k := range docs[len(docs)-1].Importers {
		if k == "." {
			continue
		}
		if !filepath.IsLocal(k) || path.Clean(k) != k {
			return nil, fmt.Errorf("workspace member %q is not a path inside the project", k)
		}
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

// Settings that shape the installed tree, and nothing that runs code, changes where packages come
// from or decides which scripts run.
var workspaceKeys = []string{"packages", "catalog", "catalogs", "overrides", "patchedDependencies",
	"packageExtensions", "peerDependencyRules", "autoInstallPeers", "excludeLinksFromLockfile",
	"injectWorkspacePackages", "dedupeInjectedDeps", "dedupePeerDependents", "dedupeDirectDeps",
	"peersSuffixMaxLength", "ignoredOptionalDependencies", "linkWorkspacePackages",
	"hoist", "hoistPattern", "publicHoistPattern", "shamefullyHoist"}

var manifestKeys = []string{"overrides", "patchedDependencies", "packageExtensions", "peerDependencyRules",
	"ignoredOptionalDependencies"}

// CleanWorkspace returns pnpm-workspace.yaml with only the settings above.
func CleanWorkspace(data []byte) ([]byte, error) {
	docs, err := documents(data)
	if err != nil {
		return nil, fmt.Errorf("pnpm-workspace.yaml: %w", err)
	}
	if len(docs) > 1 {
		return nil, errors.New("pnpm-workspace.yaml has more than one YAML document")
	}
	kept := &yaml.Node{Kind: yaml.MappingNode}
	if len(docs) == 1 && len(docs[0].Content) == 1 {
		switch top := docs[0].Content[0]; {
		case top.Kind == yaml.MappingNode:
			for i := 0; i+1 < len(top.Content); i += 2 {
				if k := top.Content[i]; k.Tag == "!!str" && slices.Contains(workspaceKeys, k.Value) {
					kept.Content = append(kept.Content, k, top.Content[i+1])
				}
			}
		case top.Tag != "!!null":
			return nil, errors.New("pnpm-workspace.yaml is not a mapping")
		}
	}
	return encode([]*yaml.Node{kept})
}

// CleanManifest returns package.json with its "pnpm" field cut down to the settings above. Everything
// else stays byte for byte, since a project's own tests may check its formatting.
func CleanManifest(data []byte) ([]byte, error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if !json.Valid(data) {
		return nil, errors.New("package.json is not valid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("package.json is not an object")
	}
	var out []byte
	done := 0
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		if name != "pnpm" {
			continue
		}
		var field map[string]json.RawMessage
		clean := json.Unmarshal(v, &field) == nil && field != nil
		for k := range field {
			clean = clean && slices.Contains(manifestKeys, k)
		}
		if clean {
			continue
		}
		var kept []string
		for _, k := range manifestKeys {
			if value, ok := field[k]; ok {
				kept = append(kept, fmt.Sprintf("%q:%s", k, value))
			}
		}
		end := int(d.InputOffset())
		out = append(out, data[done:end-len(v)]...)
		out = append(out, "{"+strings.Join(kept, ",")+"}"...)
		done = end
	}
	return append(out, data[done:]...), nil
}
