//go:build !functional && !integration

package operator_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/internal/testutil"
	"github.com/evcorehq/ocpp/operator"
)

// The longest slug is one label of a host name (RFC 1035 section 2.3.4).
const (
	longest = 63
	tooLong = longest + 1
	oneLess = longest - 1
)

const manyTimes = 100

func TestMemory(t *testing.T) {
	t.Parallel()

	testutil.OperatorStore(t, operator.NewMemory())
}

func TestMemory_EndedContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	testutil.OperatorStoreFault(ctx, t, operator.NewMemory())
}

func TestDefault(t *testing.T) {
	t.Parallel()

	if !operator.Default().IsDefault() {
		t.Error("the default operator is not the default one")
	}

	other := operator.Default()
	other.ID = operator.NewID()

	if other.IsDefault() {
		t.Error("another operator is the default one")
	}
}

// An id is a UUID of version 4, and a token has 256 random bits. Two are never
// the same.
func TestNewIDAndToken(t *testing.T) {
	t.Parallel()

	uuid := regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-" +
		"4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	token := regexp.MustCompile(`^[0-9a-f]{64}$`)

	for range manyTimes {
		first, second := operator.NewID(), operator.NewID()
		if !uuid.MatchString(first) || first == second {
			t.Fatalf("ids %q and %q", first, second)
		}

		first, second = operator.NewToken(), operator.NewToken()
		if !token.MatchString(first) || first == second {
			t.Fatalf("tokens %q and %q", first, second)
		}
	}
}

func TestParseSlug(t *testing.T) {
	t.Parallel()

	for text, valid := range map[string]bool{
		"9":                          true,
		"acme":                       true,
		"acme-2":                     true,
		"a-b--c":                     true,
		strings.Repeat("a", longest): true,
		strings.Repeat("a", tooLong): false,
		"":                           false,
		"-acme":                      false,
		"acme-":                      false,
		"Acme":                       false,
		"a.b":                        false,
		"a_b":                        false,
		"a b":                        false,
		"energía":                    false,
		// The form of an internationalized name (RFC 5891).
		"xn--acme": false,
		"ab--c":    false,
	} {
		slug, err := operator.ParseSlug(text)

		switch {
		case valid && (err != nil || string(slug) != text):
			t.Errorf("ParseSlug(%q) = %q, %v", text, slug, err)
		case !valid && !errors.Is(err, operator.ErrInvalidSlug):
			t.Errorf("ParseSlug(%q): %v, want ErrInvalidSlug", text, err)
		default:
		}
	}
}

func TestNewSlug(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"ACME":                "acme",
		"Energía Sur S.L.":    "energia-sur-s-l",
		"  Stadtwerke Köln  ": "stadtwerke-koln",
		"Straße & Łódź":       "strasse-lodz",
		"Ærø Ladestander":     "aero-ladestander",
		"E.ON / Drive":        "e-on-drive",
		"İstanbul Şarj":       "istanbul-sarj",
		"ＡＢＣ １２":              "abc-12",
		"A B  C":              "a-b-c",
		"Charge 24/7":         "charge-24-7",
		"XN--Company":         "xn-company",
		// The cut at 63 characters leaves no hyphen at the end.
		strings.Repeat("n", oneLess) + " b": strings.Repeat("n", oneLess),
		"":                                  "",
		"Енергія":                           "",
		"!!! ---":                           "",
	} {
		slug, err := operator.NewSlug(name)
		if string(slug) != want ||
			(want == "") != errors.Is(err, operator.ErrInvalidSlug) {
			t.Errorf("NewSlug(%q) = %q, %v; want %q", name, slug, err, want)
		}
	}
}

// Every slug that NewSlug makes is one that ParseSlug accepts.
func FuzzNewSlug(f *testing.F) {
	f.Add("Energía Sur S.L.")
	f.Add("xn--acme")
	f.Add(strings.Repeat("a ", longest))

	f.Fuzz(func(t *testing.T, name string) {
		slug, err := operator.NewSlug(name)
		if err != nil {
			return
		}

		_, err = operator.ParseSlug(string(slug))
		if err != nil {
			t.Errorf("NewSlug(%q) = %q, which is not valid", name, slug)
		}
	})
}
