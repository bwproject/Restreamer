# ProjectBW Enhanced RTMP for OBS Studio

Native OBS Studio extension that makes Enhanced RTMP (E-RTMP) multitrack broadcasting available with arbitrary custom RTMP/RTMPS ingest endpoints, not only Twitch.

> **Status: early development / scaffold.** The current repository contains the project scope and a loadable-module entry point. It does not yet enable Enhanced Broadcasting in OBS.

## Goal

Allow a streamer to configure:

- Service: **ProjectBW Enhanced RTMP**
- Server URL: any compatible `rtmp://` or `rtmps://` ingest URL
- Stream key: supplied by the ingest provider
- Enhanced Broadcasting: enabled independently of Twitch
- Video tracks: 2–5, subject to encoder/GPU capacity and server policy
- Aggregate bitrate cap and per-track encoder settings
- Optional audio tracks / track mapping when supported by the ingest server

The URL scheme remains `rtmp://` or `rtmps://`. Enhanced RTMP is negotiated over RTMP; `ertmp://` is not a separate URL scheme.

## Architecture

1. **OBS integration**
   - Provide a dedicated ProjectBW service/settings UI for custom ingest URL and stream key.
   - Expose Enhanced RTMP controls without requiring the Twitch service or Twitch login.
   - Reuse OBS native encoder implementations (NVENC, AMF, QSV, x264) wherever possible.
   - Preserve normal single-track RTMP streaming as a fallback.

2. **Enhanced RTMP output**
   - Negotiate enhanced capabilities and multitrack modes with the destination.
   - Mux multiple video tracks into Enhanced FLV / E-RTMP.
   - Keep timestamps, keyframe cadence, codec configuration and track IDs consistent.
   - Report unsupported codecs or server capability mismatches before starting.

3. **Ingest server contract**
   - A destination may expose an optional configuration endpoint returning track/codec/bitrate recommendations.
   - Without an endpoint, the user can choose track count, resolutions, FPS and bitrate manually.
   - Restreamer must accept and preserve incoming tracks before forwarding them or creating downstream outputs.

## Compatibility plan

- Windows 10/11 x64 first; Linux and macOS after the first stable release.
- OBS Studio 30.2+ is the initial protocol baseline; current OBS releases are preferred.
- Initial codecs: H.264 video + AAC audio. Additional codecs are capability-negotiated.
- A custom ingest server must explicitly support Enhanced RTMP multitrack publishing. A normal RTMP server will not become multitrack-capable automatically.

## Development milestones

- [x] Create dedicated public ProjectBW repository and define the integration contract.
- [x] Add initial CMake target and OBS module entry point.
- [ ] Buildable plugin module and CI packages for Windows/Linux/macOS.
- [ ] Custom service settings: URL, key, optional configuration endpoint.
- [ ] Capability exchange and E-RTMP handshake tests.
- [ ] Multitrack FLV muxing and per-track encoder mapping.
- [ ] OBS end-to-end test against a local enhanced-RTMP test server.
- [ ] Restreamer ingest test: verify all tracks survive ingest and are visible to FFmpeg.
- [ ] Installer/release artifacts and user documentation.

## Build

The plugin uses the OBS CMake package exported by an OBS development environment:

```powershell
cmake -S . -B build -DCMAKE_PREFIX_PATH="C:/Program Files/obs-studio"
cmake --build build --config Release
```

Exact package paths depend on the OBS SDK/development installation used by the build runner.

## Security

- Stream keys are secrets. Never include them in logs, crash reports, diagnostics or configuration URLs.
- Configuration requests must use HTTPS and must not transmit stream keys unless the provider's documented protocol explicitly requires it.
- Validate destination URLs and reject unsupported schemes.
- Do not silently downgrade an explicitly requested multitrack stream; explain the reason and require the user to switch to single-track mode.

## Related projects

- [ProjectBW Restreamer](https://github.com/bwproject/Restreamer)
- [ProjectBW Core](https://github.com/bwproject/core)
- [OBS Studio](https://github.com/obsproject/obs-studio)
