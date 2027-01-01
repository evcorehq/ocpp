//go:build !unit && !integration

//nolint:exhaustruct_v5 // a request leaves out the fields it does not set
package admin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/admin"
	"github.com/evcorehq/ocpp/operator"
	pb "github.com/evcorehq/ocppapi/admin"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
)

const (
	operatorName = "Energía Sur"
	operatorSlug = "energia-sur"
	csmsAddress  = "csms.example.com:9090"
	noOperator   = "00000000-0000-4000-8000-000000000000"
	longName     = 255
	tooLongName  = longName + 1
	defaultSlug  = "default"
)

func newOperators() (*admin.OperatorServer, *operator.Memory) {
	kept := operator.NewMemory()

	return admin.NewOperatorServer(kept), kept
}

func createOperator(
	t *testing.T,
	server *admin.OperatorServer,
	request *pb.CreateOperatorRequest,
) *pb.CreateOperatorResponse {
	t.Helper()

	response, err := server.CreateOperator(t.Context(), request)
	if err != nil {
		t.Fatalf("CreateOperator: %v", err)
	}

	return response
}

// The slug comes from the name, and the token of the answer finds the
// operator.
func TestOperatorServer_Create(t *testing.T) {
	t.Parallel()

	server, kept := newOperators()
	created := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName, DeciderAddress: csmsAddress,
	})

	want := &pb.Operator{
		OperatorId: created.GetOperator().GetOperatorId(),
		Name:       operatorName, Slug: operatorSlug,
		DeciderAddress: csmsAddress,
	}

	got, err := server.GetOperator(t.Context(), &pb.GetOperatorRequest{
		OperatorId: want.GetOperatorId(),
	})
	if err != nil || want.GetOperatorId() == "" ||
		!proto.Equal(got.GetOperator(), want) ||
		!proto.Equal(created.GetOperator(), want) {
		t.Errorf("operator = %v, %v; want %v", got, err, want)
	}

	found, err := kept.ByToken(
		t.Context(), operator.HashToken(created.GetApiToken()),
	)
	if err != nil || found.ID != want.GetOperatorId() {
		t.Errorf("ByToken = %+v, %v", found, err)
	}

	// The name can come twice, the slug not.
	_, err = server.CreateOperator(t.Context(), &pb.CreateOperatorRequest{
		Name: operatorName,
	})
	wantCode(t, err, codes.AlreadyExists)

	second := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName, Slug: "sur-2",
	})
	if got := second.GetOperator().GetSlug(); got != "sur-2" {
		t.Errorf("slug = %q, want sur-2", got)
	}
}

func TestOperatorServer_CreateRefuses(t *testing.T) {
	t.Parallel()

	server, _ := newOperators()

	for want, request := range map[string]*pb.CreateOperatorRequest{
		"name: ":            {Name: "", Slug: operatorSlug},
		"with no control":   {Name: "a\nb"},
		"255 characters":    {Name: strings.Repeat("a", tooLongName)},
		"so give one":       {Name: "Енергія"},
		"slug: a slug has":  {Name: operatorName, Slug: "Energia"},
		"decider_address: ": {Name: operatorName, DeciderAddress: "csms"},
	} {
		_, err := server.CreateOperator(t.Context(), request)
		wantCode(t, err, codes.InvalidArgument)

		if err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("CreateOperator(%v): %v, want %q", request, err, want)
		}
	}

	createOperator(t, server, &pb.CreateOperatorRequest{
		Name: strings.Repeat("ñ", longName),
	})
}

// wantOperatorPage checks the slugs of a page, and returns the token of the
// next one.
func wantOperatorPage(
	t *testing.T, server *admin.OperatorServer, pageToken, want string,
) string {
	t.Helper()

	page, err := server.ListOperators(t.Context(), &pb.ListOperatorsRequest{
		PageSize: pageSize, PageToken: pageToken,
	})
	if err != nil {
		t.Fatalf("ListOperators: %v", err)
	}

	slugs := make([]string, len(page.GetOperators()))
	for index, each := range page.GetOperators() {
		slugs[index] = each.GetSlug()
	}

	if got := strings.Join(slugs, " "); got != want {
		t.Errorf("slugs = %q, want %q", got, want)
	}

	return page.GetNextPageToken()
}

