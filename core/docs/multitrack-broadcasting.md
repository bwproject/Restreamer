# Twitch Enhanced Broadcasting

## Current implementation

Restreamer now has an opt-in Twitch Enhanced Broadcasting path. It is a single Twitch RTMP/RTMPS destination with multiple synchronized video encodes and one shared audio stream; it does not create multiple independent RTMP publications.

### UI and configuration

The Twitch publication form exposes:

- **Enable Twitch Enhanced Broadcasting**.
- **Maximum video tracks** (an upper limit; Twitch chooses the actual rendition ladder).
- **Maximum aggregate bitrate** in Mbps; zero leaves the limit to Twitch.

The UI stores these values in the output's `twitch_enhanced` configuration. Existing Twitch publications remain classic single-track RTMP unless the option is explicitly enabled.

### Start-time negotiation and output

When an enhanced publication starts, Core:

1. Checks that the bundled FFmpeg is version 8.0 or newer.
2. Builds a conservative H.264 request using the Restreamer host's CPU and available memory. Container memory limits are read from cgroups when available; no unverified GPU is advertised.
3. Sends the stream key to Twitch's `GetClientConfiguration` endpoint over HTTPS.
4. Selects the negotiated RTMPS endpoint when available and uses Twitch's per-session authentication token and `clientConfigId`.
5. Reads the existing video and audio map options, splits the video input into the number of renditions Twitch returned, scales and encodes each rendition, and maps the audio once.
6. Starts one FFmpeg FLV output to Twitch.

The session URL is redacted from the process-state command returned by Core. Enhanced mode fails closed when negotiation, stream mapping, or encoder validation fails; it does not silently start a normal single-track stream.

### Current limitations

- The first encoder adapter supports Twitch configurations that can be handled by software H.264 `libx264`. AV1, HEVC and GPU-specific encoder configurations are rejected rather than incorrectly mapped to x264.
- The current request advertises CPU H.264 only. GPU discovery and NVENC/AMF/QSV encoder mapping are not yet implemented.
- One video input, one audio input, one Twitch destination and one live audio track are supported.
- Existing custom video filter graphs and multiple canvases are not yet translated into each negotiated rendition.
- Negotiated rendition details are not yet exposed as a dedicated status panel in the UI.
- Automated tests validate negotiation, output argument construction and configuration handling. A real Twitch account/stream interoperability test is still required before describing this as production-verified.

## Protocol background

The ProjectBW fork `bwproject/joy4` contains E-RTMP v2 multitrack support in its RTMP/FLV implementation, including track IDs and multitrack packet handling. The current Twitch egress path uses FFmpeg's enhanced FLV muxer; Joy4's server-side multitrack support is a separate capability.

Twitch's configuration is authoritative and can vary between stream starts. Do not promise fixed 1440p, 1080p or 720p renditions. Maximum track count and aggregate bitrate are upper limits, not fixed targets.

## Safety and compatibility

- Classic Twitch output remains the default.
- Enhanced mode requires explicit opt-in.
- No separate RTMP destination is created for each rendition.
- Twitch stream keys are sent only to Twitch over HTTPS for negotiation.
- A failed enhanced negotiation returns a start error instead of silently downgrading.
