// Package registry implements the event-scoped wish registry and private shopping views.
package registry

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	ErrDenied  = errors.New("access denied")
	ErrTaken   = errors.New("already purchased")
	ErrInvalid = errors.New("invalid input")
	decimal    = regexp.MustCompile(`^[0-9]+([.,][0-9]{1,2})?$`)
)

type Input struct {
	Title, Notes, URL, Price string
	WishlistOnly             bool
}

// ParsePrice converts either supported decimal separator without rounding.
func ParsePrice(raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if !decimal.MatchString(raw) {
		return nil, ErrInvalid
	}
	units, frac, _ := strings.Cut(strings.Replace(raw, ",", ".", 1), ".")
	cents, err := strconv.ParseInt(units+(frac + "00")[:2], 10, 64)
	if err != nil {
		return nil, ErrInvalid
	}
	return &cents, nil
}

// Validate returns the names of invalid form fields.
func Validate(in Input) map[string]bool {
	invalid := map[string]bool{}
	if title := strings.TrimSpace(in.Title); title == "" || utf8.RuneCountInString(title) > 200 || !safeText(title) {
		invalid["title"] = true
	}
	if utf8.RuneCountInString(in.Notes) > 5000 || !safeText(in.Notes) {
		invalid["notes"] = true
	}
	if link := strings.TrimSpace(in.URL); link != "" {
		u, err := url.Parse(link)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || len(link) > 2048 || !safeText(link) || strings.Contains(link, "\\") {
			invalid["url"] = true
		}
	}
	if _, err := ParsePrice(in.Price); err != nil {
		invalid["price"] = true
	}
	return invalid
}

func safeText(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }
