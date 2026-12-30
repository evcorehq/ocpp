//go:build !functional && !integration

package pbconv

import (
	"errors"
	"testing"
	"time"

	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppapi/ocpp16/decider"
	"github.com/evcorehq/ocppapi/ocpp16/events"
	pb "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// field is the field name in the errors of these tests.
	field = "f"
	// tooLong is a parentIdTag longer than CiString20 allows (section 7.15).
	tooLong = "123456789012345678901"
	// seconds is a test time, 2026-12-21 13:00 UTC.
	seconds = 1797858000
	// beyond is a proto enum number that no spec value has.
	beyond = 99
	// negative is a nanosecond count that proto rejects.
	negative = -1
	// noNanos is the nanoseconds of the test time.
	noNanos = 0
	// accepted and none are proto AuthorizationStatus values.
	accepted = pb.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED
	none     = pb.AuthorizationStatus_AUTHORIZATION_STATUS_UNSPECIFIED
)

// checkEnum checks that each value of the proto enum P is a value of the
// enumeration S of the spec, and that both directions agree.
func checkEnum[P protoEnum, S ~string](
	t *testing.T, parse func(string) (S, error),
) {
	t.Helper()

	var none P

	values := none.Descriptor().Values()

	for index := range values.Len() {
		number := P(values.Get(index).Number())
		if number != none {
			checkValue(t, number, parse)
		}
	}
}

func checkValue[P protoEnum, S ~string](
	t *testing.T, number P, parse func(string) (S, error),
) {
	t.Helper()

	value, err := SpecValue[S](field, number)
	if err != nil {
		t.Errorf("SpecValue(%v): %v", number, err)
	}

	_, err = parse(string(value))
	if err != nil {
		t.Errorf("%v: %v", number, err)
	}

	if back := ProtoValue[P](value); back != number {
		t.Errorf("ProtoValue(%s) = %v, want %v", value, back, number)
	}
}

// Each enumeration of the APIs has the values of the spec (chapter 7, and the
// Security Whitepaper).
func TestEnum_matchesSpec(t *testing.T) {
	t.Parallel()

	checkEnum[pb.AuthorizationStatus](t, types.ParseAuthorizationStatus)
	checkEnum[pb.DataTransferStatus](t, types.ParseDataTransferStatus)
	checkEnum[pb.RegistrationStatus](t, types.ParseRegistrationStatus)
	checkEnum[pb.Reason](t, types.ParseReason)
	checkEnum[pb.ReadingContext](t, types.ParseReadingContext)
	checkEnum[pb.ValueFormat](t, types.ParseValueFormat)
	checkEnum[pb.Measurand](t, types.ParseMeasurand)
	checkEnum[pb.Phase](t, types.ParsePhase)
	checkEnum[pb.Location](t, types.ParseLocation)
	checkEnum[pb.UnitOfMeasure](t, types.ParseUnitOfMeasure)
	checkEnum[pb.ChargePointErrorCode](t, types.ParseChargePointErrorCode)
	checkEnum[pb.ChargePointStatus](t, types.ParseChargePointStatus)
	checkEnum[events.DiagnosticsStatus](t, types.ParseDiagnosticsStatus)
	checkEnum[events.FirmwareStatus](t, types.ParseFirmwareStatus)
	checkEnum[events.UploadLogStatusEnumType](
		t, types.ParseUploadLogStatusEnumType,
	)
	checkEnum[events.FirmwareStatusEnumType](
		t, types.ParseFirmwareStatusEnumType,
	)
	checkEnum[decider.GenericStatusEnumType](
		t, types.ParseGenericStatusEnumType,
	)
}

// A value that the spec does not have, and nil, give UNSPECIFIED.
func TestProtoValue_unknown(t *testing.T) {
	t.Parallel()

	unknown := types.Reason("Unknown")
	if got := Reason(&unknown); got != pb.Reason_REASON_UNSPECIFIED {
		t.Errorf("Reason(Unknown) = %s", got)
	}

	if got := Reason(nil); got != pb.Reason_REASON_UNSPECIFIED {
		t.Errorf("Reason(nil) = %s", got)
	}
}

// UNSPECIFIED and unknown numbers are no spec value.
func TestSpecValue_unspecified(t *testing.T) {
	t.Parallel()

	for _, number := range []pb.DataTransferStatus{unspecified, beyond} {
		_, err := SpecValue[types.DataTransferStatus](field, number)
		if !errors.Is(err, ErrUnspecified) {
			t.Errorf("SpecValue(%d) err = %v", number, err)
		}
	}
}

// A timestamp becomes a dateTime and back without change.
func TestDateTime_roundTrip(t *testing.T) {
	t.Parallel()

	want := time.Unix(seconds, noNanos).UTC()

	got, err := DateTime(field, timestamppb.New(want))
	if err != nil {
		t.Fatal(err)
	}

	if !Timestamp(got).AsTime().Equal(want) {
		t.Errorf("round trip = %s, want %s", Timestamp(got).AsTime(), want)
	}
}

// RFC 3339 has the year 0000, and an offset can lead to a time before the year
// 1. Such a time becomes the first one of the APIs.
func TestTimestamp_beforeYear1(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"0000-01-01T00:00:00Z", "0001-01-01T00:00:00+01:00",
	} {
		value, err := types.NewDateTime(text)
		if err != nil {
			t.Fatal(err)
		}

		got := Timestamp(value)
		if got.CheckValid() != nil || !got.AsTime().IsZero() {
			t.Errorf("Timestamp(%s) = %v, want the year 1", text, got)
		}
	}
}

// A missing or broken timestamp is an error.
func TestDateTime_invalid(t *testing.T) {
	t.Parallel()

	_, err := DateTime(field, nil)
	if !errors.Is(err, ErrUnspecified) {
		t.Errorf("nil err = %v", err)
	}

	_, err = DateTime(field, broken())
	if err == nil {
		t.Error("an invalid timestamp is accepted")
	}
}

// IdTagInfo checks each field (section 7.27).
func TestIdTagInfo_invalid(t *testing.T) {
	t.Parallel()

	long := tooLong
	info := func(
		expiry *timestamppb.Timestamp,
		parent *string,
		status pb.AuthorizationStatus,
	) *pb.IdTagInfo {
		return &pb.IdTagInfo{
			ExpiryDate:  expiry,
			ParentIdTag: parent,
			Status:      status,
		}
	}
	tests := map[string]*pb.IdTagInfo{
		"nil":           nil,
		"no status":     info(nil, nil, none),
		"long parent":   info(nil, &long, accepted),
		"broken expiry": info(broken(), nil, accepted),
	}

	for name, value := range tests {
		_, err := IdTagInfo(field, value)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// broken returns a timestamp with negative nanoseconds, which proto
// rejects.
func broken() *timestamppb.Timestamp {
	return &timestamppb.Timestamp{Seconds: seconds, Nanos: negative}
}

// Integer takes every int32.
func TestInteger(t *testing.T) {
	t.Parallel()

	got, err := Integer(field, seconds)
	if err != nil || got.Value() != seconds {
		t.Errorf("Integer = %d, %v", got.Value(), err)
	}
}
