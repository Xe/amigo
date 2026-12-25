package registry

import (
	"errors"
	"math"
	"testing"
)

func TestParsePrice(t *testing.T) {
	for _, tt := range []struct {
		name, raw string
		want      int64
		invalid   bool
	}{
		{"absent", "", -1, false}, {"zero", "0", 0, false}, {"dot", "35.50", 3550, false}, {"comma", "35,5", 3550, false}, {"limit", "92233720368547758.07", math.MaxInt64, false}, {"overflow", "92233720368547758.08", 0, true}, {"precision", "3.141", 0, true}, {"negative", "-1", 0, true}, {"mixed", "3,5.0", 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePrice(tt.raw)
			if tt.invalid {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.want < 0 {
				if got != nil {
					t.Fatal("expected absent")
				}
				return
			}
			if got == nil || *got != tt.want {
				t.Fatalf("want %d cents from %q", tt.want, tt.raw)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	for _, link := range []string{"javascript:alert(1)", "https://", "/foo", "ftp://test", "http://:80", "https://bad host"} {
		if !Validate(Input{Title: "ok", URL: link})["url"] {
			t.Errorf("accepted %q", link)
		}
	}
	if fields := Validate(Input{Title: "Caf\u00e9", URL: "https://example.com/", Notes: "a\nb"}); len(fields) != 0 {
		t.Fatalf("unexpected invalid fields: %v", fields)
	}
}
