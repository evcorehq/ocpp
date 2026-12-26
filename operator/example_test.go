//go:build !functional && !integration

package operator_test

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/operator"
)

// The stations of the operator connect to energia-sur-s-l.<domain>.
func ExampleNewSlug() {
	slug, err := operator.NewSlug("Energía Sur S.L.")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(slug)
	// Output: energia-sur-s-l
}

// The API token of an operator finds the operator. The store has only its
// hash.
func ExampleStore() {
	ctx := context.Background()
	token := operator.NewToken()
	store := operator.NewMemory()

	err := store.Create(ctx, operator.Operator{
		ID: operator.NewID(), Name: "Sol", Slug: "sol",
		DeciderAddress: "csms.example.com:9090",
	}, operator.HashToken(token))
	if err != nil {
		fmt.Println(err)

		return
	}

	found, err := store.ByToken(ctx, operator.HashToken(token))
	fmt.Println(found.Name, err)
	// Output: Sol <nil>
}
