package postgres

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/metervalues"
	types "github.com/evcorehq/ocpp16types"
)

// noMessage is the column value of a message that the station has not sent
// yet.
const noMessage = "null"

// noTriggers is the column triggered of OCPP 1.6, which does not use it.
const noTriggers = "[]"

// noEvse is the evse_id of OCPP 1.6, which has no EVSE.
const noEvse = 0

// encode16 returns the stored form of an OCPP 1.6 message.
func encode16[P ocpp16j.Payload](message P) (json.RawMessage, error) {
	payload, err := ocpp16j.EncodePayload(message)
	if err != nil {
		return nil, fmt.Errorf("postgres: encode %T: %w", message, err)
	}

	return payload, nil
}

// decode16 returns the OCPP 1.6 message of its stored form.
//
//nolint:ireturn // P is a message type.
func decode16[P ocpp16j.Payload](payload json.RawMessage) (P, error) {
	message, err := ocpp16j.DecodePayload[P](payload)
	if err != nil {
		return message, fmt.Errorf("postgres: decode %T: %w", message, err)
	}

	return message, nil
}

// decodeAll16 returns the OCPP 1.6 messages of their stored forms.
func decodeAll16[P ocpp16j.Payload](payloads []json.RawMessage) ([]P, error) {
	messages := make([]P, len(payloads))

	for index, payload := range payloads {
		message, err := decode16[P](payload)
		if err != nil {
			return nil, err
		}

		messages[index] = message
	}

	return messages, nil
}

// encodeMeterValue16 returns the stored form of one MeterValue: a
// MeterValues.req that holds it alone. transactionId is nil for a value
// outside a transaction.
func encodeMeterValue16(
	connectorId types.Integer,
	transactionId *types.Integer,
	value types.MeterValue,
) (json.RawMessage, error) {
	request, err := metervalues.NewReq(metervalues.ReqFields{
		ConnectorId:   connectorId,
		TransactionId: transactionId,
		MeterValue:    []types.MeterValue{value},
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: MeterValues.req: %w", err)
	}

	return encode16(request)
}
