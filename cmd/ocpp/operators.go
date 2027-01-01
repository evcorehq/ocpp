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
	data16 "github.com/evcorehq/ocpp/grpc16/data"
	data201 "github.com/evcorehq/ocpp/grpc201/data"
	data21 "github.com/evcorehq/ocpp/grpc21/data"
	"github.com/evcorehq/ocpp/grpcapi/command"
	"github.com/evcorehq/ocpp/grpcapi/data"
	"github.com/evcorehq/ocpp/grpcapi/events"
	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/session"
	adminpb "github.com/evcorehq/ocppapi/admin"
	commandpb "github.com/evcorehq/ocppapi/command"
	datapb "github.com/evcorehq/ocppapi/data"
	eventspb "github.com/evcorehq/ocppapi/events"
	"github.com/evcorehq/ocppapi/translate"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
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
	// Events reads the events that the stores of the OCPP versions keep.
	Events events.Log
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

// csms is the connection to the Decider of one operator, and the rules of the
// OCPP versions that ask it.
type csms struct {
	rules   *engine.Engine
	address string
	hangUp  func() error
}

// hangUpLater closes the connection to the Decider, if there is one, after the
// calls that run on it.
func (c *csms) hangUpLater() {
	if c.hangUp != nil {
		time.AfterFunc(closeDeciderAfter, func() { _ = c.hangUp() })
	}
}

// operatorCore is the part of the core that serves one operator: the sessions
// of its stations in each OCPP version, and the API services. Its stores have
// only the stations of the operator, so it cannot reach another one.
type operatorCore struct {
	stores   stores
	link     *link.Server
	admin    *admin.Server
	commands commands
	// services are the services that the API token of the operator gives.
	services *apiserver.Services
	csms     atomic.Pointer[csms]
}

// newOperatorCore composes the core of owner. Its requests end with stopping.
func newOperatorCore(
	config coreConfig,
	owner operator.Operator,
	replies *link.Replies,
	stopping endings,
) *operatorCore {
	kept := config.Stores(owner.ID)
	server := &link.Server{
		Operator: string(owner.Slug),
		Queue:    config.Queue,
		Replies:  replies,
		Work:     nil,
		Registry: kept.Stations,
		Routes:   kept.Routes,
		Engines:  nil,
		Now:      nil,
	}

	composed := new(operatorCore)
	composed.csms.Store(new(csms))

	record := newMessages(config.Record, owner.Slug, config.Logger)
	runner := session.New(session.Config{
		Engine:   composed.rules,
		Store:    kept.Sessions,
		Sender:   sender{server: server},
		Receive:  record.received,
		Exchange: exchange{Server: server, Replies: replies},
		Timeout:  ocppcore.ResponseTimeout,
		Now:      nil,
	})

	server.Work = workOf(runner, record.logger)

	composed.stores = kept
	composed.link = server
	composed.admin = admin.NewServer(kept.Stations, adminLink{
		Routes: kept.Routes, server: server,
	})
	composed.commands = commands{
		server: server, record: record, runner: runner,
		rules: composed.rules, stopping: stopping.commands,
	}

	server.Engines = composed.engines(record.logger, config.AllowProfile0)

	composed.services = new(apiserver.Services)
	composed.register(composed.services, stopping.streams)

	return composed
}

// engines returns the engine of each OCPP version for the gateway link, by its
// subprotocol.
func (c *operatorCore) engines(
	logger *slog.Logger,
	allowProfile0 bool,
) map[string]link.Engine {
	engines := map[string]link.Engine{}

	for subprotocol, saved := range map[string]connectionEvents{
		engine.OCPP16:  c.stores.OCPP16,
		engine.OCPP201: c.stores.OCPP201,
		engine.OCPP21:  c.stores.OCPP21,
	} {
		engines[subprotocol] = namedEngine{versionEngine{
			runner:      c.commands.runner,
			rules:       c.rules,
			events:      saved,
			logger:      logger,
			subprotocol: subprotocol,

			allowProfile0: allowProfile0,
		}}
	}

	return engines
}

// exchange is the session.Exchange of the core: the work of a station waits in
// the queue between its frames, and a reply goes to the instance that waits.
type exchange struct {
	*link.Server
	*link.Replies
}

// workOf returns the work of runner. It logs and drops the work that is
// handled with a fault: an error would make the queue deliver it again.
func workOf(
	runner *session.Runner,
	logger *slog.Logger,
) func(context.Context, string, []byte) error {
	return func(ctx context.Context, stationID string, body []byte) error {
		err := runner.Work(ctx, stationID, body)
		if !errors.Is(err, session.ErrHandled) {
			return err //nolint:wrapcheck // Runner names its faults.
		}

		logger.WarnContext(ctx, "work of the core dropped",
			slog.String(stationKey, stationID), slog.Any(errorKey, err),
		)

		return nil
	}
}

// register adds the API services of the operator to target. The event streams
// end when stopped is closed.
func (c *operatorCore) register(
	target grpc.ServiceRegistrar,
	stopped <-chan struct{},
) {
	adminpb.RegisterAdministrationServiceServer(target, c.admin)
	commandpb.RegisterCommandServiceServer(
		target, command.NewServer(c.commands),
	)
	eventspb.RegisterEventsServiceServer(target, events.NewServer(
		openLog{log: c.stores.Events, stopped: stopped},
	))
	datapb.RegisterDataServiceServer(target, data.NewServer(
		lastVersions{routes: c.stores.Routes},
		map[translate.Version]data.Source{
			translate.OCPP16:  data16.NewSource(c.stores.OCPP16.Store),
			translate.OCPP201: data201.NewSource(c.stores.OCPP201.Store),
			translate.OCPP21:  data21.NewSource(c.stores.OCPP21.Store),
		},
	))
}

