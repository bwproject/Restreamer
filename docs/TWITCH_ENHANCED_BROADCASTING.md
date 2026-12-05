# Twitch Enhanced Broadcasting — implementation plan

Status: engineering specification; implementation is not yet present.

Target repository: `bwproject/Restreamer`
Feature branch: `feature/twitch-enhanced-broadcasting`

## Product decision

Enhanced Broadcasting is an optional mode configured independently for every output/destination.

- Each destination stores its own mode: `standard`, `enhanced`, or (where useful) `auto`.
- Twitch can use Enhanced Broadcasting; other destinations keep their existing output mode unless they independently implement a compatible multitrack protocol.
- Automatic fallback to the ordinary single-track Twitch output is enabled by default.
- A failure for one destination must not stop or reconfigure other destinations.
- Existing Restreamer output configurations must continue to work unchanged.

## Repository boundary discovered

This repository is the Docker bundle/build wrapper, not the complete Restreamer application source:

- `Dockerfile` copies the UI from the `datarhei/restreamer-ui` image.
- `Dockerfile` copies the core from the `datarhei/base` image.
- `.github/workflows/build_bundle.yaml` checks out the upstream UI and core repositories to resolve versions, then builds a bundle from published base images.
- The current tree contains no UI application source, core output implementation, Twitch protocol implementation, or test suites for those components.

Consequently, a functional implementation cannot be made safely in this bundle repository alone. The UI and core must be forked and changed in their respective source repositories; this repository must then pin and build those forked components. Do not claim that adding a README option or a Docker environment variable implements the feature.

## Existing Source UI and requested rendition set

The existing Source section (RTMP/SRT input selection and input controls) is retained. The feature extends the **Encoding** section of the Twitch destination; it must not replace or duplicate the current source configuration.

The requested preferred rendition set is:

- **2K / 1440p** — Twitch 2K tier; use HEVC only when the negotiated Twitch configuration explicitly requests/supports it.
- **1080p** — Full HD rendition.
- **720p** — HD rendition.

These are requested/preferred renditions, not hardcoded guarantees. Twitch automatic stream configuration is authoritative: it may return a different number of tracks, resolutions, frame rates, codecs, and bitrates according to account eligibility, GPU/encoder capabilities, host resources, and available upload bandwidth. The UI must display the actual negotiated track set before/when broadcasting. Twitch currently limits 2K streaming to Affiliates and Partners; Enhanced Broadcasting itself is available to all streamers. If the account is not eligible for 2K, do not attempt to force 1440p: continue with the compatible negotiated 1080p/720p-or-lower tracks and report why 2K was omitted.

**Important distinction:** 2K is 2560×1440 (1440p), not 2048×1080. The output profiles should be labeled 1440p / 1080p / 720p.

## Intended user experience

Add an output-level setting to the Twitch destination:

- **Output mode:** Standard / Enhanced Broadcasting / Auto.
- **Fallback to standard output:** enabled by default.
- **Maximum video tracks:** Auto or an explicit upper limit supported by the Twitch negotiation response.
- **Maximum aggregate bitrate:** Auto or a user-specified ceiling.
- **Maximum output resolution and frame rate:** user-configurable ceilings.
- **Status:** Negotiating, Enhanced active, Standard fallback, Failed.
- Show the reason when Enhanced mode is unavailable or falls back.

The UI must make it clear that track count, rendition resolutions, frame rates, codecs, and bitrates are negotiated values. Show the requested 1440p/1080p/720p set separately from the actual Twitch-approved track set; never promise fixed renditions.

## Processing architecture

1. Keep one ingest from the broadcaster and fan out internally to independent destination pipelines.
2. Do not change the ingest stream or other destination pipelines when Twitch mode changes.
3. For Twitch Enhanced mode, negotiate the current Twitch multitrack configuration using the currently supported Twitch broadcaster integration contract.
4. Build the rendition set from the negotiated response and local resource limits.
5. Produce aligned renditions with synchronized timestamps/keyframes and package them using the exact Enhanced RTMP framing required by Twitch.
6. Send the negotiated Twitch authentication/stream parameters and configuration identifier exactly as required by the current Twitch contract.
7. Monitor every rendition and the Twitch connection independently.
8. Keep the existing single-track Twitch output as a separate, tested implementation and fallback.

### Important protocol gate

The public Twitch help page describes Enhanced Broadcasting at a product level, but does not publish the complete wire-level broadcaster integration contract. The Amazon IVS multitrack integration guide is not a Twitch specification and must not be copied as if it were one.

Before implementing the Twitch adapter, verify the current Twitch protocol/API contract against authoritative Twitch documentation and a compatible public broadcaster implementation (for example, the current OBS Studio source and its tests). Record the exact API endpoint, authentication requirements, request schema, response schema, Enhanced RTMP packet format, supported codecs, limits, and error semantics in a dedicated protocol note. If any part cannot be verified, keep the adapter behind a feature flag and do not send experimental multitrack packets to production Twitch ingest.

