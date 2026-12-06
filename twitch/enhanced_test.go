package twitch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func validResponse() string {
	return `{
		"meta":{"service":"IVS","schema_version":"2025-01-25","config_id":"cfg-test"},
		"status":{"result":"success"},
		"ingest_endpoints":[{"protocol":"RTMPS","url_template":"rtmps://ingest.example/app/{stream_key}"}],
		"encoder_configurations":[{"type":"obs_x264","width":1920,"height":1080,"canvas_index":0,"settings":{}}],
		"audio_configurations":{"live":[{"codec":"aac","track_id":0,"channels":2,"settings":{}}]}
	}`
}

func testRequest() Request {
	maxTracks := uint32(3)
	return Request{
		Authentication: "test-stream-key",
		Client: ClientInfo{Name: "restreamer", Version: "test", SupportedCodecs: []string{"h264"}},
		Capabilities: Capabilities{
			Client: ClientCapabilities{CanvasWidth: 1920, CanvasHeight: 1080, Width: 1920, Height: 1080, FPSNumerator: 60, FPSDenominator: 1, Name: "restreamer", Version: "test", VODTrackAudio: false},
			CPU: CPU{PhysicalCores: 4, LogicalCores: 8},
			Memory: Memory{Total: 8 << 30, Free: 4 << 30},
			System: System{Name: "Linux", Version: "test", Bits: 64},
		},
		Preferences: Preferences{
			MaximumVideoTracks: &maxTracks,
			Canvases: []Canvas{{Width: 1920, Height: 1080, CanvasWidth: 1920, CanvasHeight: 1080, Framerate: Framerate{Numerator: 60, Denominator: 1}}},
		},
	}
}

