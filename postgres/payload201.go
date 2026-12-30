package postgres

import (
	"encoding/json"
	"errors"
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

// variableLists holds the two lists of the query PutVariables.
type variableLists struct {
	keys, reports json.RawMessage
}

// newVariableLists returns the lists of the reports in payload, a
// NotifyReportRequest, whose keys are keys.
func newVariableLists(
	keys []string,
	payload json.RawMessage,
) (variableLists, error) {
	var message report

	err := json.Unmarshal(payload, &message)
	if err != nil {
		return variableLists{}, fmt.Errorf(wrapVariables, err)
	}

	keyList, keyErr := json.Marshal(keys)
	reportList, reportErr := json.Marshal(
		append([]json.RawMessage{}, message.ReportData...),
	)

	err = errors.Join(keyErr, reportErr)
	if err != nil {
		return variableLists{}, fmt.Errorf(wrapVariables, err)
	}

	return variableLists{keys: keyList, reports: reportList}, nil
}

// encodeVariables201 returns the lists of the query PutVariables. The
// reports have different keys.
func encodeVariables201(
	reports []types.ReportDataType,
) (variableLists, error) {
	request, err := notifyreport.NewRequest(notifyreport.RequestFields{
		RequestId:   types.Integer{},
		GeneratedAt: types.DateTime{},
		Tbc:         nil,
		SeqNo:       types.Integer{},
		ReportData:  reports,
		CustomData:  nil,
	})
	if err != nil {
		return variableLists{}, fmt.Errorf(wrapVariables, err)
	}

	payload, err := encode201(request)
	if err != nil {
		return variableLists{}, err
	}

	keys := make([]string, len(reports))
	for index, given := range reports {
		keys[index] = string(devicemodel.KeyOf(given))
	}

	return newVariableLists(keys, payload)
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