// rules returns the rules of the OCPP versions, which ask the Decider that the
// operator has now.
func (c *operatorCore) rules() *engine.Engine {
	return c.csms.Load().rules
}

// noChange is the number before the first change of a core.
const noChange = 0

// operatorCores makes the core of each operator when it is first needed, and
// keeps it: the sessions hold the commands that wait for an answer.
//
// It looks every operator up in the store each time. So a new, changed or
// deleted operator counts at once, also when another instance changed it.
type operatorCores struct {
	// cores has the core of each operator by its id.
	cores map[string]*operatorCore
	// changed has the number of the last change of each core by the id of its
	// operator, also of a deleted one. See find.
	changed map[string]uint64
	replies *link.Replies
	endings endings
	config  coreConfig
	// changes is the number of changes of all cores.
	changes uint64
	mu      sync.Mutex
}

var (
	_ link.Operators   = (*operatorCores)(nil)
	_ apiserver.Access = (*operatorCores)(nil)
)

// forgetting is the store of the operators, which also forgets the core of an
// operator that it deletes.
type forgetting struct {
	operator.Store

	forget func(operatorID string)
}

// Delete implements [operator.Store].
func (f forgetting) Delete(ctx context.Context, operatorID string) error {
	err := f.Store.Delete(ctx, operatorID)
	if err != nil {
		return err //nolint:wrapcheck // the store names its faults.
	}

	f.forget(operatorID)

	return nil
}

// Server implements [link.Operators].
func (o *operatorCores) Server(
	ctx context.Context,
	slug string,
) (*link.Server, error) {
	composed, err := o.find(func() (operator.Operator, error) {
		return o.config.Operators.BySlug(ctx, operator.Slug(slug))
	})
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
	composed, err := o.find(func() (operator.Operator, error) {
		return o.config.Operators.ByToken(ctx, operator.HashToken(token))
	})
	if errors.Is(err, operator.ErrUnknown) {
		return nil, apiserver.ErrUnknownToken
	}

	if err != nil {
		return nil, err
	}

	return composed.services, nil
}

// errOvertaken is the error of core when its operator can be out of date.
var errOvertaken = errors.New("the core changed since the operator was read")

// find returns the core of the operator that read gives, connected to the
// Decider that the operator has now.
//
// The operator can change or go after read gave it, and another request can use
// the new one first. This request must not undo that, so it reads again.
func (o *operatorCores) find(
	read func() (operator.Operator, error),
) (*operatorCore, error) {
	for {
		before := o.lastChange()

		owner, err := read()
		if err != nil {
			return nil, err
		}

		composed, err := o.core(owner, before)
		if !errors.Is(err, errOvertaken) {
			return composed, err
		}
	}
}

// lastChange returns the number of the last change of a core.
func (o *operatorCores) lastChange() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.changes
}

// change notes that the core of the operator with the id changes. The caller
// holds the lock.
func (o *operatorCores) change(operatorID string) {
	o.changes++
	o.changed[operatorID] = o.changes
}

// core returns the core of owner, connected to its Decider. The change before
// was the last one when the read of owner began. When the core changed since,
// and is not as owner says, core returns errOvertaken.
func (o *operatorCores) core(
	owner operator.Operator,
	before uint64,
) (*operatorCore, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	composed, found := o.cores[owner.ID]
	if found && composed.asks(owner.DeciderAddress) {
		return composed, nil
	}

	if o.changed[owner.ID] > before {
		return nil, errOvertaken
	}

	o.change(owner.ID)

	if !found {
		composed = newOperatorCore(o.config, owner, o.replies, o.endings)

		if owner.IsDefault() {
			adminpb.RegisterOperatorServiceServer(
				composed.services,
				admin.NewOperatorServer(forgetting{
					Store: o.config.Operators, forget: o.forget,
				}),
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

// forget removes the core of the operator with the id. Another core instance
// keeps its one until it stops, without a use for it.
func (o *operatorCores) forget(operatorID string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.change(operatorID)

	composed, ok := o.cores[operatorID]
	if !ok {
		return
	}

	delete(o.cores, operatorID)
	composed.csms.Load().hangUpLater()
}

// asks reports whether the Decider of the operator is the one at address.
func (c *operatorCore) asks(address string) bool {
	current := c.csms.Load()

	return current.hangUp != nil && current.address == address
}

// connect makes the Decider at address the one of the operator. The calls to
// an old one can end first.
func (c *operatorCore) connect(address string, dial dialFunc) error {
	old := c.csms.Load()

	found, hangUp, err := dial(address)
	if err != nil {
		return err
	}

	c.csms.Store(&csms{
		rules: engine.New(engine.Config{
			Stations:   c.stores.Stations,
			Store16:    c.stores.OCPP16.Store,
			Store201:   c.stores.OCPP201.Store,
			Store21:    c.stores.OCPP21.Store,
			Decider16:  found.ocpp16,
			Decider201: found.ocpp201,
			Decider21:  found.ocpp21,
		}),
		address: address,
		hangUp:  hangUp,
	})

	old.hangUpLater()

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

// adminLink is the admin.Link of the core: the routes tell which stations
// are connected, and the server removes a station.
type adminLink struct {
	link.Routes

	server *link.Server
}

// Remove implements admin.Link.
func (l adminLink) Remove(ctx context.Context, stationID string) error {
	//nolint:wrapcheck // the server names its faults.
	return l.server.Remove(ctx, stationID)
}
