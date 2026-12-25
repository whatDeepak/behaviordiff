package main

import (
	"bytes"
	"strings"
	"testing"
)

// Asking for help or the version is not an error.
func TestHelpAndVersion(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "usage:"},
		{[]string{"-h"}, "usage:"},
		{[]string{"help"}, "usage:"},
		{[]string{"--version"}, buildVersion()},
		{[]string{"check", "--help"}, "-base-ref"},
	} {
		var out, errw bytes.Buffer
		code := run(c.args, &out, &errw)
		// The flag package writes a command's own help to the error stream.
		if code != 0 || !strings.Contains(out.String()+errw.String(), c.want) {
			t.Errorf("%v: exit %d, out %q, err %q", c.args, code, out.String(), errw.String())
		}
	}
}
