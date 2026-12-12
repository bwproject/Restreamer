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
