package twitch

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// FFmpegOutput contains the single FLV/RTMP output generated for a Twitch
// Enhanced Broadcasting session. All video renditions share one audio stream.
type FFmpegOutput struct {
	Address string
	Options []string
}

type encoderSettings struct {
	Bitrate  int    `json:"bitrate"`
	Profile  string `json:"profile"`
	KeyintSec int   `json:"keyint_sec"`
	Preset   string `json:"preset"`
}

type audioSettings struct {
	Bitrate int `json:"bitrate"`
}

func normalizeX264Preset(preset string) string {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "ultrafast", "superfast", "veryfast", "faster", "fast", "medium", "slow", "slower", "veryslow", "placebo":
		return strings.ToLower(strings.TrimSpace(preset))
	case "p1":
		return "ultrafast"
	case "p2":
		return "superfast"
	case "p3":
		return "veryfast"
	case "p4":
		return "faster"
	case "p5":
		return "fast"
	case "p6":
		return "medium"
	case "p7":
		return "slow"
	default:
		return "veryfast"
	}
}

var ffmpegStreamMap = regexp.MustCompile(`^([0-9]+):([0-9]+)$`)

// BuildFFmpegOutput creates FFmpeg arguments for Twitch's negotiated H.264
// ladder. inputVideoMap and inputAudioMap are FFmpeg map specifiers such as
// "0:0" and "0:1", referring to the already-resolved Restreamer input list.
func (c *Configuration) BuildFFmpegOutput(endpoint IngestEndpoint, streamKey, inputVideoMap, inputAudioMap string) (FFmpegOutput, error) {
	var out FFmpegOutput
	address, err := c.BuildIngestURL(endpoint, streamKey)
	if err != nil { return out, err }
	if !ffmpegStreamMap.MatchString(inputVideoMap) {
		return out, fmt.Errorf("twitch: invalid input video map %q", inputVideoMap)
	}
	if !ffmpegStreamMap.MatchString(inputAudioMap) {
		return out, fmt.Errorf("twitch: invalid input audio map %q", inputAudioMap)
	}
	if err := c.Validate(); err != nil { return out, err }

	for _, encoder := range c.EncoderConfigurations {
		if !strings.Contains(strings.ToLower(encoder.Type), "h264") && !strings.Contains(strings.ToLower(encoder.Type), "x264") {
			return out, fmt.Errorf("twitch: unsupported negotiated video encoder type %q (H.264 only is enabled)", encoder.Type)
		}
	}

	n := len(c.EncoderConfigurations)
	labels := make([]string, n)
	filterParts := make([]string, 0, n+1)
	var split strings.Builder
	split.WriteString("[")
	split.WriteString(inputVideoMap)
	split.WriteString("]split=")
	split.WriteString(strconv.Itoa(n))
	for i := 0; i < n; i++ {
		labels[i] = fmt.Sprintf("[teb_in_%d]", i)
		split.WriteString(labels[i])
	}
	filterParts = append(filterParts, split.String())

	options := []string{"-filter_complex"}
	for i, encoder := range c.EncoderConfigurations {
		fpsNum, fpsDen := uint32(60), uint32(1)
		if encoder.Framerate != nil {
			fpsNum, fpsDen = encoder.Framerate.Numerator, encoder.Framerate.Denominator
		}
		if fpsNum == 0 { fpsNum = 60 }
		if fpsDen == 0 { fpsDen = 1 }
		fps := float64(fpsNum) / float64(fpsDen)
		if fps <= 0 || fps > 240 { return out, fmt.Errorf("twitch: invalid framerate for video track %d", i) }

		filterParts = append(filterParts, fmt.Sprintf("%s fps=%.3f,scale=%d:%d:flags=lanczos[teb_v_%d]", labels[i], fps, encoder.Width, encoder.Height, i))
	}
	options = append(options, strings.Join(filterParts, ";"))

	for i, encoder := range c.EncoderConfigurations {
		settings := encoderSettings{Bitrate: 2500, Profile: "high", KeyintSec: 2, Preset: "veryfast"}
		if len(encoder.Settings) != 0 {
			if err := json.Unmarshal(encoder.Settings, &settings); err != nil {
				return out, fmt.Errorf("twitch: decode video settings for track %d: %w", i, err)
			}
		}
		if settings.Bitrate < 100 || settings.Bitrate > 50000 {
			return out, fmt.Errorf("twitch: invalid bitrate for video track %d", i)
		}
		if settings.KeyintSec < 1 || settings.KeyintSec > 10 { settings.KeyintSec = 2 }
		if settings.Profile == "" { settings.Profile = "high" }
		settings.Preset = normalizeX264Preset(settings.Preset)
		fpsNum, fpsDen := uint32(60), uint32(1)
		if encoder.Framerate != nil {
			fpsNum, fpsDen = encoder.Framerate.Numerator, encoder.Framerate.Denominator
		}
		if fpsNum == 0 { fpsNum = 60 }
		if fpsDen == 0 { fpsDen = 1 }
		keyint := int(float64(fpsNum) / float64(fpsDen) * float64(settings.KeyintSec))
		if keyint < 1 { keyint = 1 }

		options = append(options,
			"-map", fmt.Sprintf("[teb_v_%d]", i),
			fmt.Sprintf("-c:v:%d", i), "libx264",
			fmt.Sprintf("-b:v:%d", i), strconv.Itoa(settings.Bitrate)+"k",
			fmt.Sprintf("-maxrate:v:%d", i), strconv.Itoa(settings.Bitrate)+"k",
			fmt.Sprintf("-bufsize:v:%d", i), strconv.Itoa(settings.Bitrate*2)+"k",
			fmt.Sprintf("-g:v:%d", i), strconv.Itoa(keyint),
			fmt.Sprintf("-keyint_min:v:%d", i), strconv.Itoa(keyint),
			fmt.Sprintf("-profile:v:%d", i), settings.Profile,
			fmt.Sprintf("-preset:v:%d", i), settings.Preset,
			fmt.Sprintf("-tune:v:%d", i), "zerolatency",
			fmt.Sprintf("-x264-params:v:%d", i), "scenecut=0:bframes=0:nal-hrd=cbr:filler=1",
		)
	}

	audio := c.AudioConfigurations.Live[0]
	if !strings.EqualFold(audio.Codec, "aac") {
		return out, fmt.Errorf("twitch: unsupported live audio codec %q (AAC is required)", audio.Codec)
	}
	if audio.Channels != 1 && audio.Channels != 2 {
		return out, fmt.Errorf("twitch: unsupported live audio channel count %d (mono or stereo is required)", audio.Channels)
	}
	audioConfig := audioSettings{Bitrate: 160}
	if len(audio.Settings) != 0 {
		if err := json.Unmarshal(audio.Settings, &audioConfig); err != nil {
			return out, fmt.Errorf("twitch: decode live audio settings: %w", err)
		}
	}
	if audioConfig.Bitrate < 32 || audioConfig.Bitrate > 512 { audioConfig.Bitrate = 160 }
	channels := audio.Channels

	options = append(options,
		"-map", inputAudioMap,
		"-c:a", "aac",
		"-ar", "48000",
		"-b:a", strconv.Itoa(audioConfig.Bitrate)+"k",
		"-ac", strconv.Itoa(int(channels)),
		"-rtmp_enhanced_codecs", "avc1,hvc1,av01,vp09",
		"-f", "flv",
	)
	if address == "" { return out, errors.New("twitch: generated ingest URL is empty") }
	return FFmpegOutput{Address: address, Options: options}, nil
}
