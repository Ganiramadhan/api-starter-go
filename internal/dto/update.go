package dto

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// UnmarshalJSON preserves omitted-field updates while rejecting ambiguous null
// and empty values. Photos are cleared through the existing DELETE endpoint.
func (r *UpdateUserRequest) UnmarshalJSON(data []byte) error {
	type plain UpdateUserRequest
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(fields) == 0 {
		return errors.New("update must contain at least one field")
	}
	for _, raw := range fields {
		var text string
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return errors.New("update fields cannot be null")
		}
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return errors.New("update fields cannot be empty")
		}
	}
	value.Name = strings.TrimSpace(value.Name)
	*r = UpdateUserRequest(value)
	return nil
}

func (r *CreateUserRequest) Normalize() { r.Name = strings.TrimSpace(r.Name) }
func (r *RegisterRequest) Normalize()   { r.Name = strings.TrimSpace(r.Name) }
