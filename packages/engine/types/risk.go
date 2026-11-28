// Package types defines the typed forms of the OAF v1alpha1 contracts.
// The JSON Schemas in /schemas are normative; these types mirror them.
package types

import (
	"fmt"
	"strings"
)

// Risk is an ordered risk classification. The zero value is invalid.
type Risk int

// Risk levels, in increasing order.
const (
	RiskLow Risk = iota + 1
	RiskMedium
	RiskHigh
	RiskCritical
)

// AllRisks lists the valid risk levels in ascending order.
var AllRisks = []Risk{RiskLow, RiskMedium, RiskHigh, RiskCritical}

func (r Risk) String() string {
	switch r {
	case RiskLow:
		return "low"
	case RiskMedium:
		return "medium"
	case RiskHigh:
		return "high"
	case RiskCritical:
		return "critical"
	}
	return "invalid"
}

// Valid reports whether r is a defined risk level.
func (r Risk) Valid() bool { return r >= RiskLow && r <= RiskCritical }

// ParseRisk parses a risk level name.
func ParseRisk(s string) (Risk, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low":
		return RiskLow, nil
	case "medium":
		return RiskMedium, nil
	case "high":
		return RiskHigh, nil
	case "critical":
		return RiskCritical, nil
	}
	return 0, fmt.Errorf("invalid risk level %q", s)
}

// MarshalText implements encoding.TextMarshaler.
func (r Risk) MarshalText() ([]byte, error) {
	if !r.Valid() {
		return nil, fmt.Errorf("invalid risk level %d", int(r))
	}
	return []byte(r.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (r *Risk) UnmarshalText(b []byte) error {
	v, err := ParseRisk(string(b))
	if err != nil {
		return err
	}
	*r = v
	return nil
}

// MaxRisk returns the higher of two risks.
func MaxRisk(a, b Risk) Risk {
	if a > b {
		return a
	}
	return b
}
