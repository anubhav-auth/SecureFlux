package audit

import (
	"regexp"
	"strings"
	"unicode"
)

type PatternType string

const (
	PatternEmail      PatternType = "email"
	PatternPhone      PatternType = "phone_us"
	PatternSSN        PatternType = "ssn"
	PatternCreditCard PatternType = "credit_card_luhn"
)

var (
	// Simple regex for detection (can be refined)
	emailRegex = regexp.MustCompile(`(?i)^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}$`)
	// US Phone: (123) 456-7890 or 123-456-7890
	phoneRegex = regexp.MustCompile(`^(\+\d{1,2}\s)?\(?\d{3}\)?[\s.-]?\d{3}[\s.-]?\d{4}$`)
	// SSN: 000-00-0000
	ssnRegex   = regexp.MustCompile(`^\d{3}-\d{2}-\d{4}$`)
)

// Matcher checks if a value matches a specific PII pattern
func Match(val interface{}) PatternType {
	strVal, ok := val.(string)
	if !ok {
		// Attempt to convert bytes (e.g., from DB) to string
		if b, ok := val.([]byte); ok {
			strVal = string(b)
		} else {
			return ""
		}
	}
	
	// Trim whitespace for cleaner matching
	strVal = strings.TrimSpace(strVal)
	if strVal == "" {
		return ""
	}

	if emailRegex.MatchString(strVal) {
		return PatternEmail
	}
	if phoneRegex.MatchString(strVal) {
		return PatternPhone
	}
	if ssnRegex.MatchString(strVal) {
		return PatternSSN
	}
	// Check Luhn last (computationally more expensive than regex)
	if isCreditCard(strVal) {
		return PatternCreditCard
	}

	return ""
}

// isCreditCard validates numbers using the Luhn algorithm
func isCreditCard(s string) bool {
	// Strip spaces and dashes
	clean := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)

	if len(clean) < 13 || len(clean) > 19 {
		return false
	}

	sum := 0
	alternate := false
	for i := len(clean) - 1; i >= 0; i-- {
		n := int(clean[i] - '0')
		if alternate {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		alternate = !alternate
	}
	return sum%10 == 0
}