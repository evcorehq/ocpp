//go:build !functional && !integration

package pbconv

import (
	"testing"

	pb "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The proto values of a full charging profile.
const (
	profileID = 3
	stack     = 2
	duration  = 3600
	phaseUse  = 3
	startAt   = 0
	purpose   = pb.
			ChargingProfilePurposeType_CHARGING_PROFILE_PURPOSE_TYPE_TX_PROFILE
	kind  = pb.ChargingProfileKindType_CHARGING_PROFILE_KIND_TYPE_RECURRING
	daily = pb.RecurrencyKindType_RECURRENCY_KIND_TYPE_DAILY
	watts = pb.ChargingRateUnitType_CHARGING_RATE_UNIT_TYPE_W
)

// fullProfile returns a proto ChargingProfile with every field set
// (section 7.8).
func fullProfile() *pb.ChargingProfile {
	limit := "7400.0"
	minRate := "1380.0"
	start := timestamppb.New(time0())

	return &pb.ChargingProfile{
		ChargingProfileId:      profileID,
		TransactionId:          new(int32(profileID)),
		StackLevel:             stack,
		ChargingProfilePurpose: purpose,
		ChargingProfileKind:    kind,
		RecurrencyKind:         daily,
		ValidFrom:              start,
		ValidTo:                start,
		ChargingSchedule: &pb.ChargingSchedule{
			Duration:         new(int32(duration)),
			StartSchedule:    start,
			ChargingRateUnit: watts,
			ChargingSchedulePeriod: []*pb.ChargingSchedulePeriod{{
				StartPeriod:  startAt,
				Limit:        limit,
				NumberPhases: new(int32(phaseUse)),
			}},
			MinChargingRate: &minRate,
		},
	}
}

// A full profile converts with every optional field kept.
func TestChargingProfile_full(t *testing.T) {
	t.Parallel()

	profile, err := ChargingProfile(field, fullProfile())
	if err != nil {
		t.Fatal(err)
	}

	schedule := profile.ChargingSchedule()
	if profile.RecurrencyKind() == nil || profile.ValidTo() == nil ||
		schedule.Duration() == nil || schedule.MinChargingRate() == nil ||
		schedule.ChargingSchedulePeriod()[first].NumberPhases() == nil {
		t.Errorf("profile = %s", profile)
	}

	if got := schedule.ChargingSchedulePeriod()[first].Limit().String(); got !=
		"7400" {
		t.Errorf("limit = %s, want 7400", got)
	}
}

// A profile that is not sent stays nil.
func TestChargingProfile_nil(t *testing.T) {
	t.Parallel()

	profile, err := ChargingProfile(field, nil)
	if err != nil || profile != nil {
		t.Errorf("ChargingProfile(nil) = %v, %v", profile, err)
	}
}

// Each broken field is an error (sections 7.8, 7.13 and 7.14).
func TestChargingProfile_invalid(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*pb.ChargingProfile){
		"no purpose": func(p *pb.ChargingProfile) {
			p.ChargingProfilePurpose = unspecified
		},
		"no kind": func(p *pb.ChargingProfile) {
			p.ChargingProfileKind = unspecified
		},
		"bad recurrency": func(p *pb.ChargingProfile) {
			p.RecurrencyKind = beyond
		},
		"bad validFrom": func(p *pb.ChargingProfile) { p.ValidFrom = broken() },
		"bad validTo":   func(p *pb.ChargingProfile) { p.ValidTo = broken() },
		"no schedule": func(p *pb.ChargingProfile) {
			p.ChargingSchedule = nil
		},
		"no unit": func(p *pb.ChargingProfile) {
			p.ChargingSchedule.ChargingRateUnit = unspecified
		},
		"bad start": func(p *pb.ChargingProfile) {
			p.ChargingSchedule.StartSchedule = broken()
		},
		"bad min rate": func(p *pb.ChargingProfile) {
			p.ChargingSchedule.MinChargingRate = new("1.25")
		},
		"bad limit": func(p *pb.ChargingProfile) {
			p.ChargingSchedule.ChargingSchedulePeriod[first].Limit = "x"
		},
		"no periods": func(p *pb.ChargingProfile) {
			p.ChargingSchedule.ChargingSchedulePeriod = nil
		},
		"negative stack": func(p *pb.ChargingProfile) {
			p.StackLevel = negative
		},
	}

	for name, breakIt := range tests {
		profile := fullProfile()
		breakIt(profile)

		_, err := ChargingProfile(field, profile)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
