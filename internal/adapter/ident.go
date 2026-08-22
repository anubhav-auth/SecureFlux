// internal/adapter/ident.go
package adapter

import (
	"fmt"
	"regexp"
)

// AUDIT FIX #3: identifiers are interpolated into quoted SQL across all
// adapters. Validate-and-reject (rather than dialect-specific escaping)
// guarantees no interpolated name can break out of quoting.

// identRe allows unquoted-safe identifiers only: letters, digits, underscores,
// dollar signs, with optional one-level schema qualification ("public.users").
var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

const maxIdentifierLength = 128

// ValidateIdentifier rejects resource/collection names that cannot be safely
// interpolated into quoted SQL identifiers. Call BEFORE any fmt.Sprintf or
// string concatenation builds a query.
func ValidateIdentifier(name string) error {
	if name == "" {
		return fmt.Errorf("identifier is empty")
	}
	if len(name) > maxIdentifierLength {
		return fmt.Errorf("identifier %q exceeds %d characters", name, maxIdentifierLength)
	}
	if !identRe.MatchString(name) {
		return fmt.Errorf("identifier %q contains unsupported characters", name)
	}
	return nil
}

// ValidateColumns validates a column list, returning an error naming the
// first offending column.
func ValidateColumns(cols []string) error {
	for _, c := range cols {
		if err := ValidateIdentifier(c); err != nil {
			return fmt.Errorf("column: %w", err)
		}
	}
	return nil
}
