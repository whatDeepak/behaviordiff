package facts

import "testing"

// jest puts each transform cache file in a folder named by the first two characters of its key.
func TestJestCacheFolderIsNormalized(t *testing.T) {
	const dir = "/tmp/jest_rs/jest-transform-cache-0123456789abcdef0123456789abcdef-0123456789abcdef0123456789abcdef/"
	const out = "/tmp/jest_rs/jest-transform-cache-<hex>-<hex>/"
	const key = "31b22493af141d418cb0fe0123456789" // 32 characters
	for in, want := range map[string]string{
		dir + "31/index_" + key:                out + "<xx>/index_<hex>",
		dir + "31/index_" + key + ".map":       out + "<xx>/index_<hex>.map",
		dir + "31/index_" + key + ".123456789": out + "<xx>/index_<hex>.<n>",
		// Not jest's layout, so the folder stays: it does not match the key, is not followed by a
		// key, or is outside a transform cache.
		dir + "52/index_" + key:        out + "52/index_<hex>",
		dir + "31/payload":             out + "31/payload",
		dir + "31/index_" + key + "/x": out + "31/index_<hex>/x",
		"/tmp/other/31/index_" + key:   "/tmp/other/31/index_<hex>",
	} {
		if got := normKeepTmp(in); got != want {
			t.Errorf("normKeepTmp(%q) = %q, want %q", in, got, want)
		}
	}
}
