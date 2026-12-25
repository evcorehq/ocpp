package registry

import (
	"crypto/x509"
	"slices"

	"github.com/evcorehq/ocppsecurity"
)

// maxChanges bounds the open changes of each kind. The oldest one goes
// first: its answer is long overdue.
const maxChanges = 4

// first is the index of the first change of a list.
const first = 0

// Station is one station that may connect. Its methods return the station
// as it is after the change and leave the receiver as it was. The store
// keeps the result: see [Store.Update].
type Station struct {
	// Identity is the station identity from the websocket URL path
	// (OCPP-J section 3.1.1), as the Administration API got it.
	//
	// The registry compares identities without regard to case: "CS001"
	// and "cs001" are one station. In OCPP 2.0.1 and 2.1 the identity is
	// an identifierString, which is case-insensitive (Part 2, primitive
	// datatypes). OCPP 1.6 states no case rule, so 1.6 follows the same
	// rule: one registry serves every version, and a station keeps its
	// identity when it moves from 1.6 to 2.x.
	Identity string
	// Subprotocol is the websocket subprotocol of the station's last
	// connection, for example "ocpp1.6", "ocpp2.0.1" or "ocpp2.1". Empty:
	// the station has not connected yet.
	Subprotocol string
	// Key is the hash of the station's password. The zero hash means that
	// the station has none, and matches no password.
	Key ocppsecurity.KeyHash
	// KeyChanges holds the changes of the password that were sent to the
	// station and are still open, oldest first.
	KeyChanges []KeyChange
	// ProfileChanges holds the changes of the security profile that were
	// sent to the station, and that it has not connected with yet, oldest
	// first.
	ProfileChanges []ProfileChange
	// SecurityProfile is the security profile that the station must
	// connect with (OCPP 1.6 Security Whitepaper, A00.FR.002).
	SecurityProfile ocppsecurity.Profile
	// CertificateSubject is what the certificate of the station must hold in
	// security profile 3 (A00.FR.404 and A00.FR.405). The zero subject
	// matches no certificate.
	CertificateSubject ocppsecurity.StationSubject
}

// KeyChange is a new password on its way to the station.
type KeyChange struct {
	// MessageID is the message ID of the CALL that carries the password.
	MessageID string
	// Key is the hash of the new password.
	Key ocppsecurity.KeyHash
}

// ProfileChange is a new security profile on its way to the station.
type ProfileChange struct {
	// MessageID is the message ID of the CALL that carries the profile.
	MessageID string
	// Profile is the new profile.
	Profile ocppsecurity.Profile
}

// Request is what a connection request of a station shows.
type Request struct {
	// Identity is the station identity in the URL of the request.
	Identity string
	// Authorization is the HTTP Authorization header, or empty.
	Authorization string
	// Certificate is the client certificate of the TLS connection, or nil.
	// The gateway has already verified its chain (A00.FR.403).
	Certificate *x509.Certificate
	// TLS reports whether the connection is over TLS.
	TLS bool
}

// New returns a station with security profile 0 and no password.
func New(identity string) Station {
	return Station{
		Identity:           identity,
		Subprotocol:        "",
		Key:                noKey,
		KeyChanges:         nil,
		ProfileChanges:     nil,
		SecurityProfile:    ocppsecurity.ProfileNone,
		CertificateSubject: noSubject,
	}
}

// noKey is the hash of a station without a password.
var noKey ocppsecurity.KeyHash //nolint:gochecknoglobals // a zero value

// noSubject is the certificate subject of a station that has none.
//
//nolint:gochecknoglobals // a zero value
var noSubject ocppsecurity.StationSubject

// HasKey reports whether the station has a password.
func (s Station) HasKey() bool {
	return s.Key != noKey
}

// HasCertificateSubject reports whether the station has a certificate
// subject. Without one it cannot connect with security profile 3.
func (s Station) HasCertificateSubject() bool {
	return s.CertificateSubject != noSubject
}

// Equal reports whether s and other are the same in every field.
func (s Station) Equal(other Station) bool {
	return s.Identity == other.Identity &&
		s.Subprotocol == other.Subprotocol &&
		s.Key == other.Key &&
		s.SecurityProfile == other.SecurityProfile &&
		s.CertificateSubject == other.CertificateSubject &&
		slices.Equal(s.KeyChanges, other.KeyChanges) &&
		slices.Equal(s.ProfileChanges, other.ProfileChanges)
}

