package facts

import "testing"

// Vitest names its token file by a random UUID, different in every run.
func TestUUIDsAreNormalized(t *testing.T) {
	for in, want := range map[string]string{
		"$HOME/.local/share/vitest/.vitest-secret-token.14.b22493af-141d-418c-b0fe-0123456789ab": "$HOME/.local/share/vitest/.vitest-secret-token.14.<uuid>",
		"/tmp/x/0b8d0159-3b63-455c-9021-5555aaaabbbb.sock":                                       "/tmp/<tmp>/<uuid>.sock",
		"id=c85356b7-1234-5678-9012-abcdefabcdef":                                                "id=<uuid>",
		// Not a UUID: the groups are not 8-4-4-4-12.
		"build-cafe-beef-2026": "build-cafe-beef-<n>",
	} {
		if got := Norm(in); got != want {
			t.Errorf("Norm(%q) = %q, want %q", in, got, want)
		}
	}
}
