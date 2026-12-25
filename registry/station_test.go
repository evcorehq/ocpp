//go:build !functional && !integration

package registry

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/ocppsecurity"
)

// Message IDs of the ChangeConfiguration CALLs.
const (
	firstChange  = "change-1"
	secondChange = "change-2"
	none         = 0
)

// password is a key with its hash and the header that a station sends.
type password struct {
	hash   ocppsecurity.KeyHash
	header string
}

func newPassword(t *testing.T, text string) password {
	t.Helper()

	key, err := ocppsecurity.ParseAuthorizationKey(text)
	if err != nil {
		t.Fatalf("ParseAuthorizationKey: %v", err)
	}

	hash, err := key.Hash()
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	// The digits of the tests are the hexadecimal codes of ASCII digits.
	return password{hash: hash, header: "Basic " +
		base64.StdEncoding.EncodeToString([]byte(identity+":"+key16(text)))}
}

// key16 returns the 16 bytes that text gives in hexadecimal, for a text that
// repeats the code of one ASCII digit, such as 31.
func key16(text string) string {
	const (
		size      = 16
		lastDigit = 1
		oneByte   = 2
	)

	return strings.Repeat(text[lastDigit:oneByte], size)
}

const (
	oldText   = "31313131313131313131313131313131"
	newText   = "32323232323232323232323232323232"
	otherText = "33333333333333333333333333333333"
)

func onProfile(profile ocppsecurity.Profile, key password) Station {
	station := New(identity)
	station.SecurityProfile = profile
	station.Key = key.hash

	return station
}

func overTLS(header string) Request {
	return Request{Identity: identity, Authorization: header, TLS: true}
}

func plain(header string) Request {
	return Request{Identity: identity, Authorization: header, TLS: false}
}

// The CSMS rejects a connection with another profile than the one of the
// station (Security Whitepaper, A00.FR.002), and one without the right
// password (A00.FR.207).
func TestStation_Admit(t *testing.T) {
	t.Parallel()

	key, wrong := newPassword(t, oldText), newPassword(t, otherText)

	const (
		basic       = ocppsecurity.ProfileBasic
		tlsBasic    = ocppsecurity.ProfileTLSBasic
		certificate = ocppsecurity.ProfileTLSClientCertificate
	)

	tests := map[string]struct {
		profile ocppsecurity.Profile
		request Request
		want    error
	}{
		"0, plain":            {ocppsecurity.ProfileNone, plain(""), nil},
		"1, right":            {basic, plain(key.header), nil},
		"1, wrong password":   {basic, plain(wrong.header), ErrRefused},
		"1, no header":        {basic, plain(""), ErrRefused},
		"1, over TLS":         {basic, overTLS(key.header), ErrRefused},
		"2, right":            {tlsBasic, overTLS(key.header), nil},
		"2, wrong password":   {tlsBasic, overTLS(wrong.header), ErrRefused},
		"2, without TLS":      {tlsBasic, plain(key.header), ErrRefused},
		"3 is not served yet": {certificate, overTLS(key.header), ErrRefused},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			station := onProfile(test.profile, key)

			got, err := station.Admit(test.request)
			if !errors.Is(err, test.want) || !got.Equal(station) {
				t.Errorf("Admit = %+v, %v; want the same station and %v",
					got, err, test.want)
			}
		})
	}
}

// A station without a password cannot connect on a profile that needs one.
func TestStation_AdmitWithoutKey(t *testing.T) {
	t.Parallel()

	station := New(identity)
	station.SecurityProfile = ocppsecurity.ProfileBasic

	_, err := station.Admit(plain(newPassword(t, oldText).header))
	if !errors.Is(err, ErrRefused) {
		t.Errorf("Admit: %v, want ErrRefused", err)
	}
}

func admit(t *testing.T, station Station, request Request) Station {
	t.Helper()

	got, err := station.Admit(request)
	if err != nil {
		t.Fatalf("Admit: %v", err)
	}

	return got
}

func refuse(t *testing.T, station Station, request Request) {
	t.Helper()

	_, err := station.Admit(request)
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("Admit: %v, want ErrRefused", err)
	}
}

// While the station has not answered, both passwords are right. The new one
// replaces the old one when the station connects with it.
func TestStation_OpenKeyChange(t *testing.T) {
	t.Parallel()

	before, after := newPassword(t, oldText), newPassword(t, newText)
	station := onProfile(ocppsecurity.ProfileBasic, before).
		ProposeKey(firstChange, after.hash)

	if got := admit(t, station, plain(before.header)); !got.Equal(station) {
		t.Errorf("the old password changed the station to %+v", got)
	}

	station = admit(t, station, plain(after.header))
	refuse(t, station, plain(before.header))
	admit(t, station, plain(after.header))
}

