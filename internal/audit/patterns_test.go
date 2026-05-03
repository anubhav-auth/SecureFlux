package audit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatchEmail(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected PatternType
	}{
		{"test@example.com", PatternEmail},
		{"TEST.EMAIL+123@example.co.uk", PatternEmail},
		{"not-an-email", ""},
		{"missing@domain", ""},
		{[]byte("byte@example.com"), PatternEmail},
		{12345, ""}, // Not a string or []byte
		{nil, ""},
	}

	for _, tc := range tests {
		t.Run(tc.expected.String(), func(t *testing.T) {
			assert.Equal(t, tc.expected, Match(tc.input))
		})
	}
}

func TestMatchPhone(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected PatternType
	}{
		{"123-456-7890", PatternPhone},
		{"(123) 456-7890", PatternPhone},
		{"+1 123-456-7890", PatternPhone},
		{"1234567890", PatternPhone}, // Matches simple regex without spaces/dashes
		{"not-a-phone", ""},
	}

	for _, tc := range tests {
		t.Run(tc.expected.String(), func(t *testing.T) {
			assert.Equal(t, tc.expected, Match(tc.input))
		})
	}
}

func TestMatchSSN(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected PatternType
	}{
		{"123-45-6789", PatternSSN},
		{"000-00-0000", PatternSSN},
		{"123456789", ""},
		{"123-45-678", ""},
	}

	for _, tc := range tests {
		t.Run(tc.expected.String(), func(t *testing.T) {
			assert.Equal(t, tc.expected, Match(tc.input))
		})
	}
}

func TestIsCreditCard(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"1234567890123452", true}, // Valid Luhn (16 digits)
		{"1234567890123453", false}, // Invalid Luhn
		{"1234-5678-9012-3452", true}, // Valid Luhn with dashes
		{"not-a-cc", false},
		{"123", false}, // Too short
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			assert.Equal(t, tc.expected, isCreditCard(tc.input))
		})
	}
}

func TestMatchCreditCard(t *testing.T) {
	// Should return PatternCreditCard if Luhn passes
	assert.Equal(t, PatternCreditCard, Match("1234567890123452"))
}

func (p PatternType) String() string {
	if p == "" {
		return "empty"
	}
	return string(p)
}
