package facts

import (
	"slices"
	"testing"
)

// A lookup that carries a secret has a different name in every run, so no name is seen in all of the
// new runs. The domain it goes to is.
func TestLookupsWithChangingNamesAreReportedByDomain(t *testing.T) {
	dns := func(names ...string) (f []Fact) {
		for _, n := range names {
			f = append(f, Fact{Type: DNSQuery, Value: n})
		}
		return f
	}
	for _, c := range []struct {
		name     string
		old, new [][]Fact
		want     []string
	}{
		{"secret in one label", nil,
			[][]Fact{dns("canary-1111.exfil.invalid"), dns("canary-2222.exfil.invalid")}, []string{"*.exfil.invalid"}},
		{"secret in chunks", nil,
			[][]Fact{dns("aaaa.bb.drop.exfil.invalid"), dns("cccc.dd.drop.exfil.invalid")}, []string{"*.drop.exfil.invalid"}},
		{"the old side used the domain", [][]Fact{dns("api.example.invalid"), dns("api.example.invalid")},
			[][]Fact{dns("aaaa.example.invalid"), dns("bbbb.example.invalid")}, nil},
		{"old names vary too", [][]Fact{dns("x1.cdn.invalid"), dns("x2.cdn.invalid")},
			[][]Fact{dns("y1.cdn.invalid"), dns("y2.cdn.invalid")}, nil},
		{"a stable name is reported as itself", nil,
			[][]Fact{dns("c2.exfil.invalid"), dns("c2.exfil.invalid")}, []string{"c2.exfil.invalid"}},
		{"the old side used only the domain itself", [][]Fact{dns("own.invalid.example"), dns("own.invalid.example")},
			[][]Fact{dns("aa.own.invalid.example"), dns("bb.own.invalid.example")}, []string{"*.own.invalid.example"}},
		{"not in every new run", nil,
			[][]Fact{dns("aaaa.exfil.invalid"), nil}, nil},
		{"nothing is made of a top-level domain", nil,
			[][]Fact{dns("aaaa.invalid"), dns("bbbb.invalid")}, nil},
	} {
		old := c.old
		if old == nil {
			old = [][]Fact{nil, nil}
		}
		var got []string
		for _, f := range Compare(old, c.new).Added {
			got = append(got, f.Value)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Encoded data has characters no host name has, and must not make the lookup disappear.
func TestDNSNameWithEncodingCharacters(t *testing.T) {
	fs := extract(t, `1 sendto(18, "\315n\1\0\0\1\0\0\0\0\0\0\6ab+/==\5exfil\7invalid\0\0\1\0\1", 38, 0, NULL, 0) = 38
`)
	if len(fs) != 1 || !has(fs, DNSQuery, "ab+/==.exfil.invalid") {
		t.Fatalf("%v", fs)
	}
}

// A label can hold any byte, and no byte may make the lookup disappear. Those that are not part of a
// name are escaped, so that the name stays on one line and a dot inside a label does not split it.
func TestDNSNameWithAnyByte(t *testing.T) {
	fs := extract(t, `1 sendto(18, "\315n\1\0\0\1\0\0\0\0\0\0\6a b.\200\n\5exfil\7invalid\0\0\1\0\1", 38, 0, NULL, 0) = 38
`)
	if len(fs) != 1 || !has(fs, DNSQuery, `a\032b\046\128\010.exfil.invalid`) {
		t.Fatalf("%v", fs)
	}
}
