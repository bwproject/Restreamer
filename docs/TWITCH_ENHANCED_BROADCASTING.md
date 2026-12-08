# Restreamer multitrack broadcasting — implementation plan

Status: partially implemented in ProjectBW Core/UI as of 2026-12-08. The specification below remains the target architecture; see the implementation snapshot for what is actually available.

Target repository: `bwproject/Restreamer`
Feature branch: `feature/twitch-enhanced-broadcasting`

## Implementation snapshot (2026-12-08)

The following source-level work is now present:

- **Twitch Enhanced Broadcasting egress:** Core has a Twitch configuration negotiation client and an opt-in FFmpeg multitrack output path. The current adapter is software H.264/AAC only, requires FFmpeg 8.0+, supports one input/audio track and one Twitch destination, and fails explicitly for unsupported negotiated codecs. It still needs a real Twitch account interoperability test.
- **OBS Enhanced RTMP ingest:** Core exposes `POST /api/v1/rtmp/enhanced/config` for OBS's `2025-01-25` GetClientConfiguration schema. It returns a conservative H.264/AAC ladder and RTMP/RTMPS ingest URLs.
- **E-RTMP v2 parsing:** Core uses the ProjectBW Joy4 fork, which parses multitrack FLV and track IDs. The RTMP channel queue retains separate stream indexes. RTMP playback remains single-program by default; readers can request all tracks with `?multitrack=1`.
- **OBS plugin:** `bwproject/obs-enhanced-rtmp` registers a dedicated OBS service and points to the Core configuration endpoint. The API contract is implemented, but a full OBS-to-Restreamer end-to-end test is still outstanding.
- **Twitch UI:** the Enhanced Broadcasting toggle is available again and explains the current software-encoding limitations.

The OBS API uses the HTTP request hostname as the RTMP hostname and the RTMP ports/app path from Core configuration. If `rtmp.token` is configured, the same value must be supplied as `?token=...` on the configuration URL; use HTTPS. HTTP request logs redact token query parameters.

