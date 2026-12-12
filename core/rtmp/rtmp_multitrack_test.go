package rtmp

import (
	"net/url"
	"testing"
)

func TestWantsMultitrack(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"", false},
		{"token=secret", false},
		{"multitrack=1", true},
		{"multitrack=true", true},
		{"multitrack=yes", true},
		{"multitrack=on", true},
		{"multitrack=0", false},
		{"multitrack=false", false},
	}
	for _, test := range tests {
		u, err := url.Parse("rtmp://localhost/live/test?" + test.query)
		if err != nil {
			t.Fatal(err)
		}
		if got := wantsMultitrack(u); got != test.want {
			t.Errorf("wantsMultitrack(%q) = %v, want %v", test.query, got, test.want)
		}
	}
	if wantsMultitrack(nil) {
		t.Fatal("nil URL must not request multitrack")
	}
}
