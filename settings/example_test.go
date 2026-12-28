//go:build !functional && !integration

package settings_test

import (
	"fmt"

	"github.com/evcorehq/ocpp/settings"
)

func ExampleLoad() {
	env := map[string]string{
		"OCPP_DATABASE_URL": "postgres://ocpp@localhost:5432/ocpp",
		"OCPP_QUEUE_URL":    "redis://localhost:6379/0",
		"OCPP_API_TOKEN":    "0123456789abcdef0123456789abcdef",
		"OCPP_LOG_LEVEL":    "warn",
	}

	core, err := settings.Load(func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(core.APIListenAddress)
	fmt.Println(core.LogLevel)
	fmt.Println(core.DeciderAddress == "")
	// Output:
	// :8080
	// WARN
	// true
}

func ExampleLoad_missing() {
	_, err := settings.Load(func(string) (string, bool) { return "", false })
	fmt.Println(err)
	// Output:
	// OCPP_DATABASE_URL: required setting is empty
}
