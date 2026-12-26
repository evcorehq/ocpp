package operator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// DefaultID is the id of the operator that every engine has. The migration
// 0009_operator of the database has the same one.
const DefaultID = "00000000-0000-7000-8000-000000000000"

// DefaultSlug is the slug of the operator that every engine has.
const DefaultSlug Slug = "default"

// defaultName is the first name of the default operator.
const defaultName = "Default"

// Errors of a [Store].
var (
	// ErrUnknown reports that no operator has the id, the slug or the token.
	ErrUnknown = errors.New("unknown operator")
	// ErrSlugTaken reports that another operator has the slug.
	ErrSlugTaken = errors.New("slug taken")
	// ErrHasStations reports an operator that cannot be deleted, because it
	// still has stations.
	ErrHasStations = errors.New("operator has stations")
)

// Operator is a company that runs stations.
type Operator struct {
	// ID names the operator in the API and the database. It is a UUID and
	// never changes.
	ID string
	// Name is the name for people. It can change.
	Name string
	// Slug is the subdomain of the stations. It never changes.
	Slug Slug
	// DeciderAddress is the address of the Decider of the operator's CSMS,
	// as host:port. Empty: its stations get the fallback answers of the spec
	// (docs/adr/0017).
	DeciderAddress string
}

// Default returns the operator that every engine has.
func Default() Operator {
	return Operator{
		ID: DefaultID, Name: defaultName, Slug: DefaultSlug,
		DeciderAddress: "",
	}
}

// IsDefault reports whether o is the operator that every engine has.
func (o Operator) IsDefault() bool {
	return o.ID == DefaultID
}

// NewID returns the id of a new operator: a random UUID (RFC 9562 section
// 5.4).
func NewID() string {
	const (
		// The version is in the high half of byte 6, and the variant in the
		// two highest bits of byte 8.
		versionByte, lowHalf, version4   = 6, 0x0f, 0x40
		variantByte, lowSixBits, variant = 8, 0x3f, 0x80
		// The text has a hyphen before each of these bytes.
		second, third, fourth, fifth = 4, 6, 8, 10
	)

	var random [16]byte

	// Read never gives an error.
	_, _ = rand.Read(random[:])

	random[versionByte] = random[versionByte]&lowHalf | version4
	random[variantByte] = random[variantByte]&lowSixBits | variant

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		random[:second],
		random[second:third],
		random[third:fourth],
		random[fourth:fifth],
		random[fifth:],
	)
}

// tokenSize is the size of an API token in random bytes.
const tokenSize = 32

// NewToken returns a new API token: 64 hexadecimal digits.
func NewToken() string {
	var token [tokenSize]byte

	// Read never gives an error.
	_, _ = rand.Read(token[:])

	return hex.EncodeToString(token[:])
}

// TokenHash is the SHA-256 hash of an API token. A token is random and long,
// so it needs no salt and no slow hash.
type TokenHash [sha256.Size]byte

// HashToken returns the hash of token.
func HashToken(token string) TokenHash {
	return sha256.Sum256([]byte(token))
}

// Store keeps the operators. It always has the default one. An implementation
// is safe for concurrent use.
//
// A method that takes an id returns an error that wraps [ErrUnknown] when no
// operator has it.
type Store interface {
	// Operator returns the operator with the id.
	Operator(ctx context.Context, id string) (Operator, error)
	// BySlug returns the operator with the slug, or an error that wraps
	// ErrUnknown.
	BySlug(ctx context.Context, slug Slug) (Operator, error)
	// ByToken returns the operator whose API token has the hash, or an error
	// that wraps ErrUnknown.
	ByToken(ctx context.Context, hash TokenHash) (Operator, error)
	// Operators returns up to limit operators, ordered by slug, that come
	// after the slug after.
	Operators(
		ctx context.Context, after Slug, limit int,
	) ([]Operator, error)
	// Create adds an operator with the hash of its API token. It returns an
	// error that wraps ErrSlugTaken when another operator has the slug.
	Create(ctx context.Context, created Operator, hash TokenHash) error
	// Rename changes the name of an operator and returns the operator.
	Rename(ctx context.Context, id, name string) (Operator, error)
	// SetDecider changes the Decider address of an operator and returns the
	// operator.
	SetDecider(ctx context.Context, id, address string) (Operator, error)
	// SetToken replaces the API token of an operator. The old one stops
	// working at once.
	SetToken(ctx context.Context, id string, hash TokenHash) error
	// Delete removes an operator, and the history that its deleted stations
	// left. It returns an error that wraps ErrHasStations when the operator
	// still has stations.
	Delete(ctx context.Context, id string) error
}
