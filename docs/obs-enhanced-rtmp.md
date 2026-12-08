# OBS Enhanced RTMP ingest

ProjectBW Core exposes an OBS Multitrack Video configuration endpoint and accepts E-RTMP v2 multitrack FLV on its RTMP ingest server.

## OBS service configuration API

Endpoint:

`POST /api/v1/rtmp/enhanced/config`

The request and response follow the OBS Studio GetClientConfiguration / IVS wire model, schema version `2025-01-25`.

The endpoint:

- requires an OBS stream key in `authentication`;
- requires H.264 in `client.supported_codecs`;
- reads the first canvas, frame rate, audio channel count, maximum video track count, and aggregate bitrate preference;
- returns up to five H.264 video renditions using OBS's built-in `obs_x264` encoder and one AAC live audio track plus an optional AAC VOD track when OBS requests it;
- caps renditions to the source canvas and the supplied track/aggregate bitrate limits;
- returns RTMP and, when configured, RTMPS ingest URLs using the API request hostname and the Core RTMP listener ports.

The first profile deliberately uses `obs_x264` because OBS sends supported codec names and GPU inventory, but not a definitive list of usable encoder IDs. Guessing a hardware encoder can make OBS reject an otherwise valid configuration with an encoder-not-available error. Hardware encoder selection is not enabled yet.

### RTMP token protection

When `rtmp.token` is configured, the configuration endpoint requires the same value as a `token` query parameter:

`https://restreamer.example.com/api/v1/rtmp/enhanced/config?token=YOUR_RTMP_TOKEN`

The token is also included in the returned ingest URL so the RTMP server can validate the incoming publish. Use HTTPS for the configuration request and do not share OBS logs or service settings containing the token. Core HTTP request logging redacts token-like query parameters. Reverse-proxy access logs may still record the full request target; configure them to omit the query string for this endpoint.

When `rtmp.token` is empty, the endpoint does not require an API token. In that case, restrict public access to the API and RTMP ports with the reverse proxy/firewall as appropriate.

The HTTP hostname is reused as the RTMP hostname. The API hostname must therefore resolve to the same public host that exposes the configured RTMP/RTMPS listener. The RTMP app path and ports come from Core configuration.

## Ingest and packet preservation

The Core RTMP server uses the ProjectBW Joy4 fork, which implements E-RTMP v2 capabilities negotiation, multitrack FLV parsing, track IDs, and packet splitting. `conn.Streams()` exposes the discovered tracks; the existing packet queue and `avutil.CopyPackets` path retain the separate stream indexes.

Legacy RTMP playback remains single-program by default. A downstream RTMP reader can explicitly request all available tracks by adding `multitrack=1` to its playback URL, for example:

`rtmp://restreamer.example.com:1935/live/channel?multitrack=1`

This opt-in avoids sending multiple video tracks to older RTMP/FFmpeg consumers that only expect one video and one audio stream.

## Current limitations

- The API currently returns a conservative software H.264/AAC profile; it does not select NVENC, AMF, QSV, AV1, or HEVC encoders.
- Incoming tracks are retained in the RTMP channel queue, but the UI does not yet expose per-track labels, health, or rendition selection.
- Downstream readers must opt in with `multitrack=1` to receive all tracks from the RTMP playback server.
- Automated tests cover the configuration response, request limits, token handling, and opt-in playback selection. A real OBS-to-Restreamer end-to-end test is still required before production support can be claimed.

## Twitch Enhanced Broadcasting egress

Twitch Enhanced Broadcasting is a separate, opt-in outgoing feature. Core negotiates a fresh Twitch configuration on each start and builds a single FFmpeg FLV output containing the negotiated H.264 renditions and shared AAC audio. It requires FFmpeg 8.0 or newer. The current adapter uses software `libx264`; unsupported codecs or encoder configurations fail explicitly rather than silently being mapped to the wrong encoder.

See [multitrack-broadcasting.md](multitrack-broadcasting.md) for the Twitch egress details.
