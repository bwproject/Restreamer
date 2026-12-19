package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v4"
)

const (
	enhancedRTMPSchemaVersion = "2025-01-25"
	enhancedRTMPMaxBody       = 64 << 10
)

type EnhancedRTMPConfig struct {
	Enabled     bool
	Address     string
	TLSAddress  string
	App         string
	Token       string
	APIKey      string
	TLSEnabled  bool
}

type EnhancedRTMPHandler struct {
	config EnhancedRTMPConfig
}

func NewEnhancedRTMP(config EnhancedRTMPConfig) *EnhancedRTMPHandler {
	return &EnhancedRTMPHandler{config: config}
}

type enhancedRTMPRequest struct {
	Service        string `json:"service"`
	SchemaVersion  string `json:"schema_version"`
	Authentication string `json:"authentication"`
	Client struct {
		SupportedCodecs []string `json:"supported_codecs"`
	} `json:"client"`
	Preferences struct {
		MaximumAggregateBitrate *uint64 `json:"maximum_aggregate_bitrate"`
		MaximumVideoTracks      *uint32 `json:"maximum_video_tracks"`
		AudioChannels           uint32  `json:"audio_channels"`
		VODTrackAudio           bool    `json:"vod_track_audio"`
		Canvases []struct {
			Width       uint32 `json:"width"`
			Height      uint32 `json:"height"`
			CanvasWidth uint32 `json:"canvas_width"`
			CanvasHeight uint32 `json:"canvas_height"`
			Framerate struct {
				Numerator   uint32 `json:"numerator"`
				Denominator uint32 `json:"denominator"`
			} `json:"framerate"`
		} `json:"canvases"`
	} `json:"preferences"`
}

type enhancedRTMPResponse struct {
	Meta struct {
		Service      string `json:"service"`
		SchemaVersion string `json:"schema_version"`
		ConfigID     string `json:"config_id"`
	} `json:"meta"`
	Status *struct {
		Result  string `json:"result"`
		HTMLEnUS string `json:"html_en_us,omitempty"`
	} `json:"status,omitempty"`
	IngestEndpoints []struct {
		Protocol   string `json:"protocol"`
		URLTemplate string `json:"url_template"`
	} `json:"ingest_endpoints"`
	EncoderConfigurations []struct {
		Type       string `json:"type"`
		Width      uint32 `json:"width"`
		Height     uint32 `json:"height"`
		Framerate *struct {
			Numerator   uint32 `json:"numerator"`
			Denominator uint32 `json:"denominator"`
		} `json:"framerate,omitempty"`
		Settings map[string]interface{} `json:"settings"`
		CanvasIndex uint32 `json:"canvas_index"`
	} `json:"encoder_configurations"`
	AudioConfigurations struct {
		Live []struct {
			Codec    string `json:"codec"`
			TrackID  uint32 `json:"track_id"`
			Channels uint32 `json:"channels"`
			Settings map[string]interface{} `json:"settings"`
		} `json:"live"`
		VOD []struct {
			Codec    string `json:"codec"`
			TrackID  uint32 `json:"track_id"`
			Channels uint32 `json:"channels"`
			Settings map[string]interface{} `json:"settings"`
		} `json:"vod,omitempty"`
	} `json:"audio_configurations"`
}

func (h *EnhancedRTMPHandler) GetClientConfiguration(c echo.Context) error {
	// The response may contain the configured RTMP ingest token and is host-specific.
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	c.Response().Header().Set("Pragma", "no-cache")

	if h == nil || !h.config.Enabled {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Enhanced RTMP ingest is disabled"})
	}
	if h.config.APIKey != "" {
		provided := c.QueryParam("token")
		if len(provided) != len(h.config.APIKey) || subtle.ConstantTimeCompare([]byte(provided), []byte(h.config.APIKey)) != 1 {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Enhanced RTMP configuration API token is missing or invalid"})
		}
	}

	request := c.Request()
	if request.ContentLength > enhancedRTMPMaxBody {
		return c.JSON(http.StatusRequestEntityTooLarge, map[string]string{"error": "configuration request is too large"})
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, enhancedRTMPMaxBody+1))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "unable to read configuration request"})
	}
	if len(body) > enhancedRTMPMaxBody {
		return c.JSON(http.StatusRequestEntityTooLarge, map[string]string{"error": "configuration request is too large"})
	}

	var input enhancedRTMPRequest
	if err := json.Unmarshal(body, &input); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid Enhanced Broadcasting request JSON"})
	}
	if strings.TrimSpace(input.Authentication) == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "OBS stream key is required"})
	}
	if !containsCodec(input.Client.SupportedCodecs, "h264") {
		return c.JSON(http.StatusOK, h.errorResponse(input.SchemaVersion, "This Restreamer profile currently requires H.264 support in OBS"))
	}
	if len(input.Preferences.Canvases) == 0 {
		return c.JSON(http.StatusOK, h.errorResponse(input.SchemaVersion, "OBS did not provide a video canvas configuration"))
	}

	canvas := input.Preferences.Canvases[0]
	// OBS reports both the output resolution and the base canvas. Renditions
	// are scaled from the base canvas, so prefer it when it is available.
	width := canvas.CanvasWidth
	height := canvas.CanvasHeight
	if width == 0 {
		width = canvas.Width
	}
	if height == 0 {
		height = canvas.Height
	}
	if width < 160 || height < 90 || width > 7680 || height > 4320 {
		return c.JSON(http.StatusOK, h.errorResponse(input.SchemaVersion, "OBS supplied an unsupported canvas size"))
	}

	fpsNum, fpsDen := canvas.Framerate.Numerator, canvas.Framerate.Denominator
	if fpsNum == 0 {
		fpsNum = 30
	}
	if fpsDen == 0 {
		fpsDen = 1
	}
	if uint64(fpsNum) > uint64(fpsDen)*120 {
		return c.JSON(http.StatusOK, h.errorResponse(input.SchemaVersion, "OBS supplied an unsupported frame rate"))
	}
	// Twitch-compatible renditions are capped at 60 fps. OBS will select the
	// appropriate frame-rate divisor when the source canvas runs faster.
	if uint64(fpsNum) > uint64(fpsDen)*60 {
		fpsNum, fpsDen = 60, 1
	}

	response, err := h.buildResponse(c, input, width, height, fpsNum, fpsDen)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, response)
}