// On Accepted the old password is no longer right (A01.FR.03).
func TestStation_AcceptKey(t *testing.T) {
	t.Parallel()

	before, after := newPassword(t, oldText), newPassword(t, newText)
	station := onProfile(ocppsecurity.ProfileBasic, before).
		ProposeKey(firstChange, newPassword(t, otherText).hash).
		ProposeKey(secondChange, after.hash).
		Accept(secondChange)

	if len(station.KeyChanges) != none {
		t.Errorf("open changes = %+v, want none", station.KeyChanges)
	}

	refuse(t, station, plain(before.header))
	admit(t, station, plain(after.header))
}

// On a refusal the old password stays (A01.FR.04).
func TestStation_DiscardKey(t *testing.T) {
	t.Parallel()

	before, after := newPassword(t, oldText), newPassword(t, newText)
	station := onProfile(ocppsecurity.ProfileBasic, before).
		ProposeKey(firstChange, after.hash).
		Discard(firstChange)

	refuse(t, station, plain(after.header))
	admit(t, station, plain(before.header))
}

// The answer to a CALL that opened no change changes nothing.
func TestStation_UnknownChange(t *testing.T) {
	t.Parallel()

	station := onProfile(ocppsecurity.ProfileBasic, newPassword(t, oldText)).
		ProposeKey(firstChange, newPassword(t, newText).hash)

	for name, got := range map[string]Station{
		"Accept":  station.Accept(secondChange),
		"Discard": station.Discard(secondChange),
	} {
		if !got.Equal(station) {
			t.Errorf("%s changed the station to %+v", name, got)
		}
	}
}

// After Accepted the station can still come back with its old profile
// (A05.FR.08). Once it connected with the new one, the old one is refused
// (A05.FR.09).
func TestStation_ProfileChange(t *testing.T) {
	t.Parallel()

	key := newPassword(t, oldText)
	station := onProfile(ocppsecurity.ProfileBasic, key).
		ProposeProfile(firstChange, ocppsecurity.ProfileTLSBasic).
		Accept(firstChange)

	if got := admit(t, station, plain(key.header)); !got.Equal(station) {
		t.Errorf("the old profile changed the station to %+v", got)
	}

	station = admit(t, station, overTLS(key.header))
	if station.SecurityProfile != ocppsecurity.ProfileTLSBasic ||
		len(station.ProfileChanges) != none {
		t.Errorf("station = %+v, want profile 2 and no open change", station)
	}

	refuse(t, station, plain(key.header))
}

// A station on profile 0 goes to profile 1 and gets its password first.
func TestStation_ProfileFromNone(t *testing.T) {
	t.Parallel()

	key := newPassword(t, oldText)
	station := New(identity).
		ProposeKey(firstChange, key.hash).Accept(firstChange).
		ProposeProfile(secondChange, ocppsecurity.ProfileBasic).
		Accept(secondChange)

	station = admit(t, station, plain(key.header))
	if station.SecurityProfile != ocppsecurity.ProfileBasic {
		t.Errorf("profile = %d, want 1", station.SecurityProfile)
	}

	refuse(t, station, plain(""))
}

func TestStation_DiscardProfile(t *testing.T) {
	t.Parallel()

	key := newPassword(t, oldText)
	station := onProfile(ocppsecurity.ProfileBasic, key).
		ProposeProfile(firstChange, ocppsecurity.ProfileTLSBasic).
		Discard(firstChange)

	refuse(t, station, overTLS(key.header))
}

// A change by hand ends every open change of the same kind.
func TestStation_SetByHand(t *testing.T) {
	t.Parallel()

	key := newPassword(t, oldText)
	station := New(identity).
		ProposeKey(firstChange, newPassword(t, newText).hash).
		ProposeProfile(secondChange, ocppsecurity.ProfileTLSBasic).
		SetKey(key.hash).
		SetProfile(ocppsecurity.ProfileBasic)

	if !station.Equal(onProfile(ocppsecurity.ProfileBasic, key)) {
		t.Errorf("station = %+v, want no open change", station)
	}
}

// Changes that never get an answer do not pile up.
func TestStation_ChangeLimit(t *testing.T) {
	t.Parallel()

	station := New(identity)
	hash := newPassword(t, oldText).hash

	for range maxChanges + maxChanges {
		station = station.ProposeKey(firstChange, hash).
			ProposeProfile(firstChange, ocppsecurity.ProfileBasic)
	}

	if len(station.KeyChanges) != maxChanges ||
		len(station.ProfileChanges) != maxChanges {
		t.Errorf("open changes = %d and %d, want %d", len(station.KeyChanges),
			len(station.ProfileChanges), maxChanges)
	}
}
