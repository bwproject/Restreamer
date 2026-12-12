package api

import "testing"

func TestDestinationTargetURLAppendsEscapedStreamKey(t *testing.T) {
	got, err := destinationTargetURL("rtmps://live.example.test/app/", "key/with?reserved")
	if err != nil {
		t.Fatal(err)
	}
	want := "rtmps://live.example.test/app/key%2Fwith%3Freserved"
	if got != want {
		t.Fatalf("destinationTargetURL() = %q, want %q", got, want)
	}
}

func TestDestinationTargetURLRejectsInvalidBase(t *testing.T) {
	for _, base := range []string{
		"https://live.example.test/app",
		"rtmp://user:pass@live.example.test/app",
		"rtmps:///app",
	} {
		if _, err := destinationTargetURL(base, "stream-key"); err == nil {
			t.Errorf("destinationTargetURL(%q) expected an error", base)
		}
	}
}

func TestDestinationTargetURLRequiresKey(t *testing.T) {
	if _, err := destinationTargetURL("rtmp://live.example.test/app", ""); err == nil {
		t.Fatal("expected an error for an empty stream key")
	}
}
