//go:build !unit && !functional

package main

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppqueue/driver"
	"github.com/evcorehq/testkit/testdb"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	// queueStart bounds the start of the queue server, with the download of
	// its image.
	queueStart = 2 * time.Minute
	queuePort  = "6379/tcp"
	// requireDocker is the variable that makes a missing Docker a failure
	// (package testdb).
	requireDocker = "TESTDB_REQUIRE_DOCKER"
	// rounds is how many times the stations of the tests get a command.
	rounds = 5
	// instanceCount is how many cores the tests run.
	instanceCount = 2
	noMessages    = 0
	firstInstance = 0
)

// startQueue starts the queue server of image and returns its address.
func startQueue(t *testing.T, image string) string {
	t.Helper()

	if os.Getenv(requireDocker) == "" {
		if runtime.GOOS == "windows" {
			t.Skip("the image of the server needs Linux containers")
		}

		testcontainers.SkipIfProviderIsNotHealthy(t)
	}

	ctx, cancel := context.WithTimeout(t.Context(), queueStart)
	defer cancel()

	server, err := testcontainers.Run(
		ctx, image,
		testcontainers.WithExposedPorts(queuePort),
		testcontainers.WithWaitStrategy(wait.ForListeningPort(queuePort)),
	)
	testcontainers.CleanupContainer(t, server)

	if err != nil {
		t.Fatalf("start %s: %v", image, err)
	}

	address, err := server.Endpoint(ctx, "redis")
	if err != nil {
		t.Fatalf("address of %s: %v", image, err)
	}

	return address
}

// Two instances of the core share one database and one queue server. The queue
// gives each frame to any of them, and a command that a CSMS sends through one
// gets its answer, whichever instance takes the frame.
func TestRun_TwoInstances(t *testing.T) {
	t.Parallel()

	for name, image := range map[string]string{
		"Redis":  "redis:8",
		"Valkey": "valkey/valkey:9",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testTwoInstances(t, startQueue(t, image))
		})
	}
}

func testTwoInstances(t *testing.T, queueAddress string) {
	t.Helper()

	database := testdb.Pool(t)

	stationQueue, err := driver.Open(t.Context(), queueAddress)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { _ = stationQueue.Close() })

	node := testNode{queue: stationQueue, id: secondNode}

	instances := make([]tenant, noMessages, instanceCount)

	for range instanceCount {
		address, stop := startRunWith(t, database, driver.Open,
			map[string]string{queueURLSetting: queueAddress})
		t.Cleanup(func() { stop() })

		instances = append(instances, newTenant(
			t, node, address, apiToken, gateway.DefaultOperator,
		))
	}

	instances[firstInstance].connect(t, firstVendor)

	for range rounds {
		for _, instance := range instances {
			instance.reset(t)
		}
	}

	for _, instance := range instances {
		instance.wantVendor(t, firstVendor)
	}
}
