package log

import (
	"net/url"
	"testing"
)

func TestRedactQuery(t *testing.T) {
	got := redactQuery("token=secret&foo=bar&access_token=other")
	values, err := url.ParseQuery(got)
	if err != nil {
		t.Fatal(err)
	}
	if values.Get("token") != "[REDACTED]" || values.Get("access_token") != "[REDACTED]" {
		t.Fatalf("sensitive query values were not redacted: %s", got)
	}
	if values.Get("foo") != "bar" {
		t.Fatalf("non-sensitive query value was changed: %s", got)
	}
}
