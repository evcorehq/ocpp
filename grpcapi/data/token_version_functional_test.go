//go:build !unit && !integration

package data_test

import (
	"encoding/base64"
	"testing"

	pb "github.com/evcorehq/ocppapi/data"
)

// The station changed its version after the first page: the next page is from
// the device model of the first one.
func TestListVariables_versionOfToken(t *testing.T) {
	t.Parallel()

	page, err := newServer(nil).ListVariables(t.Context(),
		&pb.ListVariablesRequest{
			StationId: changed, PageSize: one,
			PageToken: base64.RawURLEncoding.EncodeToString([]byte("2.0.1 0")),
		})
	if err != nil {
		t.Fatal(err)
	}

	if len(page.GetVariables()) != one ||
		page.GetVariables()[zero].GetVariable().GetName() != "A" {
		t.Errorf("got %v, want the variable A of OCPP 2.0.1", page)
	}
}
