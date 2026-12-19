package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

func enhancedRTMPTestRequest() []byte {
	return []byte(`{
		"service":"IVS",
		"schema_version":"2025-01-25",
		"authentication":"obs-test-stream-key",
		"client":{"name":"obs-studio","version":"32.0.0","supported_codecs":["h264"]},
		"capabilities":{"cpu":{"physical_cores":8,"logical_cores":16},"memory":{"total":17179869184,"free":8589934592},"system":{"version":"Windows 11","name":"Windows","build":26100,"release":"11","revision":"","bits":64,"arm":false,"armEmulation":false}},
		"preferences":{"maximum_video_tracks":3,"maximum_aggregate_bitrate":12000000,"audio_samples_per_sec":48000,"audio_channels":2,"audio_max_buffering_ms":960,"audio_fixed_buffering":false,"canvases":[{"width":1280,"height":720,"canvas_width":1920,"canvas_height":1080,"framerate":{"numerator":60,"denominator":1}}]}
	}`)
}

func callEnhancedRTMPHandler(handler *EnhancedRTMPHandler, body []byte, host, target string) *httptest.ResponseRecorder {
	e := echo.New()
	request := httptest.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	request.Host = host
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	recorder := httptest.NewRecorder()
	handler.GetClientConfiguration(e.NewContext(request, recorder))
	return recorder
}

func TestEnhancedRTMPConfigurationReturnsOBSCompatibleLadder(t *testing.T) {
	handler := NewEnhancedRTMP(EnhancedRTMPConfig{
		Enabled: true,
		Address: ":1935",
		App:     "/live",
	})
	response := callEnhancedRTMPHandler(handler, enhancedRTMPTestRequest(), "stream.example.test", "/api/v1/rtmp/enhanced/config")
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected no-store cache policy, got %q", response.Header().Get("Cache-Control"))
	}

	var result struct {
		Meta struct {
			Service string `json:"service"`
			SchemaVersion string `json:"schema_version"`
			ConfigID string `json:"config_id"`
		} `json:"meta"`
		Status struct {
			Result string `json:"result"`
		} `json:"status"`
		IngestEndpoints []struct {
			Protocol string `json:"protocol"`
			URLTemplate string `json:"url_template"`
		} `json:"ingest_endpoints"`
		EncoderConfigurations []struct {
			Type string `json:"type"`
			Width uint32 `json:"width"`
			Height uint32 `json:"height"`
			Settings map[string]interface{} `json:"settings"`
		} `json:"encoder_configurations"`
		AudioConfigurations struct {
			Live []struct {
				Codec string `json:"codec"`
				Channels uint32 `json:"channels"`
			} `json:"live"`
		} `json:"audio_configurations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Meta.Service != "IVS" || result.Meta.SchemaVersion != enhancedRTMPSchemaVersion || result.Meta.ConfigID == "" {
		t.Fatalf("invalid response metadata: %+v", result.Meta)
	}
	if result.Status.Result != "success" {
		t.Fatalf("configuration was not accepted: %s", response.Body.String())
	}
	if len(result.IngestEndpoints) != 1 || result.IngestEndpoints[0].URLTemplate != "rtmp://stream.example.test:1935/live/{stream_key}" {
		t.Fatalf("unexpected ingest endpoint: %+v", result.IngestEndpoints)
	}
	if len(result.EncoderConfigurations) != 3 {
		t.Fatalf("expected 3 video renditions, got %d", len(result.EncoderConfigurations))
	}
	if result.EncoderConfigurations[0].Type != "obs_x264" || result.EncoderConfigurations[0].Width != 1920 || result.EncoderConfigurations[0].Height != 1080 {
		t.Fatalf("unexpected primary video rendition: %+v", result.EncoderConfigurations[0])
	}
	if len(result.AudioConfigurations.Live) != 1 || result.AudioConfigurations.Live[0].Codec != "aac" || result.AudioConfigurations.Live[0].Channels != 2 {
		t.Fatalf("unexpected audio configuration: %+v", result.AudioConfigurations.Live)
	}
}

func TestEnhancedRTMPConfigurationIncludesRTMPSWhenEnabled(t *testing.T) {
	handler := NewEnhancedRTMP(EnhancedRTMPConfig{
		Enabled:    true,
		Address:    "0.0.0.0:1935",
		TLSAddress: "0.0.0.0:1940",
		App:        "/live",
		TLSEnabled: true,
	})
	response := callEnhancedRTMPHandler(handler, enhancedRTMPTestRequest(), "stream.example.test:8443", "/api/v1/rtmp/enhanced/config")
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		IngestEndpoints []struct {
			Protocol string `json:"protocol"`
			URLTemplate string `json:"url_template"`
		} `json:"ingest_endpoints"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.IngestEndpoints) != 2 {
		t.Fatalf("expected RTMP and RTMPS endpoints, got %+v", result.IngestEndpoints)
	}
	if result.IngestEndpoints[0].URLTemplate != "rtmp://stream.example.test:1935/live/{stream_key}" {
		t.Fatalf("unexpected RTMP endpoint: %+v", result.IngestEndpoints[0])
	}
	if result.IngestEndpoints[1].Protocol != "RTMPS" || result.IngestEndpoints[1].URLTemplate != "rtmps://stream.example.test:1940/live/{stream_key}" {
		t.Fatalf("unexpected RTMPS endpoint: %+v", result.IngestEndpoints[1])
	}
}

