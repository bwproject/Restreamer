# Multitrack ingest and destination fan-out

This document describes the ProjectBW Core workstream for OBS multitrack ingest, Twitch Enhanced Broadcasting, and Custom RTMP E-RTMP destinations.

## Confirmed protocol implementation in ProjectBW joy4

The fork `bwproject/joy4` already contains E-RTMP v2 multitrack support. Relevant implementation points:

- `format/rtmp/rtmp.go`: RTMP connect capability exchange (`capsEx`, `fourCcList`, codec info maps), peer capability detection, `Conn.SetMultitrack`, multitrack-aware `WriteHeader` and packet forwarding.
- `format/flv/flvio/flvio.go`: ExVideoTagHeader / ExAudioTagHeader, FourCC, OneTrack and ManyTracks parsing, track IDs, ModEx, and multichannel audio config.
- `format/flv/flv.go`: track registry metadata (`videoTrackIdInfoMap`, `audioTrackIdInfoMap`), `TrackIDs`, `SelectTracks`, codec configuration tags, and per-track keyframe handling.
- FLV muxer supports explicit `SetMultitrack(bool)`; RTMP connections negotiate support and can override it before `WriteHeader`.

The fork's commit history records interoperability testing with FFmpeg 9.0.1, and an OBS 31.0.1 custom-server test using multiple video renditions/codecs and audio tracks. The test notes also document an important compatibility rule: clients that do not announce the multitrack capability must receive only the default video and audio tracks.

Core previously pinned joy4 to `v0.0.0-20240603190808-b1407345907e`. The main branch now replaces that dependency with the ProjectBW fork at commit `208fe672abedd606bb050b658e18db89a936fb7f`. This is a protocol-library integration step, not yet proof that the full Core pipeline or Twitch destination is production-ready.

## Twitch configuration negotiation package

The `twitch` package now contains the request/response model for Twitch's Go Live API, a bounded HTTPS client for `GetClientConfiguration`, response validation, and RTMPS-first ingest endpoint selection. The request model includes client codecs, host CPU/memory/system capabilities, source canvases, and optional aggregate-bitrate/video-track limits. The stream key is sent only in the HTTPS request and is not included in package errors.

Unit tests cover the request payload, successful configuration parsing, RTMPS selection, invalid track limits, and incomplete responses.

This is the first integration layer only. It does not yet create the multi-encoder FFmpeg output, expose runtime negotiation status through the Core API, or connect the Restreamer UI. Do not enable the feature in production until those layers and a real Twitch interoperability test are complete.

## Existing Core behavior and remaining gap

The current `rtmp/rtmp.go` server uses `conn.Streams()`, a packet queue per publishing channel, and `avutil.CopyPackets`. With the updated joy4 dependency, the parser can expose multiple tracks as separate streams and the RTMP server can negotiate multitrack per peer. Core's channel currently records only `hasAudio` / `hasVideo`; it does not yet expose a first-class rendition/track model or destination capability state.

The general Restreamer process pipeline builds FFmpeg commands from `ConfigIO` input/output options. It does not currently implement Twitch's Enhanced Broadcasting negotiation or a destination-aware multitrack output session. Merely upgrading joy4 does not solve that part.

## Required architecture

1. **Ingest session:** one OBS publishing session, authenticated as today.
2. **Track registry:** stable track IDs, media kind, codec, codec configuration, dimensions, frame rate, bitrate, timestamps, and keyframe state.
3. **Synchronization:** preserve source timestamps and align renditions; reject malformed/duplicate track IDs and report discontinuities.
4. **Destination capability profile:** explicit protocol variant, codecs, track limits, framing, metadata, auth and reconnect semantics. A TCP/RTMP handshake is not capability discovery.
5. **Twitch destination:** Twitch-specific negotiation determines the authoritative track set and encoder settings. Never hardcode 1440p/1080p/720p as guaranteed renditions.
6. **Custom destination:** `classic` emits one H.264 + AAC program; `auto` uses E-RTMP only with an explicitly configured verified profile; `enhanced` requires it and must fail closed if unsupported.
7. **Isolation:** each destination owns its output pipeline, reconnect state, metrics and fallback. One receiver failure must not stop other outputs.
8. **Resource control:** validate aggregate CPU/GPU encoder load, bitrate, memory and track count before starting jobs.

## Implementation gates

- Add Core tests proving one OBS multitrack ingest preserves all stream metadata and packet timestamps through the channel queue.
- Verify that RTMP subscribers advertising multitrack receive all tracks, while legacy subscribers receive only the default video/audio tracks.
- Keep HTTP-FLV and ordinary FLV playback in classic single-video/single-audio mode unless the consumer explicitly supports multitrack.
- Add Core API schema for per-destination policy, profile and negotiated runtime status.
- Implement Twitch-specific negotiation as a separate destination adapter; do not model it as three independent RTMP pushes.
- Add integration tests for one OBS ingest feeding Twitch plus a Classic RTMP receiver and an explicitly configured E-RTMP test receiver.
- Do not advertise production E-RTMP until Twitch and receiver interoperability tests pass.

## Safety defaults

Missing destination policy means `classic`. Auto mode falls back only to a compatible single H.264 + AAC output. Explicit Enhanced mode never silently downgrades.
