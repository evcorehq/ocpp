//go:build !functional && !integration

package mask_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/internal/mask"
)

// A trace shows the payload without its secrets. Data that is not JSON gives
// only its size.
func ExampleJSON() {
	fmt.Println(mask.JSON([]byte(
		`{"vendorName":"Acme","password":"correct horse"}`,
	)))
	fmt.Println(mask.JSON([]byte("password=correct horse")))
	// Output:
	// {"password":"***","vendorName":"Acme"}
	// [22 bytes that are not JSON]
}
