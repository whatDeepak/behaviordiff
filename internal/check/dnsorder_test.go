package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
)

// The comment lists only so many of a type, and a package must not be able to choose names that push
// the domain carrying its data off the list.
func TestDomainsAreListedBeforeNames(t *testing.T) {
	var r Report
	for i := range 20 {
		r.Added = append(r.Added, facts.Fact{Type: facts.DNSQuery, Value: fmt.Sprintf("!%02d.npmjs.invalid", i)})
	}
	r.Added = append(r.Added, facts.Fact{Type: facts.DNSQuery, Value: "*.evil.invalid"})
	if md := Markdown(r); !strings.Contains(md, "*.evil.invalid") {
		t.Fatal(md)
	}
}
