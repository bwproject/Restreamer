// Package twitch implements Twitch Enhanced Broadcasting configuration negotiation.
package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	ConfigurationURL = "https://ingest.twitch.tv/api/v3/GetClientConfiguration"
	SchemaVersion = "2025-01-25"
	maxResponseBytes = 4 << 20
	maxVideoTracks = 5
)

type Client struct { HTTPClient *http.Client; Endpoint string }

type Request struct {
	Service string `json:"service"`
	SchemaVersion string `json:"schema_version"`
	Authentication string `json:"authentication"`
	Client ClientInfo `json:"client"`
	Capabilities Capabilities `json:"capabilities"`
	Preferences Preferences `json:"preferences"`
}
type ClientInfo struct {
	Name string `json:"name"`
	Version string `json:"version"`
	SupportedCodecs []string `json:"supported_codecs"`
}
type Capabilities struct {
	Client ClientCapabilities `json:"client"`
	CPU CPU `json:"cpu"`
	Memory Memory `json:"memory"`
	System System `json:"system"`
	GPU []GPU `json:"gpu,omitempty"`
}
type ClientCapabilities struct {
	CanvasWidth uint32 `json:"canvas_width"`
	CanvasHeight uint32 `json:"canvas_height"`
	Width uint32 `json:"width"`
	Height uint32 `json:"height"`
	FPSNumerator uint32 `json:"fps_numerator"`
	FPSDenominator uint32 `json:"fps_denominator"`
	Name string `json:"name"`
	Version string `json:"version"`
	VODTrackAudio bool `json:"vod_track_audio"`
}
type CPU struct {
	PhysicalCores int32 `json:"physical_cores"`
	LogicalCores int32 `json:"logical_cores"`
	Speed *uint32 `json:"speed,omitempty"`
	Name *string `json:"name,omitempty"`
}
type Memory struct {
	Total uint64 `json:"total"`
	Free uint64 `json:"free"`
}
type System struct {
	Version string `json:"version"`
	Name string `json:"name"`
	Build int `json:"build"`
	Release string `json:"release"`
	Revision string `json:"revision"`
	Bits int `json:"bits"`
	ARM bool `json:"arm"`
	ARMEmulation bool `json:"armEmulation"`
}
type GPU struct {
	Model string `json:"model"`
	VendorID uint32 `json:"vendor_id"`
	DeviceID uint32 `json:"device_id"`
	DedicatedVideoMemory uint64 `json:"dedicated_video_memory"`
	SharedSystemMemory uint64 `json:"shared_system_memory"`
	DriverVersion *string `json:"driver_version,omitempty"`
}
type Preferences struct {
	MaximumAggregateBitrate *uint64 `json:"maximum_aggregate_bitrate,omitempty"`
	MaximumVideoTracks *uint32 `json:"maximum_video_tracks,omitempty"`
	VODTrackAudio bool `json:"vod_track_audio"`
	CompositionGPUIndex *uint32 `json:"composition_gpu_index,omitempty"`
	AudioSamplesPerSec uint32 `json:"audio_samples_per_sec"`
	AudioChannels uint32 `json:"audio_channels"`
	AudioMaxBufferingMS uint32 `json:"audio_max_buffering_ms"`
	AudioFixedBuffering bool `json:"audio_fixed_buffering"`
	Canvases []Canvas `json:"canvases"`
}
type Canvas struct {
	Width uint32 `json:"width"`
	Height uint32 `json:"height"`
	CanvasWidth uint32 `json:"canvas_width"`
	CanvasHeight uint32 `json:"canvas_height"`
	Framerate Framerate `json:"framerate"`
}
type Framerate struct {
	Numerator uint32 `json:"numerator"`
	Denominator uint32 `json:"denominator"`
}
type Configuration struct {
	Meta Meta `json:"meta"`
	Status *Status `json:"status,omitempty"`
	IngestEndpoints []IngestEndpoint `json:"ingest_endpoints"`
	EncoderConfigurations []VideoEncoderConfig `json:"encoder_configurations"`
	AudioConfigurations AudioConfigurations `json:"audio_configurations"`
}
type Meta struct {
	Service string `json:"service"`
	SchemaVersion string `json:"schema_version"`
	ConfigID string `json:"config_id"`
}
type Status struct {
	Result string `json:"result"`
	HTMLEnUS string `json:"html_en_us,omitempty"`
}
type IngestEndpoint struct {
	Protocol string `json:"protocol"`
	URLTemplate string `json:"url_template"`
	Authentication *string `json:"authentication,omitempty"`
}
type VideoEncoderConfig struct {
	Type string `json:"type"`
	Width uint32 `json:"width"`
	Height uint32 `json:"height"`
	Framerate *Framerate `json:"framerate,omitempty"`
	GPUScaleType *string `json:"gpu_scale_type,omitempty"`
	ColorSpace *string `json:"colorspace,omitempty"`
	Range *string `json:"range,omitempty"`
	Format *string `json:"format,omitempty"`
	BitrateInterpolationPoints json.RawMessage `json:"bitrate_interpolation_points,omitempty"`
	Settings json.RawMessage `json:"settings,omitempty"`
	CanvasIndex uint32 `json:"canvas_index"`
}
type AudioConfigurations struct {
	Live []AudioEncoderConfig `json:"live"`
	VOD []AudioEncoderConfig `json:"vod,omitempty"`
}
type AudioEncoderConfig struct {
	Codec string `json:"codec"`
	TrackID uint32 `json:"track_id"`
	Channels uint32 `json:"channels"`
	Settings json.RawMessage `json:"settings,omitempty"`
}

