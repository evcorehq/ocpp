package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/evcorehq/ocpp/postgres/gen"
)

// findVariables returns the stored reports of station with the keys.
func findVariables(
	ctx context.Context,
	queries scopedQueries,
	station, subprotocol string,
	keys []string,
) ([]json.RawMessage, error) {
	if len(keys) == empty {
		return nil, nil
	}

	keyList, err := json.Marshal(keys)
	if err != nil {
		return nil, fmt.Errorf(wrapVariables, err)
	}

	found, err := queries.FindVariables(ctx, gen.FindVariablesParams{
		OperatorID:  queries.operatorID,
		Identity:    station,
		Subprotocol: subprotocol,
		Keys:        keyList,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: find variables: %w", err)
	}

	return found, nil
}
