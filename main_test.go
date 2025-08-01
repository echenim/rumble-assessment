package main

import (
	"reflect"
	"testing"
)

// TestMaskPAN covers various PAN masking cases.
func TestMaskPAN(t *testing.T) {
	tests := []struct {
		name string
		pan  string
		want string
	}{
		{"Normal PAN", "1234567890123456", "************3456"},
		{"Short PAN", "1234", "1234"},
		{"Empty PAN", "", ""},
		{"Odd Length PAN", "1234567", "***4567"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MaskPAN(tt.pan)
			if got != tt.want {
				t.Errorf("MaskPAN(%q) = %q, want %q", tt.pan, got, tt.want)
			}
		})
	}
}

// Helper to compare slices in tests
func equalTransactions(a, b []Transaction) bool {
	return reflect.DeepEqual(a, b)
}
