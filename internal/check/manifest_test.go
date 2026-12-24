package check

import "testing"

// The old side must get the head's file as written, with only the dependencies of the base: a
// project's own tests may check how package.json is formatted.
func TestBaseManifestKeepsTheFileAsWritten(t *testing.T) {
	head := "{\n\t\"name\": \"x\",\n\t\"version\": \"1.0.0\",\n\t\"dependencies\": { \"a\": \"2.0.0\" },\n\t\"files\": [\"index.js\"],\n\t\"scripts\": {\"test\": \"node t.js\"}\n}\n"
	for _, c := range []struct{ name, base, want string }{
		{"changed version",
			"{\n\t\"name\": \"x\",\n\t\"dependencies\": { \"a\": \"1.0.0\" }\n}\n",
			"{\n\t\"name\": \"x\",\n\t\"version\": \"1.0.0\",\n\t\"dependencies\": { \"a\": \"1.0.0\" },\n\t\"files\": [\"index.js\"],\n\t\"scripts\": {\"test\": \"node t.js\"}\n}\n"},
		{"field only in head",
			"{}",
			"{\n\t\"name\": \"x\",\n\t\"version\": \"1.0.0\",\n\t\"files\": [\"index.js\"],\n\t\"scripts\": {\"test\": \"node t.js\"}\n}\n"},
		{"field only in base",
			`{"dependencies": { "a": "2.0.0" }, "overrides": {"b": "1"}}`,
			"{\n\t\"name\": \"x\",\n\t\"version\": \"1.0.0\",\n\t\"dependencies\": { \"a\": \"2.0.0\" },\n\t\"files\": [\"index.js\"],\n\t\"scripts\": {\"test\": \"node t.js\"},\n\t\"overrides\": {\"b\": \"1\"}\n}\n"},
	} {
		got, err := baseManifest([]byte(c.base), []byte(head))
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, got, c.want)
		}
	}
}
