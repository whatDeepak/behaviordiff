package facts

import "regexp"

// Normalization rules v0. Each one is justified in docs/decisions.md with the example behind it.
var (
	reTmp    = regexp.MustCompile(`/tmp/[^/\s"']+`)
	reCanary = regexp.MustCompile(`CANARY-[0-9a-f]{24}`)
	reHex    = regexp.MustCompile(`[0-9a-f]{12,}`)
	reNpmLog = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T[\d_.:-]+Z?`)
	reNum    = regexp.MustCompile(`\b\d{4,}\b`)
)

// Norm applies the string rules to one argument or path.
func Norm(s string) string {
	s = reTmp.ReplaceAllString(s, "/tmp/<tmp>")
	s = reCanary.ReplaceAllString(s, "CANARY-<tok>")
	s = reNpmLog.ReplaceAllString(s, "<ts>")
	s = reHex.ReplaceAllString(s, "<hex>")
	s = reNum.ReplaceAllString(s, "<n>")
	return s
}