// Admit checks a connection request. It returns [ErrRefused] when the
// request does not match the security profile of the station (OCPP 1.6
// Security Whitepaper, A00.FR.002), its password (A00.FR.207), or the
// subject that its client certificate must hold (A00.FR.404 and A00.FR.405).
//
// A station with an open change may use the old value or the new one. When it
// uses the new one, the returned station has it as its only value: a station
// that connected with a higher profile can never go back (A05.FR.09).
//
// Profile 0 asks for nothing.
func (s Station) Admit(request Request) (Station, error) {
	// The new profile comes first: a request can match both profile 0 and
	// a new one.
	for _, change := range slices.Backward(s.ProfileChanges) {
		admitted, ok := s.connect(change.Profile, request)
		if ok {
			return admitted.SetProfile(change.Profile), nil
		}
	}

	admitted, ok := s.connect(s.SecurityProfile, request)
	if !ok {
		return s, ErrRefused
	}

	return admitted, nil
}

// SetKey gives the station a password, and ends every open change of it.
func (s Station) SetKey(key ocppsecurity.KeyHash) Station {
	s.Key = key
	s.KeyChanges = nil

	return s
}

// SetProfile gives the station a security profile, and ends every open
// change of it.
func (s Station) SetProfile(profile ocppsecurity.Profile) Station {
	s.SecurityProfile = profile
	s.ProfileChanges = nil

	return s
}

// SetCertificateSubject gives the station the subject that its client
// certificate must hold.
func (s Station) SetCertificateSubject(
	subject ocppsecurity.StationSubject,
) Station {
	s.CertificateSubject = subject

	return s
}

// ProposeKey opens a change of the password, sent in the CALL messageID.
func (s Station) ProposeKey(
	messageID string,
	key ocppsecurity.KeyHash,
) Station {
	s.KeyChanges = appendChange(
		s.KeyChanges, KeyChange{MessageID: messageID, Key: key},
	)

	return s
}

// ProposeProfile opens a change of the security profile, sent in the CALL
// messageID.
func (s Station) ProposeProfile(
	messageID string,
	profile ocppsecurity.Profile,
) Station {
	s.ProfileChanges = appendChange(
		s.ProfileChanges,
		ProfileChange{MessageID: messageID, Profile: profile},
	)

	return s
}

// Accept applies the change that the CALL messageID carried, after the
// station accepted it. The old password is no longer right (A01.FR.03). A
// change of the profile stays open until the station connects with the new
// profile, because the station goes back to the old one when it cannot
// (A05.FR.08). Accept changes nothing when the CALL carried no change.
func (s Station) Accept(messageID string) Station {
	for _, change := range s.KeyChanges {
		if change.MessageID == messageID {
			return s.SetKey(change.Key)
		}
	}

	return s
}

// Discard ends the change that the CALL messageID carried, after the station
// refused it. The old value stays (A01.FR.04).
func (s Station) Discard(messageID string) Station {
	s.KeyChanges = slices.DeleteFunc(
		slices.Clone(s.KeyChanges),
		func(change KeyChange) bool { return change.MessageID == messageID },
	)
	s.ProfileChanges = slices.DeleteFunc(
		slices.Clone(s.ProfileChanges),
		func(change ProfileChange) bool {
			return change.MessageID == messageID
		},
	)

	return s
}

// connect checks request against profile. It returns the station with the
// password that request holds.
func (s Station) connect(
	profile ocppsecurity.Profile,
	request Request,
) (Station, bool) {
	switch {
	case profile == ocppsecurity.ProfileNone:
		return s, true
	case profile.UsesTLS() != request.TLS:
		return s, false
	case !profile.UsesAuthorizationKey():
		err := s.CertificateSubject.CheckCertificate(request.Certificate)

		return s, err == nil
	case s.Key.CheckBasic(request.Authorization, request.Identity) == nil:
		return s, true
	default:
		return s.connectWithNewKey(request)
	}
}

func (s Station) connectWithNewKey(request Request) (Station, bool) {
	for _, change := range slices.Backward(s.KeyChanges) {
		err := change.Key.CheckBasic(request.Authorization, request.Identity)
		if err == nil {
			return s.SetKey(change.Key), true
		}
	}

	return s, false
}

// appendChange returns a new list with change at the end, without the oldest
// changes over maxChanges.
func appendChange[C any](changes []C, change C) []C {
	longer := append(slices.Clone(changes), change)

	return longer[max(len(longer)-maxChanges, first):]
}