func (c *Client) GetClientConfiguration(ctx context.Context, request Request) (*Configuration, error) {
	endpoint := c.Endpoint
	if endpoint == "" { endpoint = ConfigurationURL }
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("twitch: invalid configuration endpoint")
	}
	if parsed.Scheme != "https" && parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" {
		return nil, errors.New("twitch: configuration endpoint must use HTTPS")
	}
	if request.Service == "" { request.Service = "IVS" }
	if request.SchemaVersion == "" { request.SchemaVersion = SchemaVersion }
	if strings.TrimSpace(request.Authentication) == "" {
		return nil, errors.New("twitch: stream key is required for configuration negotiation")
	}
	if request.Client.Name == "" || request.Client.Version == "" {
		return nil, errors.New("twitch: client name and version are required")
	}
	if request.Preferences.MaximumVideoTracks != nil && (*request.Preferences.MaximumVideoTracks < 2 || *request.Preferences.MaximumVideoTracks > maxVideoTracks) {
		return nil, fmt.Errorf("twitch: maximum video tracks must be between 2 and %d", maxVideoTracks)
	}
	body, err := json.Marshal(request)
	if err != nil { return nil, fmt.Errorf("twitch: encode request: %w", err) }
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil { return nil, fmt.Errorf("twitch: create request: %w", err) }
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpClient := c.HTTPClient
	if httpClient == nil { httpClient = &http.Client{Timeout: 10 * time.Second} }
	response, err := httpClient.Do(httpRequest)
	if err != nil { return nil, fmt.Errorf("twitch: configuration request failed: %w", err) }
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil { return nil, fmt.Errorf("twitch: read configuration response: %w", err) }
	if len(responseBody) > maxResponseBytes { return nil, errors.New("twitch: configuration response exceeds 4 MiB") }
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("twitch: configuration endpoint returned HTTP %d", response.StatusCode)
	}
	var config Configuration
	if err := json.Unmarshal(responseBody, &config); err != nil {
		return nil, fmt.Errorf("twitch: decode configuration response: %w", err)
	}
	if err := config.Validate(); err != nil { return nil, err }
	return &config, nil
}

