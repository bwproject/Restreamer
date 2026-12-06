package twitch

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildFFmpegOutputCreatesOneMultitrackOutput(t *testing.T) {
	config := &Configuration{
		Meta: Meta{ConfigID: "cfg-multitrack"},
		Status: &Status{Result: "success"},
		IngestEndpoints: []IngestEndpoint{{
			Protocol: "RTMPS",
			URLTemplate: "rtmps://ingest.example/app/{stream_key}",
		}},
		EncoderConfigurations: []VideoEncoderConfig{
			{Type: "obs_x264", Width: 1920, Height: 1080, Framerate: &Framerate{Numerator: 60, Denominator: 1}, Settings: json.RawMessage(`{"bitrate":6000,"profile":"high","keyint_sec":2,"preset":"veryfast"}`)},
			{Type: "obs_x264", Width: 1280, Height: 720, Framerate: &Framerate{Numerator: 60, Denominator: 1}, Settings: json.RawMessage(`{"bitrate":3000,"profile":"high","keyint_sec":2,"preset":"veryfast"}`)},
		},
		AudioConfigurations: AudioConfigurations{
			Live: []AudioEncoderConfig{{Codec: "aac", TrackID: 0, Channels: 2, Settings: json.RawMessage(`{"bitrate":160}`)}},
		},
	}

	output, err := config.BuildFFmpegOutput(config.IngestEndpoints[0], "live_test_key", "0:0", "0:1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(output.Address, "rtmps://") || !strings.Contains(output.Address, "clientConfigId=cfg-multitrack") {
		t.Fatalf("unexpected Twitch ingest address: %q", output.Address)
	}

	joined := strings.Join(output.Options, " ")
	for _, expected := range []string{
		"-filter_complex",
		"[0:0]split=2",
		"scale=1920:1080",
		"scale=1280:720",
		"-map [teb_v_0]",
		"-map [teb_v_1]",
		"-c:v:0 libx264",
		"-c:v:1 libx264",
		"-map 0:1",
		"-c:a aac",
		"-rtmp_enhanced_codecs avc1,hvc1,av01,vp09",
		"-f flv",
	} {
		if !strings.Contains(joined, expected) {
			t.Errorf("FFmpeg options do not contain %q: %s", expected, joined)
		}
	}
	if strings.Count(joined, "-map") != 3 {
		t.Fatalf("expected exactly two video maps and one shared audio map, got: %s", joined)
	}
}

func TestBuildFFmpegOutputRejectsUnsupportedVideoCodec(t *testing.T) {
	config := &Configuration{
		Status: &Status{Result: "success"},
		IngestEndpoints: []IngestEndpoint{{Protocol: "RTMPS", URLTemplate: "rtmps://ingest.example/app/{stream_key}"}},
		EncoderConfigurations: []VideoEncoderConfig{{Type: "obs_av1", Width: 1920, Height: 1080}},
		AudioConfigurations: AudioConfigurations{Live: []AudioEncoderConfig{{Codec: "aac", Channels: 2}}},
	}
	_, err := config.BuildFFmpegOutput(config.IngestEndpoints[0], "live_test_key", "0:0", "0:1")
	if err == nil {
		t.Fatal("expected unsupported negotiated video codec to be rejected")
	}
}

func TestNormalizeX264Preset(t *testing.T) {
	tests := map[string]string{
		"p1": "ultrafast",
		"p3": "veryfast",
		"p5": "fast",
		"p6": "medium",
		"p7": "slow",
		"superfast": "superfast",
		"unknown": "veryfast",
	}
	for input, want := range tests {
		if got := normalizeX264Preset(input); got != want {
			t.Errorf("normalizeX264Preset(%q) = %q, want %q", input, got, want)
		}
	}
}
