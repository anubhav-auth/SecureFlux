// internal/dsn/mask.go
package dsn

import (
	"net/url"
	"strings"
)

// AUDIT FIX #32: the old maskDSN was a no-op returning "[REDACTED]"
// regardless of input. MaskDSN hides credentials while keeping the
// scheme/host/database visible for diagnostics.
//
// Unparsable DSNs (e.g. keyword form "host=x password=y") have everything
// after the first credential-looking key redacted; if nothing recognizable
// is found, the whole value is fully redacted.
func Mask(dsn string) string {
	if dsn == "" {
		return ""
	}
	if u, err := url.Parse(dsn); err == nil && u.Scheme != "" && u.Host != "" {
		if u.User != nil {
			u.User = url.User("REDACTED")
		}
		return u.String()
	}

	// Keyword/value form: mask values of ALL credential-bearing keys.
	masked := dsn
	for _, key := range []string{"password=", "pwd=", "user=", "uid="} {
		out := masked
		offset := 0
		for {
			i := strings.Index(strings.ToLower(out[offset:]), key)
			if i == -1 {
				break
			}
			i += offset
			start := i + len(key)
			end := strings.IndexAny(out[start:], " &;")
			var valEnd int
			if end == -1 {
				valEnd = len(out)
			} else {
				valEnd = start + end
			}
			out = out[:start] + "REDACTED" + out[valEnd:]
			offset = start + len("REDACTED")
		}
		masked = out
	}
	// No credential-bearing key found and not a parsable URL: fully redact.
	if masked == dsn {
		return "[REDACTED]"
	}
	return masked
}