func (c *Configuration) Validate() error {
	if c == nil { return errors.New("twitch: empty configuration") }
	if c.Status != nil && c.Status.Result == "error" {
		return fmt.Errorf("twitch: configuration status is error: %s", c.Status.HTMLEnUS)
	}
	if c.Status != nil && c.Status.Result != "" && c.Status.Result != "success" && c.Status.Result != "warning" {
		return fmt.Errorf("twitch: unsupported configuration status %q", c.Status.Result)
	}
	if len(c.IngestEndpoints) == 0 { return errors.New("twitch: configuration contains no ingest endpoints") }
	hasRTMP := false
	for _, endpoint := range c.IngestEndpoints {
		protocol := strings.ToUpper(endpoint.Protocol)
		if (protocol == "RTMP" || protocol == "RTMPS") && endpoint.URLTemplate != "" {
			hasRTMP = true
			break
		}
	}
	if !hasRTMP { return errors.New("twitch: configuration contains no RTMP/RTMPS ingest endpoint") }
	if len(c.EncoderConfigurations) == 0 || len(c.EncoderConfigurations) > maxVideoTracks {
		return fmt.Errorf("twitch: expected 1-%d video encoder configurations, got %d", maxVideoTracks, len(c.EncoderConfigurations))
	}
	for i, encoder := range c.EncoderConfigurations {
		if encoder.Type == "" || encoder.Width == 0 || encoder.Height == 0 || encoder.Width > 7680 || encoder.Height > 4320 {
			return fmt.Errorf("twitch: invalid video encoder configuration at index %d", i)
		}
	}
	if len(c.AudioConfigurations.Live) == 0 { return errors.New("twitch: configuration contains no live audio encoder") }
	for i, encoder := range c.AudioConfigurations.Live {
		if encoder.Codec == "" || encoder.Channels == 0 {
			return fmt.Errorf("twitch: invalid live audio encoder configuration at index %d", i)
		}
	}
	return nil
}

func (c *Configuration) PreferredIngestEndpoint() (IngestEndpoint, error) {
	if err := c.Validate(); err != nil { return IngestEndpoint{}, err }
	for _, endpoint := range c.IngestEndpoints {
		if strings.EqualFold(endpoint.Protocol, "RTMPS") { return endpoint, nil }
	}
	for _, endpoint := range c.IngestEndpoints {
		if strings.EqualFold(endpoint.Protocol, "RTMP") { return endpoint, nil }
	}
	return IngestEndpoint{}, errors.New("twitch: no usable ingest endpoint")
}


// BuildIngestURL creates the single E-RTMP publish URL returned by Twitch.
// Twitch may return a per-session authentication token; when present it replaces
// the supplied stream key. Query parameters attached to the user's stream key
// (for example bandwidthtest=1) and the negotiated clientConfigId are preserved.
func (c *Configuration) BuildIngestURL(endpoint IngestEndpoint, streamKey string) (string, error) {
	if strings.TrimSpace(streamKey) == "" {
		return "", errors.New("twitch: stream key is required")
	}
	protocol := strings.ToLower(endpoint.Protocol)
	if protocol != "rtmp" && protocol != "rtmps" {
		return "", fmt.Errorf("twitch: unsupported ingest protocol %q", endpoint.Protocol)
	}
	if strings.TrimSpace(endpoint.URLTemplate) == "" {
		return "", errors.New("twitch: ingest URL template is empty")
	}

	key := streamKey
	keyQuery := ""
	if i := strings.IndexByte(key, '?'); i >= 0 {
		key, keyQuery = key[:i], key[i+1:]
	}
	if key == "" {
		return "", errors.New("twitch: stream key is empty")
	}

	authentication := key
	if endpoint.Authentication != nil && strings.TrimSpace(*endpoint.Authentication) != "" {
		authentication = *endpoint.Authentication
	}

	rawURL := strings.ReplaceAll(endpoint.URLTemplate, "{stream_key}", authentication)
	if strings.Contains(rawURL, "{stream_key}") {
		return "", errors.New("twitch: ingest URL contains an unresolved stream key placeholder")
	}
	if !strings.Contains(endpoint.URLTemplate, "{stream_key}") {
		rawURL = strings.TrimRight(rawURL, "/") + "/" + authentication
	}

	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || strings.ToLower(u.Scheme) != protocol {
		return "", errors.New("twitch: invalid ingest URL template")
	}
	if keyQuery != "" {
		extra, err := url.ParseQuery(keyQuery)
		if err != nil {
			return "", fmt.Errorf("twitch: invalid stream key query: %w", err)
		}
		query := u.Query()
		for name, values := range extra {
			for _, value := range values {
				query.Add(name, value)
			}
		}
		u.RawQuery = query.Encode()
	}
	if c != nil && c.Meta.ConfigID != "" {
		query := u.Query()
		query.Set("clientConfigId", c.Meta.ConfigID)
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}