func TestOperatorServer_List(t *testing.T) {
	t.Parallel()

	server, _ := newOperators()
	for _, name := range []string{"c", "e", firstName} {
		createOperator(t, server, &pb.CreateOperatorRequest{Name: name})
	}

	next := wantOperatorPage(t, server, "", "a c")
	next = wantOperatorPage(t, server, next, "default e")

	if next != "" {
		t.Errorf("next_page_token = %q after the last page", next)
	}

	_, err := server.ListOperators(t.Context(), &pb.ListOperatorsRequest{
		PageSize: tooManyStations,
	})
	wantCode(t, err, codes.InvalidArgument)
}

// The name can change. The slug stays, because the stations have it in their
// settings.
func TestOperatorServer_Rename(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server, _ := newOperators()
	operatorID := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName,
	}).GetOperator().GetOperatorId()

	renamed, err := server.RenameOperator(ctx, &pb.RenameOperatorRequest{
		OperatorId: operatorID, Name: "Sol",
	})
	if err != nil || renamed.GetOperator().GetName() != "Sol" ||
		renamed.GetOperator().GetSlug() != operatorSlug {
		t.Errorf("RenameOperator = %v, %v", renamed, err)
	}

	_, err = server.RenameOperator(ctx, &pb.RenameOperatorRequest{
		OperatorId: operatorID,
	})
	wantCode(t, err, codes.InvalidArgument)
}

func TestOperatorServer_SetDecider(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server, _ := newOperators()
	operatorID := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName,
	}).GetOperator().GetOperatorId()

	for _, address := range []string{
		csmsAddress, "[2001:db8::1]:443", "localhost:1", "",
	} {
		changed, err := setDecider(ctx, server, operatorID, address)
		if err != nil || changed.GetOperator().GetDeciderAddress() != address {
			t.Errorf("SetOperatorDecider(%q) = %v, %v", address, changed, err)
		}
	}

	for _, address := range []string{
		"csms.example.com", ":9090", "csms:0", "csms:65536", "csms:http",
		"https://csms.example.com", "a\x00b:1",
		"[fe80::1%eth0]:9090", "csms%2:9090", "a/b:80", "a?b:80", "a#b:80",
		"user@csms:80", "a b:80",
	} {
		_, err := setDecider(ctx, server, operatorID, address)
		wantCode(t, err, codes.InvalidArgument)
	}
}

// A request that forgets the address must not remove the Decider.
func TestOperatorServer_SetDecider_missing(t *testing.T) {
	t.Parallel()

	const address = "csms.example.com:9090"

	ctx := t.Context()
	server, _ := newOperators()
	operatorID := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName, DeciderAddress: address,
	}).GetOperator().GetOperatorId()

	request := new(pb.SetOperatorDeciderRequest)
	request.OperatorId = operatorID

	_, err := server.SetOperatorDecider(ctx, request)
	wantCode(t, err, codes.InvalidArgument)

	got, err := server.GetOperator(
		ctx, &pb.GetOperatorRequest{OperatorId: operatorID},
	)
	if err != nil || got.GetOperator().GetDeciderAddress() != address {
		t.Errorf("GetOperator = %v, %v; want %s", got, err, address)
	}
}

func setDecider(
	ctx context.Context,
	server *admin.OperatorServer,
	operatorID, address string,
) (*pb.SetOperatorDeciderResponse, error) {
	//nolint:wrapcheck // the caller checks the status
	return server.SetOperatorDecider(ctx, &pb.SetOperatorDeciderRequest{
		OperatorId: operatorID, DeciderAddress: &address,
	})
}

// A new token replaces the old one at once.
func TestOperatorServer_ReplaceToken(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server, kept := newOperators()
	created := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName,
	})

	replaced, err := server.ReplaceOperatorToken(
		ctx, &pb.ReplaceOperatorTokenRequest{
			OperatorId: created.GetOperator().GetOperatorId(),
		},
	)
	if err != nil {
		t.Fatalf("ReplaceOperatorToken: %v", err)
	}

	_, err = kept.ByToken(ctx, operator.HashToken(created.GetApiToken()))
	if err == nil {
		t.Error("the old token still works")
	}

	_, err = kept.ByToken(ctx, operator.HashToken(replaced.GetApiToken()))
	if err != nil {
		t.Errorf("the new token: %v", err)
	}
}

