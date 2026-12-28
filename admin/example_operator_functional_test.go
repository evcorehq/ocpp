//go:build !unit && !integration

package admin_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/admin"
	"github.com/evcorehq/ocpp/operator"
	pb "github.com/evcorehq/ocppapi/admin"
)

// Add an operator. Its stations connect to the subdomain with the slug, and its
// software uses the token, which the API shows only now.
func ExampleOperatorServer() {
	server := admin.NewOperatorServer(operator.NewMemory())

	created, err := server.CreateOperator(
		context.Background(),
		&pb.CreateOperatorRequest{Name: "Energía Sur"},
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(created.GetOperator().GetSlug())
	fmt.Println(created.GetApiToken() != "")
	// Output:
	// energia-sur
	// true
}