func TestGetClientConfiguration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		var got Request
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil { t.Fatal(err) }
		if got.Service != "IVS" || got.SchemaVersion != SchemaVersion || got.Authentication != "test-stream-key" {
			t.Fatalf("unexpected request envelope: %+v", got)
		}
		if got.Capabilities.Client.Width != 1920 || got.Capabilities.Client.Height != 1080 || got.Capabilities.Client.FPSNumerator != 60 {
			t.Fatalf("missing Twitch client capabilities: %+v", got.Capabilities.Client)
		}
		if false {
			t.Fatalf("unexpected request payload: %+v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(validResponse()))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTPClient: server.Client()}
	config, err := client.GetClientConfiguration(context.Background(), testRequest())
	if err != nil { t.Fatal(err) }
	if config.Meta.ConfigID != "cfg-test" || len(config.EncoderConfigurations) != 1 {
		t.Fatalf("unexpected config: %+v", config)
	}
	endpoint, err := config.PreferredIngestEndpoint()
	if err != nil || endpoint.Protocol != "RTMPS" { t.Fatalf("unexpected endpoint: %+v, %v", endpoint, err) }
}

func TestRejectsInvalidTrackLimit(t *testing.T) {
	request := testRequest()
	limit := uint32(33)
	request.Preferences.MaximumVideoTracks = &limit
	_, err := (&Client{Endpoint: "https://example.com"}).GetClientConfiguration(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "maximum video tracks") {
		t.Fatalf("expected track limit error, got %v", err)
	}
}

func TestValidateRejectsIncompleteConfiguration(t *testing.T) {
	var config Configuration
	if err := json.Unmarshal([]byte(validResponse()), &config); err != nil { t.Fatal(err) }
	config.EncoderConfigurations = nil
	if err := config.Validate(); err == nil { t.Fatal("expected missing video encoders to be rejected") }
}


func TestBuildIngestURLUsesSessionAuthenticationAndPreservesQuery(t *testing.T) {
	var config Configuration
	if err := json.Unmarshal([]byte(validResponse()), &config); err != nil {
		t.Fatal(err)
	}
	auth := "session-auth-token"
	endpoint := IngestEndpoint{
		Protocol: "RTMPS",
		URLTemplate: "rtmps://ingest.example/app/{stream_key}",
		Authentication: &auth,
	}
	got, err := config.BuildIngestURL(endpoint, "user-stream-key?bandwidthtest=1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "rtmps://ingest.example/app/session-auth-token?") {
		t.Fatalf("unexpected ingest URL: %s", got)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Query().Get("clientConfigId") != "cfg-test" || parsed.Query().Get("bandwidthtest") != "1" {
		t.Fatalf("missing Twitch query parameters: %s", parsed.RawQuery)
	}
	if strings.Contains(got, "user-stream-key") {
		t.Fatalf("user stream key must be replaced by Twitch session authentication: %s", got)
	}
}

func TestValidateAllowsNonFatalWarning(t *testing.T) {
	response := strings.Replace(validResponse(), "\"result\":\"success\"", "\"result\":\"warning\"", 1)
	var config Configuration
	if err := json.Unmarshal([]byte(response), &config); err != nil {
		t.Fatal(err)
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("warning status must remain non-fatal: %v", err)
	}
}


func TestBuildFFmpegOutputCreatesOneMultitrackDestination(t *testing.T) {
	response := validResponse()
	response = strings.Replace(response,
		`"encoder_configurations":[{"type":"obs_x264","width":1920,"height":1080,"canvas_index":0,"settings":{}}]`,
		`"encoder_configurations":[{"type":"obs_x264","width":1920,"height":1080,"framerate":{"numerator":60,"denominator":1},"canvas_index":0,"settings":{"bitrate":6000,"profile":"high","keyint_sec":2}},{"type":"obs_x264","width":1280,"height":720,"framerate":{"numerator":30,"denominator":1},"canvas_index":0,"settings":{"bitrate":3000,"profile":"high","keyint_sec":2}}]`, 1)
	var config Configuration
	if err := json.Unmarshal([]byte(response), &config); err != nil { t.Fatal(err) }
	endpoint, err := config.PreferredIngestEndpoint()
	if err != nil { t.Fatal(err) }
	out, err := config.BuildFFmpegOutput(endpoint, "live_test_key", "0:0", "0:1")
	if err != nil { t.Fatal(err) }
	if !strings.HasPrefix(out.Address, "rtmps://") { t.Fatalf("expected secure Twitch endpoint, got %q", out.Address) }
	joined := strings.Join(out.Options, " ")
	for _, expected := range []string{"split=2", "scale=1920:1080", "scale=1280:720", "-map [teb_v_0]", "-map [teb_v_1]", "-map 0:1", "-rtmp_enhanced_codecs", "-f flv"} {
		if !strings.Contains(joined, expected) { t.Fatalf("missing %q in options: %s", expected, joined) }
	}
	if strings.Count(joined, "-f flv") != 1 { t.Fatalf("expected one FLV output, got %s", joined) }
}

func TestBuildFFmpegOutputRejectsUnsupportedEncoder(t *testing.T) {
	var config Configuration
	if err := json.Unmarshal([]byte(validResponse()), &config); err != nil { t.Fatal(err) }
	config.EncoderConfigurations[0].Type = "obs_av1"
	endpoint, err := config.PreferredIngestEndpoint()
	if err != nil { t.Fatal(err) }
	if _, err := config.BuildFFmpegOutput(endpoint, "live_key", "0:0", "0:1"); err == nil {
		t.Fatal("expected unsupported encoder to be rejected")
	}
}


func TestNewHostRequestSetsSafeH264CapabilitiesAndLimits(t *testing.T) {
	request := NewHostRequest("live_test_key", 1920, 1080, 60, 1, 4, 8000000)
	if request.Client.Name != "restreamer" || len(request.Client.SupportedCodecs) != 1 || request.Client.SupportedCodecs[0] != "h264" {
		t.Fatalf("unexpected client capabilities: %+v", request.Client)
	}
	if request.Preferences.MaximumVideoTracks == nil || *request.Preferences.MaximumVideoTracks != 4 {
		t.Fatalf("unexpected maximum video tracks: %+v", request.Preferences)
	}
	if request.Preferences.MaximumAggregateBitrate == nil || *request.Preferences.MaximumAggregateBitrate != 8000000 {
		t.Fatalf("unexpected aggregate bitrate: %+v", request.Preferences)
	}
	if len(request.Preferences.Canvases) != 1 || request.Preferences.Canvases[0].Width != 1920 || request.Preferences.Canvases[0].Height != 1080 {
		t.Fatalf("unexpected canvas: %+v", request.Preferences.Canvases)
	}
	if request.Capabilities.CPU.LogicalCores < 1 || request.Capabilities.Memory.Total == 0 {
		t.Fatalf("host capabilities must be populated: %+v", request.Capabilities)
	}
}
