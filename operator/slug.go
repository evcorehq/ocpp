package operator

import (
	"errors"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Slug is the form of the name of an operator that is valid in a host name:
// one label (RFC 1123 section 2.1), in lower case.
type Slug string

const (
	// maxSlug is the longest label (RFC 1035 section 2.3.4).
	maxSlug = 63
	hyphen  = "-"
	// The third and the fourth place of a label are both hyphens only in an
	// internationalized name (RFC 5891 section 4.2.3.1).
	tagged   = "--"
	tagPlace = 2
	// dropped tells strings.Map to leave a character out.
	dropped = -1
)

// ErrInvalidSlug reports a text that is not a slug, or a name that gives none.
var ErrInvalidSlug = errors.New(
	"a slug has 1 to 63 lowercase letters a to z, digits and hyphens, " +
		"starts and ends with a letter or a digit, and does not have " +
		"hyphens at both the third and the fourth place",
)

// ParseSlug returns text as a slug, or [ErrInvalidSlug].
func ParseSlug(text string) (Slug, error) {
	switch {
	case text == "", len(text) > maxSlug,
		strings.HasPrefix(text, hyphen), strings.HasSuffix(text, hyphen),
		strings.ContainsFunc(text, func(char rune) bool {
			return char != '-' && !inSlug(char)
		}),
		len(text) > tagPlace && strings.HasPrefix(text[tagPlace:], tagged):
		return "", ErrInvalidSlug
	default:
		return Slug(text), nil
	}
}

// NewSlug returns the slug of a name, for example "energia-sur-s-l" for
// "Energía Sur S.L.". A letter loses its accent, and one hyphen stands for
// the other characters between two words. It returns [ErrInvalidSlug] for a
// name without a letter or a digit that a slug can hold.
func NewSlug(name string) (Slug, error) {
	plain := latin().Replace(strings.ToLower(name))

	// The decomposed form has each accent as a character of its own.
	plain = strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return dropped
		}

		return char
	}, norm.NFKD.String(plain))

	words := strings.FieldsFunc(plain, func(char rune) bool {
		return !inSlug(char)
	})

	slug := strings.Join(words, hyphen)
	if len(slug) > maxSlug {
		slug = strings.TrimRight(slug[:maxSlug], hyphen)
	}

	return ParseSlug(slug)
}

// inSlug reports whether char is a letter or a digit of a slug.
func inSlug(char rune) bool {
	return 'a' <= char && char <= 'z' || '0' <= char && char <= '9'
}

// latin writes the Latin letters that have no decomposed form with the
// letters a to z.
func latin() *strings.Replacer {
	return strings.NewReplacer(
		"ß", "ss", "æ", "ae", "œ", "oe", "ø", "o", "ł", "l",
		"đ", "d", "ð", "d", "þ", "th", "ħ", "h", "ı", "i",
	)
}
