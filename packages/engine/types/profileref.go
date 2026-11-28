package types

import (
	"encoding/json"
	"errors"
)

// UnmarshalJSON accepts either a bare profile ID string or an object.
func (p *ProfileRef) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		if s == "" {
			return errors.New("empty profile id")
		}
		*p = ProfileRef{ID: s}
		return nil
	}
	type plain ProfileRef
	var v plain
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*p = ProfileRef(v)
	return nil
}
