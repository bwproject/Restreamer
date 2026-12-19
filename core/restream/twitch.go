package restream

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/datarhei/core/v16/ffmpeg"
	"github.com/datarhei/core/v16/log"
	"github.com/datarhei/core/v16/twitch"
	"github.com/Masterminds/semver/v3"
)

var twitchMapOption = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

func (r *restream) prepareTwitchEnhanced(t *task) error {
	if t == nil || t.process == nil || t.process.Config == nil {
		return fmt.Errorf("twitch enhanced: process configuration is missing")
	}

	config := t.process.Config.Clone()
	outputIndex := -1
	for i := range config.Output {
		if config.Output[i].TwitchEnhanced != nil && config.Output[i].TwitchEnhanced.Enabled {
			if outputIndex >= 0 {
				return fmt.Errorf("twitch enhanced: only one enhanced Twitch output is supported per process")
			}
			outputIndex = i
		}
	}
	if outputIndex < 0 {
		return nil
	}
	if len(config.Output) != 1 {
		return fmt.Errorf("twitch enhanced: a single Twitch output is required; remove additional destinations")
	}

	version, err := semver.NewVersion(r.ffmpeg.Skills().FFmpeg.Version)
	if err != nil || version.Major() < 8 {
		return fmt.Errorf("twitch enhanced: FFmpeg 8.0 or newer is required (detected %q)", r.ffmpeg.Skills().FFmpeg.Version)
	}

	resolvePlaceholders(config, r.replace)
	if err := r.resolveAddresses(r.tasks, config); err != nil {
		return fmt.Errorf("twitch enhanced: resolve inputs: %w", err)
	}
	// The RTMP playback server keeps legacy single-program playback as its
	// default. Enhanced Broadcasting inputs must explicitly request every
	// E-RTMP v2 track, otherwise FFmpeg sees only the first video/audio pair.
	for i := range config.Input {
		address, err := twitchMultitrackInputAddress(config.Input[i].Address)
		if err != nil {
			return fmt.Errorf("twitch enhanced: prepare input %q: %w", config.Input[i].ID, err)
		}
		config.Input[i].Address = address
	}
	if _, err := r.validateConfig(config); err != nil {
		return fmt.Errorf("twitch enhanced: invalid process configuration: %w", err)
	}

	output := &config.Output[outputIndex]
	videoMap, audioMap, err := twitchInputMaps(output.Options)
	if err != nil {
		return err
	}
	streamKey, err := twitchStreamKey(output.Address)
	if err != nil {
		return err
	}

	settings := output.TwitchEnhanced
	requestKey := strings.SplitN(streamKey, "?", 2)[0]
	request := twitch.NewHostRequest(
		requestKey,
		settings.CanvasWidth,
		settings.CanvasHeight,
		settings.FramerateNumerator,
		settings.FramerateDenominator,
		settings.MaximumVideoTracks,
		settings.MaximumAggregateBitrate,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := &twitch.Client{}
	negotiated, err := client.GetClientConfiguration(ctx, request)
	if err != nil {
		return fmt.Errorf("twitch enhanced: configuration negotiation failed: %w", err)
	}
	endpoint, err := negotiated.PreferredIngestEndpoint()
	if err != nil {
		return err
	}
	encoded, err := negotiated.BuildFFmpegOutput(endpoint, streamKey, videoMap, audioMap)
	if err != nil {
		return fmt.Errorf("twitch enhanced: cannot build multitrack output: %w", err)
	}

	output.Address = encoded.Address
	output.Options = encoded.Options

	command := config.CreateCommand()
	parser := r.ffmpeg.NewProcessParser(t.logger, t.id, t.reference)
	ffmpegProcess, err := r.ffmpeg.New(ffmpeg.ProcessConfig{
		Reconnect:      config.Reconnect,
		ReconnectDelay: time.Duration(config.ReconnectDelay) * time.Second,
		StaleTimeout:   time.Duration(config.StaleTimeout) * time.Second,
		LimitCPU:       config.LimitCPU,
		LimitMemory:    config.LimitMemory,
		LimitDuration:  time.Duration(config.LimitWaitFor) * time.Second,
		Command:        command,
		Parser:         parser,
		Logger:         t.logger,
	})
	if err != nil {
		return fmt.Errorf("twitch enhanced: create FFmpeg process: %w", err)
	}

	t.config = config
	t.command = redactTwitchIngestURL(command, encoded.Address)
	t.parser = parser
	t.ffmpeg = ffmpegProcess

	var trackLabels []string
	for _, track := range negotiated.EncoderConfigurations {
		fps := "unknown"
		if track.Framerate != nil && track.Framerate.Denominator != 0 {
			fps = fmt.Sprintf("%.2f", float64(track.Framerate.Numerator)/float64(track.Framerate.Denominator))
		}
		trackLabels = append(trackLabels, fmt.Sprintf("%dx%d@%sfps", track.Width, track.Height, fps))
	}
	t.logger.WithFields(log.Fields{
		"tracks": strings.Join(trackLabels, ", "),
		"config_id": negotiated.Meta.ConfigID,
	}).Info().Log("Twitch Enhanced Broadcasting configuration negotiated")

	r.logger.WithFields(log.Fields{
		"process": t.id,
		"tracks": len(negotiated.EncoderConfigurations),
	}).Info().Log("Twitch Enhanced Broadcasting output prepared")

	return nil
}

func twitchMultitrackInputAddress(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("invalid input URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "rtmp") && !strings.EqualFold(u.Scheme, "rtmps") {
		return address, nil
	}
	query := u.Query()
	query.Set("multitrack", "1")
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func twitchInputMaps(options []string) (string, string, error) {
	var maps []string
	for i := 0; i < len(options); i++ {
		if options[i] != "-map" {
			continue
		}
		if i+1 >= len(options) {
			return "", "", fmt.Errorf("twitch enhanced: incomplete -map option")
		}
		candidate := strings.TrimSpace(options[i+1])
		if !twitchMapOption.MatchString(candidate) {
			continue
		}
		maps = append(maps, candidate)
		i++
	}
	if len(maps) < 2 {
		return "", "", fmt.Errorf("twitch enhanced: a video and an audio input are required")
	}
	return maps[0], maps[1], nil
}

func twitchStreamKey(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("twitch enhanced: invalid Twitch output URL: %w", err)
	}
	if u.Scheme != "rtmp" && u.Scheme != "rtmps" {
		return "", fmt.Errorf("twitch enhanced: output must use RTMP or RTMPS")
	}
	parts := strings.SplitN(strings.TrimPrefix(u.EscapedPath(), "/"), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("twitch enhanced: expected Twitch URL path /app/STREAM_KEY")
	}
	key, err := url.PathUnescape(parts[1])
	if err != nil {
		return "", fmt.Errorf("twitch enhanced: invalid stream key path")
	}
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key, nil
}

func redactTwitchIngestURL(command []string, ingestURL string) []string {
	redacted := make([]string, len(command))
	copy(redacted, command)
	for i, arg := range redacted {
		if arg == ingestURL {
			redacted[i] = "[Twitch Enhanced Broadcasting ingest URL redacted]"
		}
	}
	return redacted
}

