package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evcorehq/ocpp/admin"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/registry"
	session16 "github.com/evcorehq/ocpp16/session"
	session201 "github.com/evcorehq/ocpp201/session"
	session21 "github.com/evcorehq/ocpp21/session"
	adminpb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppcore"
	"google.golang.org/grpc"
)

// closeDeciderAfter is how long the calls to the old Decider of an operator
// get to end. The core waits less than this for an answer.
const closeDeciderAfter = ocppcore.ResponseTimeout

// stores holds the stores of one operator (docs/adr/0040).
type stores struct {
	// Stations is the station registry.
	Stations registry.Store
	// Routes keeps the last connection of each station.
	Routes link.Routes
	// Sessions keeps the OCPP-J session of each connected station.
	Sessions ocppcore.SessionStore
	// OCPP16 holds the stores of the OCPP 1.6 engine.
	OCPP16 stores16
	// OCPP201 holds the stores of the OCPP 2.0.1 engine.
	OCPP201 stores201
	// OCPP21 holds the stores of the OCPP 2.1 engine.
	OCPP21 stores21
}

// dialFunc returns the Deciders of the CSMS at address, or none when address
// is empty, and a function that closes the connection to them.
type dialFunc func(address string) (deciders, func() error, error)

// csms is the connection to the Decider of one operator.
type csms struct {
	deciders deciders
	address  string
	hangUp   func() error
}

// operatorCore is the part of the core that serves one operator: a version
// engine for each OCPP version, and the API services. Its stores have only the
// stations of the operator, so it cannot reach another one.
type operatorCore struct {
	link    *link.Server
	admin   *admin.Server
	ocpp16  *services16
	ocpp201 *services201
	ocpp21  *services21
	// services are the services that the API token of the operator gives.
	services *apiserver.Services
	csms     atomic.Pointer[csms]
}

// ports holds what the engines of one operator need.
type ports struct {
	stores

	// Deciders returns the Deciders to ask now.
	Deciders func() deciders
	// Slug names the operator in the telemetry.
	Slug operator.Slug
	// Logger takes the faults that no caller sees.
	Logger *slog.Logger
	// Record takes the traces and metrics.
	Record apiserver.Telemetry
}

// newOperatorCore composes the core of owner. Its event streams end when
// stopped is closed.
func newOperatorCore(
	config coreConfig,
	owner operator.Operator,
	stopped <-chan struct{},
) *operatorCore {
	kept := config.Stores(owner.ID)
	server := &link.Server{
		Operator: string(owner.Slug),
		Queue:    config.Queue,
		Registry: kept.Stations,
		Routes:   kept.Routes,
		Engines:  nil,
		Now:      nil,
	}

	composed := new(operatorCore)
	composed.csms.Store(new(csms))

	needed := ports{
		stores:   kept,
		Deciders: func() deciders { return composed.csms.Load().deciders },
		Slug:     owner.Slug,
		Logger: config.Logger.With(
			slog.String(operatorKey, string(owner.Slug)),
		),
		Record: config.Record,
	}

	composed.link = server
	composed.admin = admin.NewServer(kept.Stations, adminLink{
		Routes: kept.Routes, server: server,
	})
	composed.ocpp16 = newServices16(needed, server)
	composed.ocpp201 = newServices201(needed, server)
	composed.ocpp21 = newServices21(needed, server)

	server.Engines = map[string]link.Engine{
		session16.Subprotocol:  namedEngine{composed.ocpp16.engine},
		session201.Subprotocol: namedEngine{composed.ocpp201.engine},
		session21.Subprotocol:  namedEngine{composed.ocpp21.engine},
	}

	composed.services = new(apiserver.Services)
	composed.register(composed.services, stopped)

	return composed
}

// register adds the API services of the operator to target: the
// Administration service, and the Command, Data and Events services of each
// OCPP version.
func (c *operatorCore) register(
	target grpc.ServiceRegistrar,
	stopped <-chan struct{},
) {
	adminpb.RegisterAdministrationServiceServer(target, c.admin)
	c.ocpp16.register(target, stopped)
	c.ocpp201.register(target, stopped)
	c.ocpp21.register(target, stopped)
}

// operatorCores makes the core of each operator when it is first needed, and
// keeps it: the sessions hold the commands that wait for an answer.
//
// It looks every operator up in the store each time. So a new, changed or
// deleted operator counts at once, also when another instance changed it.
type operatorCores struct {
	// cores has the core of each operator by its id.
	cores   map[string]*operatorCore
	stopped <-chan struct{}
	config  coreConfig
	mu      sync.Mutex
}

var (
	_ link.Operators   = (*operatorCores)(nil)
	_ apiserver.Access = (*operatorCores)(nil)
)

// Server implements [link.Operators].
func (o *operatorCores) Server(
	ctx context.Context,
	slug string,
) (*link.Server, error) {
	found, err := o.config.Operators.BySlug(ctx, operator.Slug(slug))
	if err != nil {
		return nil, err //nolint:wrapcheck // the store names its faults.
	}

	composed, err := o.core(found)
	if err != nil {
		return nil, err
	}

	return composed.link, nil
}

// OnNode implements [link.Operators].
func (o *operatorCores) OnNode(
	ctx context.Context,
	gatewayID string,
) ([]string, error) {
	return o.config.OnNode(ctx, gatewayID)
}

// Services implements [apiserver.Access].
func (o *operatorCores) Services(
	ctx context.Context,
	token string,
) (*apiserver.Services, error) {
	found, err := o.config.Operators.ByToken(ctx, operator.HashToken(token))
	if errors.Is(err, operator.ErrUnknown) {
		return nil, apiserver.ErrUnknownToken
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // the store names its faults.
	}

	composed, err := o.core(found)
	if err != nil {
		return nil, err
	}

	return composed.services, nil
}

// core returns the core of owner, connected to the Decider that owner has now.
func (o *operatorCores) core(owner operator.Operator) (*operatorCore, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	composed, ok := o.cores[owner.ID]
	if !ok {
		composed = newOperatorCore(o.config, owner, o.stopped)

		if owner.IsDefault() {
			adminpb.RegisterOperatorServiceServer(
				composed.services,
				admin.NewOperatorServer(o.config.Operators),
			)
		}

		o.cores[owner.ID] = composed
	}

	err := composed.connect(owner.DeciderAddress, o.config.Dial)
	if err != nil {
		return nil, fmt.Errorf("operator %s: %w", owner.Slug, err)
	}

	return composed, nil
}

// connect makes the Decider at address the one of the operator. The calls to
// an old one can end first.
func (c *operatorCore) connect(address string, dial dialFunc) error {
	old := c.csms.Load()
	if old.hangUp != nil && old.address == address {
		return nil
	}

	found, hangUp, err := dial(address)
	if err != nil {
		return err
	}

	c.csms.Store(&csms{deciders: found, address: address, hangUp: hangUp})

	if old.hangUp != nil {
		time.AfterFunc(closeDeciderAfter, func() { _ = old.hangUp() })
	}

	return nil
}

// close closes the connections to the Deciders.
func (o *operatorCores) close() {
	o.mu.Lock()
	defer o.mu.Unlock()

	for _, composed := range o.cores {
		if open := composed.csms.Load(); open.hangUp != nil {
			_ = open.hangUp()
		}
	}
}
