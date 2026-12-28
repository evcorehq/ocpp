//go:build !functional && !integration

package pbconv

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/reflect/protoreflect"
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
	// underscore separates the words of a proto enum value name.
	underscore = "_"
	// negative is a nanosecond count that proto rejects.
	negative = -1
	// noNanos is the nanoseconds of the test time.
	noNanos = 0
	// first is the index of the only meter value and sampled value.
	first = 0
	// accepted and none are proto AuthorizationStatus values.
	accepted = pb.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED
	none     = pb.AuthorizationStatus_AUTHORIZATION_STATUS_UNSPECIFIED
)

// The proto value of each spec value is its place in the spec's list plus
// one, and the way back gives the same spec value.
func TestEnum_roundTrip(t *testing.T) {
	t.Parallel()

	for i, want := range registrationStatuses() {
		number := ProtoValue[pb.RegistrationStatus](
			want, registrationStatuses(),
		)
		if int(number) != i+enumOffset {
			t.Errorf("%s = %d, want %d", want, number, i+enumOffset)
		}

		got, err := RegistrationStatus(field, number)
		if err != nil || got != want {
			t.Errorf("RegistrationStatus(%d) = %s, %v", number, got, err)
		}
	}
}

// A spec value that is not in the list, and nil, give UNSPECIFIED.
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

// UNSPECIFIED and numbers past the list are no spec value.
func TestSpecValue_unspecified(t *testing.T) {
	t.Parallel()

	for _, number := range []pb.DataTransferStatus{unspecified, beyond} {
		_, err := DataTransferStatus(field, number)
		if !errors.Is(err, ErrUnspecified) {
			t.Errorf("DataTransferStatus(%d) err = %v", number, err)
		}
	}
}

// upperSnake returns a name in upper snake case, as ocppapi names its enum
// values: "ConcurrentTx" gives "CONCURRENT_TX", "L1-N" gives "L1_N".
func upperSnake(name string) string {
	exceptions := map[string]string{
		"SoC": "SOC", "kWh": "KWH", "kW": "KW", "kVA": "KVA",
	}
	if snake, ok := exceptions[name]; ok {
		return snake
	}

	boundary := regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z])([A-Z][a-z])`)
	name = strings.NewReplacer(".", underscore, "-", underscore).Replace(name)
	name = boundary.ReplaceAllString(name, "${1}${3}_${2}${4}")

	return strings.ToUpper(name)
}

// checkList checks that the spec value at index i of a list has the proto
// enum number i+1, and that the proto name ends with the spec value.
func checkList[S ~string](
	t *testing.T,
	all []S,
	enum protoreflect.EnumDescriptor,
) {
	t.Helper()

	values := enum.Values()
	if values.Len() != len(all)+enumOffset {
		t.Errorf("%s: %d proto values for %d spec values",
			enum.Name(), values.Len(), len(all))

		return
	}

	for i, value := range all {
		number := protoreflect.EnumNumber(i + enumOffset)
		name := string(values.ByNumber(number).Name())

		if !strings.HasSuffix(name, underscore+upperSnake(string(value))) {
			t.Errorf("%s: %s has proto name %s", enum.Name(), value, name)
		}
	}
}

// Each list holds the spec values in the order of the proto enum.
func TestLists_matchProto(t *testing.T) {
	t.Parallel()

	enums := pb.File_ocppapi_ocpp16_types_v1_types_proto.Enums()

	checkList(t, authorizationStatuses(), enums.ByName("AuthorizationStatus"))
	checkList(t, dataTransferStatuses(), enums.ByName("DataTransferStatus"))
	checkList(t, registrationStatuses(), enums.ByName("RegistrationStatus"))
	checkList(t, reasons(), enums.ByName("Reason"))
	checkList(t, readingContexts(), enums.ByName("ReadingContext"))
	checkList(t, valueFormats(), enums.ByName("ValueFormat"))
	checkList(t, measurands(), enums.ByName("Measurand"))
	checkList(t, phases(), enums.ByName("Phase"))
	checkList(t, locations(), enums.ByName("Location"))
	checkList(t, unitsOfMeasure(), enums.ByName("UnitOfMeasure"))
	checkList(t, errorCodes(), enums.ByName("ChargePointErrorCode"))
	checkList(t, chargePointStatuses(), enums.ByName("ChargePointStatus"))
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

// time0 is the test time.
func time0() time.Time {
	return time.Unix(seconds, noNanos).UTC()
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

// MeterValues copies every sampled value with its optional fields
// (sections 7.33 and 7.43).
func TestMeterValues(t *testing.T) {
	t.Parallel()

	unit := types.UnitOfMeasureKWh

	sampled, err := types.NewSampledValue(types.SampledValueFields{
		Value: "1.5", Context: nil, Format: nil, Measurand: nil,
		Phase: nil, Location: nil, Unit: &unit,
	})
	if err != nil {
		t.Fatal(err)
	}

	timestamp, err := types.NewDateTime("2026-12-21T13:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	meter, err := types.NewMeterValue(types.MeterValueFields{
		Timestamp: timestamp, SampledValue: []types.SampledValue{sampled},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := MeterValues([]types.MeterValue{meter})
	value := got[first].GetSampledValue()[first]

	if value.GetValue() != "1.5" ||
		value.GetUnit() != pb.UnitOfMeasure_UNIT_OF_MEASURE_KWH ||
		value.GetContext() != pb.ReadingContext_READING_CONTEXT_UNSPECIFIED {
		t.Errorf("sampledValue = %v", value)
	}
}
