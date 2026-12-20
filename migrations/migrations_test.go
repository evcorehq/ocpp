//go:build !functional && !integration

package migrations

import (
	"slices"
	"testing"

	"github.com/evcorehq/ocpp/migrate"
)

func TestSource_IsValid(t *testing.T) {
	t.Parallel()

	got, err := migrate.Read(Source())
	if err != nil {
		t.Fatalf("Read: unexpected error %v", err)
	}

	isStation := func(migration migrate.Migration) bool {
		return migration.Name == "station"
	}

	if !slices.ContainsFunc(got, isStation) {
		t.Errorf("Read = %+v, want 0001_station", got)
	}
}
