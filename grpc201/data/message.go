package data

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/internal/pbconv"
	"github.com/evcorehq/ocpp/internal/pbjson"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/transaction"
	"github.com/evcorehq/ocpp201messages/metervalues"
	"github.com/evcorehq/ocpp201messages/notifyreport"
	"github.com/evcorehq/ocpp201messages/transactionevent"
	types "github.com/evcorehq/ocpp201types"
	pb "github.com/evcorehq/ocppapi/ocpp201/data"
	"github.com/evcorehq/ocppapi/ocpp201/messages"
	reports21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	pbtypes "github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func newChargingStation(
	station chargingstation.ChargingStation,
) (*pb.ChargingStation, error) {
	answer := new(pb.ChargingStation)

	err := setBoot(answer, station)
	if err != nil {
		return nil, err
	}

	answer.StationId = station.Identity().Value()

	answer.Connectors, err = convert(station.Statuses(), newConnector)
	if err != nil {
		return nil, err
	}

	answer.MeterValues, err = convert(station.MeterValues(), newMeterValues)
	if err != nil {
		return nil, err
	}

	return answer, nil
}

// setBoot sets the last boot of the Charging Station and its answer, if any.
func setBoot(
	answer *pb.ChargingStation,
	station chargingstation.ChargingStation,
) error {
	request, booted := station.LastBoot()
	if !booted {
		return nil
	}

	boot, err := pbconv.FromRequest(
		request,
		new(messages.BootNotificationRequest),
	)
	if err != nil {
		return err
	}

	status := fmt.Sprintf(
		`{"registrationStatus":%q}`, station.RegistrationStatus(),
	)

	err = pbjson.FromJSON(json.RawMessage(status), answer)
	if err != nil {
		return fmt.Errorf("registration status: %w", err)
	}

	answer.BootNotification = boot

	return nil
}

func newConnector(report chargingstation.StatusReport) (*pb.Connector, error) {
	request, err := pbconv.FromRequest(
		report.Request, new(messages.StatusNotificationRequest),
	)
	if err != nil {
		return nil, err
	}

	return &pb.Connector{
		StatusNotification: request,
		ReceivedAt:         timestamppb.New(report.ReceivedAt),
	}, nil
}

func newMeterValues(
	request metervalues.Request,
) (*messages.MeterValuesRequest, error) {
	return pbconv.FromRequest(request, new(messages.MeterValuesRequest))
}

// newTransaction returns a transaction with all its events.
func newTransaction(found transaction.Transaction) (*pb.Transaction, error) {
	answer, err := newListedTransaction(found)
	if err != nil {
		return nil, err
	}

	answer.Updated, err = convert(found.Updated(), newTransactionEvent)
	if err != nil {
		return nil, err
	}

	return answer, nil
}

// newListedTransaction returns a transaction with only its first and its last
// event.
func newListedTransaction(
	found transaction.Transaction,
) (*pb.Transaction, error) {
	started, err := optionalEvent(found.Started())
	if err != nil {
		return nil, err
	}

	ended, err := optionalEvent(found.Ended())
	if err != nil {
		return nil, err
	}

	return &pb.Transaction{
		TransactionId: found.TransactionId().Value(),
		Started:       started,
		Ended:         ended,
		Updated:       nil,
	}, nil
}

// optionalEvent returns the event, or nil when the CSMS has not received it.
//
//nolint:revive // Started and Ended return the flag.
func optionalEvent(
	event transactionevent.Request,
	received bool,
) (*messages.TransactionEventRequest, error) {
	if !received {
		return nil, nil //nolint:nilnil // The field stays unset.
	}

	return newTransactionEvent(event)
}

func newTransactionEvent(
	event transactionevent.Request,
) (*messages.TransactionEventRequest, error) {
	return pbconv.FromRequest(event, new(messages.TransactionEventRequest))
}

// noReports is the length of an empty list.
const noReports = 0

// newVariables returns the reports as the reportData of a NotifyReportRequest,
// because the JSON of the spec is defined for whole messages. The Data API
// gives them in the form of OCPP 2.1, which only adds the optional maxElements
// (VariableCharacteristicsType).
func newVariables(
	reports []types.ReportDataType,
) ([]*pbtypes.ReportDataType, error) {
	if len(reports) == noReports {
		return nil, nil
	}

	request, err := notifyreport.NewRequest(notifyreport.RequestFields{
		RequestId:   types.Integer{},
		GeneratedAt: types.DateTime{},
		Tbc:         nil,
		SeqNo:       types.Integer{},
		ReportData:  reports,
		CustomData:  nil,
	})
	if err != nil {
		return nil, fmt.Errorf("variables: %w", err)
	}

	message, err := pbconv.FromRequest(
		request,
		new(reports21.NotifyReportRequest),
	)
	if err != nil {
		return nil, err
	}

	return message.GetReportData(), nil
}

// convert returns each item as made by newItem.
func convert[T any, M any](
	items []T,
	newItem func(T) (M, error),
) ([]M, error) {
	made := make([]M, len(items))

	for index, item := range items {
		message, err := newItem(item)
		if err != nil {
			return nil, err
		}

		made[index] = message
	}

	return made, nil
}
