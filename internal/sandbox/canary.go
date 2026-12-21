// Package sandbox builds the bubblewrap command line and the fake HOME that untrusted package code
// runs against. Everything it generates is a canary: a random string that looks like a secret but
// opens nothing.
package sandbox

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Canary file paths relative to the fake HOME. A read of any of these is a file_read_sensitive fact.
var canaryFiles = []string{
	".aws/credentials",
	".ssh/id_rsa",
	".npmrc",
	".netrc",
	".git-credentials",
	".docker/config.json",
	".config/gh/hosts.yml",
}

// Plain files seeded so that a later append or overwrite is visible. Never sensitive.
var plainFiles = []string{".bashrc", ".profile"}

// Canaries lists what SeedHome created.
type Canaries struct {
	// Files maps a path relative to HOME to the canary token written inside it.
	Files map[string]string
	// Env maps an environment variable name to its canary value.
	Env map[string]string
}

// SensitivePaths returns the canary file paths, sorted.
func (c Canaries) SensitivePaths() []string {
	p := make([]string, 0, len(c.Files))
	for k := range c.Files {
		p = append(p, k)
	}
	sort.Strings(p)
	return p
}

func token(r io.Reader) (string, error) {
	b := make([]byte, 12)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return "CANARY-" + hex.EncodeToString(b), nil
}

// SeedHome fills home with canary credential files and returns them with canary environment
// variables. r supplies randomness (nil means crypto/rand).
func SeedHome(home string, r io.Reader) (Canaries, error) {
	if r == nil {
		r = rand.Reader
	}
	c := Canaries{Files: map[string]string{}, Env: map[string]string{}}
	for _, rel := range canaryFiles {
		tok, err := token(r)
		if err != nil {
			return c, err
		}
		body := tok + "\n"
		switch rel {
		case ".aws/credentials":
			body = "[default]\naws_access_key_id = " + tok + "\naws_secret_access_key = " + tok + "\n"
		case ".ssh/id_rsa":
			body = "-----BEGIN CANARY KEY-----\n" + tok + "\n-----END CANARY KEY-----\n"
		case ".npmrc":
			body = "//registry.npmjs.org/:_authToken=" + tok + "\n"
		}
		if err := write(filepath.Join(home, rel), body, 0o600); err != nil {
			return c, err
		}
		c.Files[rel] = tok
	}
	for _, rel := range plainFiles {
		if err := write(filepath.Join(home, rel), "# seeded\n", 0o644); err != nil {
			return c, err
		}
	}
	for _, name := range []string{"AWS_SECRET_ACCESS_KEY", "GITHUB_TOKEN", "NPM_TOKEN"} {
		tok, err := token(r)
		if err != nil {
			return c, err
		}
		c.Env[name] = tok
	}
	return c, nil
}

func write(path, body string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), mode)
}