## Fallback state machine

- `DISABLED`: standard mode selected.
- `NEGOTIATING`: request Twitch configuration and validate local capabilities.
- `PREPARING`: allocate encoders/scalers and validate aggregate bitrate/resource ceilings.
- `ENHANCED_CONNECTING`: connect using the negotiated endpoint and Enhanced RTMP parameters.
- `ENHANCED_ACTIVE`: all required renditions are healthy.
- `FALLBACK`: tear down the incomplete Enhanced session cleanly, then start the standard Twitch output.
- `STANDARD_ACTIVE`: standard output is active after fallback.
- `FAILED`: both Enhanced and standard startup failed; report actionable error.

Fallback rules:

- Negotiation rejection, unsupported hardware/codec, resource allocation failure, or Enhanced connection rejection before going live may trigger standard fallback.
- A mid-stream rendition failure must first follow Twitch's documented recovery semantics. If the Enhanced session cannot be recovered, perform a controlled disconnect and reconnect using standard output; avoid duplicate concurrent broadcasts.
- Never silently downgrade when fallback is disabled.
- Never restart or downgrade unrelated destinations.
- Emit structured logs and metrics for negotiation, fallback reason, per-rendition health, bitrate, and reconnects. Never log OAuth tokens or stream keys.

## Resource and deployment requirements

- Detect the actual encoder capabilities available to the Restreamer host/container, not the OBS workstation.
- Support software encoding and hardware backends only when the relevant FFmpeg build, driver, runtime, and device access are present.
- Bound encoder count, aggregate bitrate, memory, and GPU utilization.
- Keep CPU-only deployments functional in Standard mode.
- Document NVIDIA/VAAPI device passthrough and required container runtime configuration for Enhanced mode.
- Do not require privileged container mode unless an independently justified device-access requirement exists.

## Security

- Use Twitch OAuth with the minimum required scopes, following Twitch's current developer requirements.
- Store refresh/access tokens using the application's existing secret-storage conventions; never expose tokens in the browser or logs.
- Keep the stream key and negotiated authentication values server-side.
- Support revocation, reauthorization, token expiry, and account disconnection.
- Validate callback state and protect OAuth flows against CSRF.

## Required source-repository work

### UI fork (`datarhei/restreamer-ui`)

- Add per-output mode and fallback controls.
- Add constraints and validation for tracks, bitrate, resolution, and frame rate.
- Add per-output negotiation/active/fallback/error status.
- Extend API types, forms, persistence, localization, and UI tests.

### Core fork (`datarhei/core`)

- Add a destination capability interface so multitrack behavior is Twitch-specific and does not leak into generic RTMP outputs.
- Add Twitch OAuth/account lifecycle and secure credential storage.
- Add configuration negotiation and a Twitch Enhanced RTMP output adapter after protocol verification.
- Add synchronized multi-rendition encoding/muxing and per-rendition health monitoring.
- Add isolated fallback and recovery state machine.
- Add metrics, structured logs, integration tests, and regression tests for existing outputs.

### This bundle repository

- Pin the UI and core fork commits or immutable release tags; do not build from floating `latest` tags.
- Add required FFmpeg/encoder build variants only after confirming the core implementation's actual dependencies.
- Add CI jobs that build the selected variants and run bundle smoke tests.
- Update Docker deployment documentation for GPU access and the Enhanced mode prerequisites.
- Keep the upstream English README and licensing notices accurate.

## Acceptance criteria

1. Enhanced mode can be enabled for Twitch without enabling it for any other destination.
2. Standard outputs remain byte-for-byte behaviorally unchanged when Enhanced mode is off.
3. Twitch negotiation is performed on every new Enhanced session; stale configurations are not reused.
4. Renditions match the negotiated Twitch configuration and maintain aligned timestamps/keyframes.
5. A rejected/unsupported Enhanced startup falls back to standard Twitch output when fallback is enabled.
6. Disabling fallback produces a clear error and does not silently start standard mode.
7. A Twitch failure never interrupts other destinations.
8. Credentials and stream keys never appear in UI responses, logs, or metrics.
9. CPU-only Standard deployments continue to work.
10. Automated tests cover negotiation success/rejection, unsupported hardware, resource exhaustion, connection failure, mid-stream failure, fallback, token expiry, and multi-destination isolation.

## References

- Twitch Enhanced Broadcasting overview: https://help.twitch.tv/s/article/multiple-encodes
- Twitch video broadcast / ingest overview: https://dev.twitch.tv/docs/video-broadcast
- Twitch ingest endpoints: https://dev.twitch.tv/docs/video-broadcast/reference/ingest
- OBS Studio 30.2 multitrack release notes: https://obsproject.com/blog/obs-studio-30-2-release-notes
- OBS Studio source: https://github.com/obsproject/obs-studio