func (h *EnhancedRTMPHandler) errorResponse(schemaVersion, message string) enhancedRTMPResponse {
	response := enhancedRTMPResponse{}
	response.Meta.Service = "IVS"
	response.Meta.SchemaVersion = schemaVersion
	response.Status = &struct {
		Result string `json:"result"`
		HTMLEnUS string `json:"html_en_us,omitempty"`
	}{Result: "error", HTMLEnUS: message}
	response.IngestEndpoints = []struct {
		Protocol string `json:"protocol"`
		URLTemplate string `json:"url_template"`
	}{}
	response.EncoderConfigurations = []struct {
		Type string `json:"type"`
		Width uint32 `json:"width"`
		Height uint32 `json:"height"`
		Framerate *struct {
			Numerator uint32 `json:"numerator"`
			Denominator uint32 `json:"denominator"`
		} `json:"framerate,omitempty"`
		Settings map[string]interface{} `json:"settings"`
		CanvasIndex uint32 `json:"canvas_index"`
	}{}
	response.AudioConfigurations.Live = []struct {
		Codec string `json:"codec"`
		TrackID uint32 `json:"track_id"`
		Channels uint32 `json:"channels"`
		Settings map[string]interface{} `json:"settings"`
	}{}
	return response
}

func (h *EnhancedRTMPHandler) buildResponse(c echo.Context, input enhancedRTMPRequest, width, height, fpsNum, fpsDen uint32) (enhancedRTMPResponse, error) {
	response := enhancedRTMPResponse{}
	response.Meta.Service = "IVS"
	response.Meta.SchemaVersion = enhancedRTMPSchemaVersion
	if input.SchemaVersion != "" {
		response.Meta.SchemaVersion = input.SchemaVersion
	}
	configID, err := enhancedRTMPConfigID()
	if err != nil {
		return response, fmt.Errorf("generate configuration ID: %w", err)
	}
	response.Meta.ConfigID = configID

	host, err := requestHost(c.Request())
	if err != nil {
		return response, err
	}
	app := strings.Trim(h.config.App, "/")
	path := "/"
	if app != "" {
		path += app + "/"
	}
	query := url.Values{}
	if h.config.Token != "" {
		query.Set("token", h.config.Token)
	}
	suffix := ""
	if encoded := query.Encode(); encoded != "" {
		suffix = "?" + encoded
	}

	addEndpoint := func(protocol, port string) {
		address := net.JoinHostPort(host, port)
		response.IngestEndpoints = append(response.IngestEndpoints, struct {
			Protocol string `json:"protocol"`
			URLTemplate string `json:"url_template"`
		}{Protocol: protocol, URLTemplate: strings.ToLower(protocol) + "://" + address + path + "{stream_key}" + suffix})
	}
	if !h.config.Enabled {
		return response, fmt.Errorf("RTMP ingest is disabled")
	}
	rtmpPort := listenPort(h.config.Address, "1935")
	addEndpoint("RTMP", rtmpPort)
	if h.config.TLSEnabled {
		addEndpoint("RTMPS", listenPort(h.config.TLSAddress, "1936"))
	}

	heights := []uint32{1440, 1080, 720, 480, 360}
	maxTracks := uint32(3)
	if input.Preferences.MaximumVideoTracks != nil && *input.Preferences.MaximumVideoTracks > 0 {
		maxTracks = *input.Preferences.MaximumVideoTracks
	}
	if maxTracks > 5 {
		maxTracks = 5
	}
	budgetKbps := 0
	if input.Preferences.MaximumAggregateBitrate != nil && *input.Preferences.MaximumAggregateBitrate > 0 {
		budgetKbps = int(*input.Preferences.MaximumAggregateBitrate / 1000)
		if budgetKbps < 500 {
			return response, fmt.Errorf("maximum aggregate bitrate must be at least 500 kbps")
		}
		if allowedTracks := uint32(budgetKbps / 500); maxTracks > allowedTracks {
			maxTracks = allowedTracks
		}
	}
	aspect := float64(width) / float64(height)
	channels := input.Preferences.AudioChannels
	if channels != 1 && channels != 2 && channels != 3 && channels != 4 && channels != 6 && channels != 8 {
		channels = 2
	}
	bitrates := map[uint32]int{1440: 8000, 1080: 6000, 720: 3500, 480: 1800, 360: 900}
	var totalKbps int
	for _, targetHeight := range heights {
		if targetHeight > height || uint32(len(response.EncoderConfigurations)) >= maxTracks {
			continue
		}
		targetWidth := uint32(float64(targetHeight)*aspect)
		targetWidth = targetWidth / 2 * 2
		if targetWidth > width {
			targetWidth = width / 2 * 2
		}
		if targetWidth < 160 {
			continue
		}
		bitrate := bitrates[targetHeight]
		if bitrate == 0 {
			bitrate = 900
		}
		totalKbps += bitrate
		track := struct {
			Type string `json:"type"`
			Width uint32 `json:"width"`
			Height uint32 `json:"height"`
			Framerate *struct {
				Numerator uint32 `json:"numerator"`
				Denominator uint32 `json:"denominator"`
			} `json:"framerate,omitempty"`
			Settings map[string]interface{} `json:"settings"`
			CanvasIndex uint32 `json:"canvas_index"`
		}{Type: "obs_x264", Width: targetWidth, Height: targetHeight, Settings: map[string]interface{}{
			"rate_control": "CBR", "bitrate": bitrate, "keyint_sec": 2, "preset": "veryfast", "profile": "high", "tune": "zerolatency",
		}, CanvasIndex: 0}
		track.Framerate = &struct {
			Numerator uint32 `json:"numerator"`
			Denominator uint32 `json:"denominator"`
		}{Numerator: fpsNum, Denominator: fpsDen}
		response.EncoderConfigurations = append(response.EncoderConfigurations, track)
	}
	if len(response.EncoderConfigurations) == 0 {
		return response, fmt.Errorf("no compatible video renditions could be generated")
	}
	if budgetKbps > 0 && totalKbps > budgetKbps {
		remaining := budgetKbps
		trackCount := len(response.EncoderConfigurations)
		for i := range response.EncoderConfigurations {
			bitrate := response.EncoderConfigurations[i].Settings["bitrate"].(int)
			scaled := bitrate * budgetKbps / totalKbps
			minimumForRemainingTracks := (trackCount - i - 1) * 500
			maximumForThisTrack := remaining - minimumForRemainingTracks
			if scaled < 500 {
				scaled = 500
			}
			if scaled > maximumForThisTrack {
				scaled = maximumForThisTrack
			}
			response.EncoderConfigurations[i].Settings["bitrate"] = scaled
			remaining -= scaled
		}
	}

	audioConfig := struct {
		Codec string `json:"codec"`
		TrackID uint32 `json:"track_id"`
		Channels uint32 `json:"channels"`
		Settings map[string]interface{} `json:"settings"`
	}{Codec: "aac", TrackID: 0, Channels: channels, Settings: map[string]interface{}{"bitrate": 160}}
	response.AudioConfigurations.Live = append(response.AudioConfigurations.Live, audioConfig)
	if input.Preferences.VODTrackAudio {
		response.AudioConfigurations.VOD = append(response.AudioConfigurations.VOD, audioConfig)
	}
	response.Status = &struct {
		Result string `json:"result"`
		HTMLEnUS string `json:"html_en_us,omitempty"`
	}{Result: "success"}
	return response, nil
}

func containsCodec(codecs []string, wanted string) bool {
	for _, codec := range codecs {
		if strings.EqualFold(codec, wanted) {
			return true
		}
	}
	return false
}

func requestHost(request *http.Request) (string, error) {
	host := request.Host
	if host == "" && request.URL != nil {
		host = request.URL.Host
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return "", fmt.Errorf("unable to determine public RTMP host from the API request")
	}
	parsed, err := url.Parse("rtmp://" + net.JoinHostPort(host, "1935"))
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid public RTMP host")
	}
	return host, nil
}

func listenPort(address, fallback string) string {
	if _, port, err := net.SplitHostPort(address); err == nil && port != "" {
		return port
	}
	if strings.HasPrefix(address, ":") && len(address) > 1 {
		return strings.TrimPrefix(address, ":")
	}
	return fallback
}

func enhancedRTMPConfigID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

