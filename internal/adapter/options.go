// internal/adapter/options.go
package adapter

import "strings"

// AUDIT FIX (dedup): the allow_insecure parse idiom was copy-pasted six
// times across adapter files. InsecureTLS is the single source of truth.
// Accepts "true"/"TRUE"/"True" etc.; anything else is false.
func InsecureTLS(opts map[string]string) bool {
	if opts == nil {
		return false
	}
	return strings.EqualFold(opts["allow_insecure"], "true")
}