Implementation details and limitations: [Core OBS Enhanced RTMP documentation](https://github.com/bwproject/core/blob/main/docs/obs-enhanced-rtmp.md) and [Core Twitch multitrack documentation](https://github.com/bwproject/core/blob/main/docs/multitrack-broadcasting.md).

## Product decision

Enhanced Broadcasting is an optional mode configured independently for every output/destination.

- Each destination stores its own mode: `standard`, `enhanced`, or (where useful) `auto`.
- Twitch can use Enhanced Broadcasting; other destinations keep their existing output mode unless they independently implement a compatible multitrack protocol.
- Automatic fallback to the ordinary single-track Twitch output is enabled by default.
- A failure for one destination must not stop or reconfigure other destinations.
- Existing Restreamer output configurations must continue to work unchanged.

## Repository boundary discovered

This repository is the Docker bundle/build wrapper. The application source lives in the ProjectBW forks:

- `bwproject/restreamer-ui` contains the UI application source.
- `bwproject/core` contains the Go Core source and now pins `bwproject/joy4` for E-RTMP v2 protocol support.
- `bwproject/joy4` contains the protocol implementation.
- `bwproject/Restreamer` is the bundle repository and now builds the Docker image directly from the `main` branches of the ProjectBW Core/UI forks.

The bundle workflow records immutable Core/UI commit SHAs for each build. Do not use floating upstream UI/Core images for the ProjectBW release.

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


## Custom RTMP / RTMPS multitrack support

The same ingest-and-fan-out architecture must also support custom destinations, but **Enhanced RTMP must be opt-in per destination**. A destination being labelled “Custom RTMP” does not imply that its receiver supports E-RTMP or multitrack media.

### Per-destination output modes

Add these modes to every Custom RTMP/RTMPS destination:

- **Auto (recommended):** use Enhanced RTMP only when the destination has an explicitly configured/verified E-RTMP capability profile; otherwise use Classic RTMP.
- **Enhanced RTMP (E-RTMP):** require an explicitly selected compatible receiver profile and fail with a clear error if the receiver cannot be verified/configured for it.
- **Classic RTMP:** send one conventional H.264 video + AAC audio program, preserving compatibility with conventional RTMP ingest servers.

Do not attempt to infer E-RTMP support merely from a successful TCP connection, an RTMP handshake, the destination URL, or the presence of a custom stream key. RTMP has no universal capability-discovery mechanism that proves a server accepts multitrack Enhanced RTMP.

### Custom destination configuration

For each custom destination, expose:

- Protocol and URL: RTMP or RTMPS.
- Output mode: Auto / Enhanced RTMP / Classic RTMP.
- Receiver compatibility profile: built-in verified profile or user-defined profile, with an explicit warning that custom profiles are operator-supplied and not automatically validated.
- Track policy: use negotiated/configured track set, or select a single compatible rendition for Classic RTMP.
- Classic fallback: enabled by default in Auto mode; disabled/ignored when the user explicitly requires Enhanced RTMP.
- Video/audio codec and encoder policy for Classic mode, with H.264 + AAC as the safe compatibility default.
- Connection and per-track status, including whether the destination is receiving multitrack or classic output.

Never send AV1/HEVC or multiple video tracks to a conventional RTMP destination unless its exact ingest contract explicitly supports them. Do not silently transcode or downgrade when the selected mode is Enhanced RTMP and fallback is disabled.

### OBS ingest and fan-out behavior

OBS should publish one supported ingest session to Restreamer. Restreamer should preserve the incoming multitrack structure where the ingest protocol and implementation support it, then create an independent output pipeline for each destination:

- Twitch Enhanced Broadcasting: use Twitch-specific negotiation and its negotiated track configuration.
- E-RTMP custom destination: use only that destination's verified receiver profile and supported track/codec configuration.
- Classic Custom RTMP: select or transcode to one H.264 + AAC output.
- Existing destinations: retain their current behavior unless explicitly configured otherwise.

Do not create three unrelated RTMP pushes to simulate a single multitrack Enhanced RTMP session. Multitrack means multiple synchronized renditions carried according to the receiver's E-RTMP contract. Independent outputs are a separate compatibility feature and must be labelled as such if ever added.

### Capability profiles and safety

A receiver profile must be explicit, versioned, and testable. It should define at minimum:

- E-RTMP protocol variant and required handshake/control messages.
- Supported video/audio codecs and codec-configuration signaling.
- Track identifiers, track metadata, timestamps, keyframe alignment, and packet framing.
- Maximum track count, resolution, frame rate, and aggregate bitrate.
- Authentication and reconnect semantics.
- Whether audio is shared or repeated and how synchronization is represented.

Do not claim generic E-RTMP compatibility from a codec list alone. Different receivers may implement different protocol subsets or versions. Keep unverified custom profiles behind an experimental feature flag and require an operator acknowledgement before enabling them.

### Additional acceptance criteria for Custom RTMP

11. Every Custom RTMP/RTMPS destination independently selects Auto, Enhanced RTMP, or Classic RTMP.
12. Auto mode never assumes E-RTMP support without an explicit verified receiver profile.
13. Classic RTMP sends a single H.264 + AAC program and remains compatible with conventional receivers.
14. Enhanced mode sends multitrack only according to the selected receiver's verified protocol profile.
15. A failure or fallback on one custom destination does not interrupt Twitch or any other destination.
16. The UI clearly distinguishes multitrack E-RTMP from multiple independent RTMP outputs.
17. Tests cover unsupported receiver profiles, protocol mismatch, authentication failure, track negotiation, classic fallback, and destination isolation.



## Source-code reconnaissance (2026-12-05)

The ProjectBW source repositories are now forked and accessible:

- UI: `bwproject/restreamer-ui` (package version 1.14.0, bundle target Restreamer 2.12.0 at initial inspection).
- Core: `bwproject/core` (Go module `github.com/datarhei/core/v16`).
- Protocol library: `bwproject/joy4` (module path `github.com/bwproject/joy4`, E-RTMP v2 support).

### Findings that affect implementation

1. The upstream Twitch destination component is `src/views/Publication/Services/Twitch.js`. It currently constructs a classic single-output RTMP/FLV URL and declares H.264 as its video codec. It has no Twitch Enhanced Broadcasting negotiation or multitrack UI.
2. The generic custom RTMP destination component is `src/views/Publication/Services/RTMP.js`. It already exposes protocol/address/stream key and FFmpeg RTMP options. It conditionally adds FFmpeg's `-rtmp_enhanced_codecs` option for HEVC/AV1/VP9 when FFmpeg major version is 6 or later. This is codec capability signaling for the RTMP output path; **it is not proof of Enhanced RTMP multitrack support** and must not be presented as such.
3. The Core RTMP ingest implementation is `rtmp/rtmp.go`. It uses `github.com/datarhei/joy4`, reads `conn.Streams()`, stores a packet queue and copies packets with `avutil.CopyPackets`. Its current channel model records only whether audio/video exists and does not model independent synchronized video renditions, track IDs, or E-RTMP track metadata.
4. Restreamer Core's publication/encoding pipeline is based on independent FFmpeg processes and process configurations (for example `restream/app/process.go`). This is a plausible foundation for classic per-destination transcode/fan-out, but does not by itself provide Twitch's multitrack negotiation or E-RTMP packetization.

### Consequence

Do not implement the feature by simply adding a dropdown to `Twitch.js`, enabling `-rtmp_enhanced_codecs`, or creating three ordinary RTMP publications. Those changes would not provide Twitch Enhanced Broadcasting or a true E-RTMP multitrack session.

The next implementation work must be made in writable ProjectBW forks of both source repositories:

- UI fork: extend Twitch and generic RTMP destination settings, preserving the existing source controls and generic RTMP behavior.
- Core fork: add a protocol-aware ingest/track model and destination-specific E-RTMP output path, while retaining FFmpeg-based Classic RTMP output and isolated fallback.
- Bundle fork: pin the UI/Core fork commits and build the image from those forks rather than upstream floating images.

### Access status / safe handoff

Write access is available to all four ProjectBW repositories. Bundle builds now check out immutable commits from `bwproject/core` and `bwproject/restreamer-ui`, and Core resolves the Joy4 fork through a Go module replacement. The Docker release workflow publishes to `ghcr.io/bwproject/restreamer`. Server deployment has not been changed from this repository workflow.

Continue implementing the Core track model, destination fan-out, Twitch negotiation and destination UI in the ProjectBW source repositories. Preserve existing Source RTMP/SRT controls. Do not expose Enhanced mode in the UI until the Core API and runtime path are implemented and tested.
