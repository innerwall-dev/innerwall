package identity

import (
	"crypto/x509"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestURIRoundTrip(t *testing.T) {
	for range 20 {
		id, err := NewWorkloadID()
		if err != nil {
			t.Fatal(err)
		}
		u := id.URI()
		if u.String() != "nolateral://workload/"+id.String() {
			t.Fatalf("unexpected uri %q", u)
		}
		back, err := ParseURI(u)
		if err != nil {
			t.Fatalf("parse %q: %v", u, err)
		}
		if back != id {
			t.Fatalf("round trip mismatch: %v != %v", back, id)
		}
		back, err = ParseURIString(u.String())
		if err != nil {
			t.Fatalf("parse string %q: %v", u, err)
		}
		if back != id {
			t.Fatalf("string round trip mismatch: %v != %v", back, id)
		}
	}
}

func TestNewWorkloadIDIsVersion7(t *testing.T) {
	id, err := NewWorkloadID()
	if err != nil {
		t.Fatal(err)
	}
	if v := id.UUID().Version(); v != 7 {
		t.Fatalf("uuid version = %d, want 7", v)
	}
}

func TestParseURIRejectsNonCanonicalForms(t *testing.T) {
	id := uuid.MustParse("0192f4a0-2d6e-7c1a-9b3e-5f1c2d3e4f50")
	bad := []string{
		"",
		"other://workload/" + id.String(),
		"nolateral://Workload/" + id.String(),
		"nolateral://workload/",
		"nolateral://workload",
		"nolateral://workload/" + id.String() + "/extra",
		"nolateral://workload/" + id.String() + "?x=1",
		"nolateral://workload/" + id.String() + "#frag",
		"nolateral://user@workload/" + id.String(),
		"nolateral://workload:443/" + id.String(),
		"nolateral://workload/{" + id.String() + "}",
		"nolateral://workload/urn:uuid:" + id.String(),
		"nolateral://workload/0192f4a02d6e7c1a9b3e5f1c2d3e4f50",
		"nolateral://workload/not-a-uuid",
		"nolateral://workload/00000000-0000-0000-0000-000000000000",
		"nolateral:workload/" + id.String(),
		// Another spelling of a valid id is not the id: upper case, and a
		// percent-encoded path that decodes to the canonical form.
		"nolateral://workload/" + strings.ToUpper(id.String()),
		"nolateral://workload/0192F4A0-2d6e-7c1a-9b3e-5f1c2d3e4f50",
		"nolateral://workload/%30%31%392f4a0-2d6e-7c1a-9b3e-5f1c2d3e4f50",
		"nolateral://workload/%30192f4a0-2d6e-7c1a-9b3e-5f1c2d3e4f50",
		"nolateral://workload%2F" + id.String(),
	}
	for _, s := range bad {
		if _, err := ParseURIString(s); err == nil {
			t.Errorf("ParseURIString(%q) accepted, want error", s)
		}
	}
}

func TestFromCertificate(t *testing.T) {
	id, _ := NewWorkloadID()
	other, _ := NewWorkloadID()

	t.Run("exactly one uri san", func(t *testing.T) {
		got, err := FromCertificate(&x509.Certificate{URIs: []*url.URL{id.URI()}})
		if err != nil || got != id {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("no uri san", func(t *testing.T) {
		_, err := FromCertificate(&x509.Certificate{DNSNames: []string{"host"}})
		if !errors.Is(err, ErrNoIdentity) {
			t.Fatalf("err = %v, want ErrNoIdentity", err)
		}
	})
	t.Run("nil certificate", func(t *testing.T) {
		if _, err := FromCertificate(nil); !errors.Is(err, ErrNoIdentity) {
			t.Fatalf("err = %v, want ErrNoIdentity", err)
		}
	})
	t.Run("two uri sans", func(t *testing.T) {
		_, err := FromCertificate(&x509.Certificate{URIs: []*url.URL{id.URI(), other.URI()}})
		if !errors.Is(err, ErrAmbiguousIdentity) {
			t.Fatalf("err = %v, want ErrAmbiguousIdentity", err)
		}
	})
	t.Run("foreign uri san", func(t *testing.T) {
		u, _ := url.Parse("https://example.invalid/x")
		if _, err := FromCertificate(&x509.Certificate{URIs: []*url.URL{u}}); err == nil {
			t.Fatal("foreign uri accepted")
		}
	})
}

// TestParseURIAcceptsOnlyTheFormattersSpelling is the regression for the
// two spellings an audit found accepted: an upper-case uuid and a
// percent-encoded path, each naming the same id as the canonical form.
// Only the formatter's own output parses.
func TestParseURIAcceptsOnlyTheFormattersSpelling(t *testing.T) {
	canonical := "nolateral://workload/019a0000-0000-7000-8000-000000000001"
	id, err := ParseURIString(canonical)
	if err != nil || id.URI().String() != canonical {
		t.Fatalf("canonical form = %v, %v", id, err)
	}
	for _, s := range []string{
		"nolateral://workload/019A0000-0000-7000-8000-000000000001",
		"nolateral://workload/%30%31%39a0000-0000-7000-8000-000000000001",
	} {
		if got, err := ParseURIString(s); err == nil {
			t.Errorf("ParseURIString(%q) = %s, want rejection", s, got)
		}
	}
}
