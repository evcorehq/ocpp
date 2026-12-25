package postgres

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/ocpp201/devicemodel"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/notifyreport"
	types "github.com/evcorehq/ocpp201types"
)

// encode201 returns the stored form of an OCPP 2.0.1 request.
func encode201[Q ocpp201j.RequestPayload](message Q) (json.RawMessage, error) {
	payload, err := ocpp201j.EncodeRequest(message)
	if err != nil {
		return nil, fmt.Errorf("postgres: encode %T: %w", message, err)
	}

	return payload, nil
}

// decode201 returns the OCPP 2.0.1 request of its stored form.
//
//nolint:ireturn // Q is a message type.
func decode201[Q ocpp201j.RequestPayload](payload json.RawMessage) (Q, error) {
	message, err := ocpp201j.DecodeRequest[Q](payload)
	if err != nil {
		return message, fmt.Errorf("postgres: decode %T: %w", message, err)
	}

	return message, nil
}

// decodeAll201 returns the OCPP 2.0.1 requests of their stored forms.
func decodeAll201[Q ocpp201j.RequestPayload](
	payloads []json.RawMessage,
) ([]Q, error) {
	messages := make([]Q, len(payloads))

	for index, payload := range payloads {
		message, err := decode201[Q](payload)
		if err != nil {
			return nil, err
		}

		messages[index] = message
	}

	return messages, nil
}

// report is a NotifyReportRequest that carries stored variables. The JSON of
// the spec is defined for whole messages only.
type report struct {
	GeneratedAt string            `json:"generatedAt"`
	ReportData  []json.RawMessage `json:"reportData"`
	RequestId   int               `json:"requestId"`
	SeqNo       int               `json:"seqNo"`
}

// variable is one item of the query PutVariables.
type variable struct {
	Key    string          `json:"key"`
	Report json.RawMessage `json:"report"`
}

// encodeVariables201 returns the list of the query PutVariables. The reports
// have different keys.
func encodeVariables201(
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

	payload, err := encode201(request)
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

// anyNumber fills the numbers of a report that nothing reads.
const anyNumber = 0

// wrapVariables is the error format of a device model that has no stored form.
const wrapVariables = "postgres: variables: %w"

// decodeVariables201 returns the reports of their stored forms.
func decodeVariables201(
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

	request, err := decode201[notifyreport.Request](payload)
	if err != nil {
		return nil, err
	}

	return request.ReportData(), nil
}