func TestEnhancedRTMPConfigurationReturnsVODAudioWhenRequested(t *testing.T) {
	body := bytes.Replace(enhancedRTMPTestRequest(), []byte(`"audio_channels":2`), []byte(`"audio_channels":2,"vod_track_audio":true`), 1)
	handler := NewEnhancedRTMP(EnhancedRTMPConfig{Enabled: true, Address: ":1935", App: "/live"})
	response := callEnhancedRTMPHandler(handler, body, "stream.example.test", "/api/v1/rtmp/enhanced/config")
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		AudioConfigurations struct {
			Live []struct {
				Codec string `json:"codec"`
			} `json:"live"`
			VOD []struct {
				Codec string `json:"codec"`
				Channels uint32 `json:"channels"`
			} `json:"vod"`
		} `json:"audio_configurations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.AudioConfigurations.Live) != 1 || len(result.AudioConfigurations.VOD) != 1 {
		t.Fatalf("expected live and VOD audio configs, got %+v", result.AudioConfigurations)
	}
	if result.AudioConfigurations.VOD[0].Codec != "aac" || result.AudioConfigurations.VOD[0].Channels != 2 {
		t.Fatalf("unexpected VOD audio configuration: %+v", result.AudioConfigurations.VOD[0])
	}
}

func TestEnhancedRTMPConfigurationRequiresAPIKeyWhenRTMPTokenIsSet(t *testing.T) {
	handler := NewEnhancedRTMP(EnhancedRTMPConfig{
		Enabled: true,
		Address: ":1935",
		App:     "/live",
		Token:   "private-ingest-token",
		APIKey:  "private-api-key",
	})
	unauthorized := callEnhancedRTMPHandler(handler, enhancedRTMPTestRequest(), "stream.example.test", "/api/v1/rtmp/enhanced/config")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized response, got %d", unauthorized.Code)
	}

	authorized := callEnhancedRTMPHandler(handler, enhancedRTMPTestRequest(), "stream.example.test", "/api/v1/rtmp/enhanced/config?token=private-api-key")
	if authorized.Code != http.StatusOK {
		t.Fatalf("expected successful response, got %d: %s", authorized.Code, authorized.Body.String())
	}
	if !strings.Contains(authorized.Body.String(), "token=private-ingest-token") {
		t.Fatal("RTMP token was not included in the ingest URL")
	}
}

func TestEnhancedRTMPConfigurationRejectsOversizedRequest(t *testing.T) {
	handler := NewEnhancedRTMP(EnhancedRTMPConfig{Enabled: true, Address: ":1935"})
	body := bytes.Repeat([]byte(" "), enhancedRTMPMaxBody+1)
	response := callEnhancedRTMPHandler(handler, body, "stream.example.test", "/api/v1/rtmp/enhanced/config")
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", response.Code)
	}
}