func TestOperatorServer_Delete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	server, _ := newOperators()
	operatorID := createOperator(t, server, &pb.CreateOperatorRequest{
		Name: operatorName,
	}).GetOperator().GetOperatorId()

	_, err := server.DeleteOperator(ctx, &pb.DeleteOperatorRequest{
		OperatorId: operatorID,
	})
	wantCode(t, err, codes.OK)

	_, err = server.GetOperator(
		ctx,
		&pb.GetOperatorRequest{OperatorId: operatorID},
	)
	wantCode(t, err, codes.NotFound)
}

// changes returns the status of each call that changes an operator.
func changes(
	ctx context.Context, server *admin.OperatorServer, operatorID string,
) map[string]error {
	_, decider := setDecider(ctx, server, operatorID, csmsAddress)
	_, token := server.ReplaceOperatorToken(
		ctx, &pb.ReplaceOperatorTokenRequest{OperatorId: operatorID},
	)
	_, deleted := server.DeleteOperator(
		ctx, &pb.DeleteOperatorRequest{OperatorId: operatorID},
	)

	return map[string]error{
		"SetOperatorDecider": decider, "ReplaceOperatorToken": token,
		"DeleteOperator": deleted,
	}
}

// The settings of the engine hold the token and the Decider of the default
// operator, so the API changes only its name.
func TestOperatorServer_DefaultOperator(t *testing.T) {
	t.Parallel()

	server, _ := newOperators()

	for _, err := range changes(t.Context(), server, operator.DefaultID) {
		wantCode(t, err, codes.FailedPrecondition)
	}

	renamed, err := server.RenameOperator(
		t.Context(), &pb.RenameOperatorRequest{
			OperatorId: operator.DefaultID, Name: operatorName,
		},
	)
	if err != nil || renamed.GetOperator().GetSlug() != defaultSlug {
		t.Errorf("RenameOperator = %v, %v", renamed, err)
	}
}

func TestOperatorServer_UnknownOperator(t *testing.T) {
	t.Parallel()

	server, _ := newOperators()

	for _, err := range changes(t.Context(), server, noOperator) {
		wantCode(t, err, codes.NotFound)
	}

	_, err := server.RenameOperator(t.Context(), &pb.RenameOperatorRequest{
		OperatorId: noOperator, Name: operatorName,
	})
	wantCode(t, err, codes.NotFound)
}

// fullStore is a store whose operators all have stations.
type fullStore struct {
	*operator.Memory
}

func (fullStore) Delete(context.Context, string) error {
	return operator.ErrHasStations
}

func TestOperatorServer_DeleteWithStations(t *testing.T) {
	t.Parallel()

	server := admin.NewOperatorServer(fullStore{operator.NewMemory()})

	_, err := server.DeleteOperator(t.Context(), &pb.DeleteOperatorRequest{
		OperatorId: noOperator,
	})
	wantCode(t, err, codes.FailedPrecondition)
}

// brokenStore is a store that fails.
type brokenStore struct {
	*operator.Memory
}

func (brokenStore) Operators(
	context.Context, operator.Slug, int,
) ([]operator.Operator, error) {
	return nil, errBroken
}

func (brokenStore) Create(
	context.Context, operator.Operator, operator.TokenHash,
) error {
	return errBroken
}

// A fault of the store is no fault of the client.
func TestOperatorServer_StoreFails(t *testing.T) {
	t.Parallel()

	server := admin.NewOperatorServer(brokenStore{operator.NewMemory()})

	_, err := server.ListOperators(
		t.Context(), new(pb.ListOperatorsRequest),
	)
	wantCode(t, err, codes.Internal)

	_, err = server.CreateOperator(t.Context(), &pb.CreateOperatorRequest{
		Name: operatorName,
	})
	wantCode(t, err, codes.Internal)
}
