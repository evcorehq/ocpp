//go:build !unit && !integration

package migrations

import (
	"io/fs"
	"slices"
	"testing"
)

// golang-migrate skips a file with a wrong name and accepts a gap or a
// renamed file, so this list is the check. Add each new migration at the
// end, and never change a released line.
func TestFiles_AreTheReleasedOnes(t *testing.T) {
	t.Parallel()

	want := []string{
		"0001_station.up.sql",
		"0002_station_session.up.sql",
		"0003_station_state.up.sql",
		"0004_event.up.sql",
		"0005_station_credentials.up.sql",
		"0006_station_deleted.up.sql",
		"0007_station_certificate_subject.up.sql",
		"0008_ocpp201_state.up.sql",
		"0009_operator.up.sql",
		"0010_session_revision.up.sql",
		"0011_gateway_node.up.sql",
		"0012_lower_profile_change.up.sql",
		"0013_event_stream.up.sql",
		"0014_network_key.up.sql",
		"0015_instruction.up.sql",
		"0016_pending_profile.up.sql",
		"0017_connection_ending.up.sql",
	}

	got, err := fs.Glob(files, "*")
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("files = %v (%v), want %v", got, err, want)
	}
}
