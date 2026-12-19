package restream

import (
	"reflect"
	"testing"
)

func TestTwitchInputMaps(t *testing.T) {
	video, audio, err := twitchInputMaps([]string{"-map", "0:0", "-c:v", "libx264", "-map", "0:1", "-f", "flv"})
	if err != nil { t.Fatal(err) }
	if video != "0:0" || audio != "0:1" {
		t.Fatalf("unexpected maps: video=%q audio=%q", video, audio)
	}
}

func TestTwitchInputMapsRequiresVideoAndAudio(t *testing.T) {
	if _, _, err := twitchInputMaps([]string{"-map", "0:0"}); err == nil {
		t.Fatal("expected missing audio map to be rejected")
	}
}


func TestTwitchMultitrackInputAddress(t *testing.T) {
	got, err := twitchMultitrackInputAddress("rtmp://localhost:1935/rtmp/test.stream?token=Streamer")
	if err != nil {
		t.Fatal(err)
	}
	if got != "rtmp://localhost:1935/rtmp/test.stream?multitrack=1&token=Streamer" {
		t.Fatalf("unexpected multitrack input URL: %q", got)
	}
}

func TestTwitchMultitrackInputAddressPreservesNonRTMPInputs(t *testing.T) {
	address := "https://example.test/input.m3u8?auth=abc"
	got, err := twitchMultitrackInputAddress(address)
	if err != nil {
		t.Fatal(err)
	}
	if got != address {
		t.Fatalf("non-RTMP input changed: got %q, want %q", got, address)
	}
}

func TestTwitchStreamKey(t *testing.T) {
	key, err := twitchStreamKey("rtmp://live.twitch.tv/app/live_test_key?bandwidthtest=1")
	if err != nil { t.Fatal(err) }
	if key != "live_test_key?bandwidthtest=1" {
		t.Fatalf("unexpected stream key: %q", key)
	}
}

func TestRedactTwitchIngestURL(t *testing.T) {
	command := []string{"-f", "flv", "rtmps://ingest.example/app/session-token?clientConfigId=abc"}
	got := redactTwitchIngestURL(command, command[2])
	want := []string{"-f", "flv", "[Twitch Enhanced Broadcasting ingest URL redacted]"}
	if !reflect.DeepEqual(got, want) { t.Fatalf("got %#v, want %#v", got, want) }
}
