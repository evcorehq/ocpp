package postgres

import (
	"encoding/json"
	"fmt"
)

// decodeTriggers returns the instructions of the CSMS that a station_state row
// holds.
//
// A core of the version before migration 0015 can run beside this one while an
// upgrade replaces it, and it stores only the Action of each instruction. Such
// a one gets the same meaning as in the migration.
func decodeTriggers[Instruction any](
	stored json.RawMessage,
) ([]Instruction, error) {
	var items []trigger[Instruction]

	err := json.Unmarshal(stored, &items)
	if err != nil {
		return nil, fmt.Errorf("postgres: decode triggers: %w", err)
	}

	instructions := make([]Instruction, len(items))
	for index, item := range items {
		instructions[index] = item.instruction
	}

	return instructions, nil
}

// trigger is one instruction in a row, in the new or in the old form.
type trigger[Instruction any] struct {
	instruction Instruction
}

// UnmarshalJSON implements [json.Unmarshaler].
func (t *trigger[Instruction]) UnmarshalJSON(data []byte) error {
	var action string

	err := json.Unmarshal(data, &action)
	if err == nil {
		data, err = json.Marshal(
			map[string]any{"action": action, "accepted": true},
		)
		if err != nil {
			return err //nolint:wrapcheck // decodeTriggers wraps it.
		}
	}

	//nolint:wrapcheck // decodeTriggers wraps it.
	return json.Unmarshal(data, &t.instruction)
}
