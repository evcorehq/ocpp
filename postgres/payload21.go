package postgres

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/ocpp21/devicemodel"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocpp21messages/notifyreport"
	types "github.com/evcorehq/ocpp21types"
)

// encode21 returns the stored form of an OCPP 2.1 request.
func encode21[Q ocpp21j.RequestPayload](message Q) (json.RawMessage, error) {
	payload, err := ocpp21j.EncodeRequest(message)
	if err != nil {
		return nil, fmt.Errorf("postgres: encode %T: %w", message, err)
	}

	return payload, nil
}

// decode21 returns the OCPP 2.1 request of its stored form.
//
//nolint:ireturn // Q is a message type.
func decode21[Q ocpp21j.RequestPayload](payload json.RawMessage) (Q, error) {
	message, err := ocpp21j.DecodeRequest[Q](payload)
	if err != nil {
		return message, fmt.Errorf("postgres: decode %T: %w", message, err)
	}

	return message, nil
}

// decodeAll21 returns the OCPP 2.1 requests of their stored forms.
func decodeAll21[Q ocpp21j.RequestPayload](
	payloads []json.RawMessage,
) ([]Q, error) {
	messages := make([]Q, len(payloads))

	for index, payload := range payloads {
		message, err := decode21[Q](payload)
		if err != nil {
			return nil, err
		}

		messages[index] = message
	}

	return messages, nil
}

// encodeVariables21 returns the list of the query PutVariables. The reports
// have different keys.
func encodeVariables21(
	reports []types.ReportDataType,
) (json.RawMessage, error) {
	request, err := notifyreport.NewRequest(notifyreport.RequestFields{
		RequestId:   types.Integer{},
		GeneratedAt: types.DateTime{},
		Tbc:         nil,
		SeqNo:       types.Integer{},
		ReportData:  reports,
		CustomData:  nil,
	})
	if err != nil {
		return nil, fmt.Errorf(wrapVariables, err)
	}

	payload, err := encode21(request)
	if err != nil {
		return nil, err
	}

	var message report

	err = json.Unmarshal(payload, &message)
	if err != nil {
		return nil, fmt.Errorf(wrapVariables, err)
	}

	list := make([]variable, len(reports))
	for index, given := range reports {
		list[index] = variable{
			Key:    string(devicemodel.KeyOf(given)),
			Report: message.ReportData[index],
		}
	}

	encoded, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf(wrapVariables, err)
	}

	return encoded, nil
}

// decodeVariables21 returns the reports of their stored forms.
func decodeVariables21(
	stored []json.RawMessage,
) ([]types.ReportDataType, error) {
	if len(stored) == noRows {
		return nil, nil
	}

	payload, err := json.Marshal(report{
		GeneratedAt: types.DateTime{}.String(),
		ReportData:  stored,
		RequestId:   anyNumber,
		SeqNo:       anyNumber,
	})
	if err != nil {
		return nil, fmt.Errorf(wrapVariables, err)
	}

	request, err := decode21[notifyreport.Request](payload)
	if err != nil {
		return nil, err
	}

	return request.ReportData(), nil
}
