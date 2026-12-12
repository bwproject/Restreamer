# OBS Control Dock

The ProjectBW OBS plugin registers a dock named **ProjectBW Restreamer** in the OBS Docks menu.

## Connect

Enter the Restreamer Core base URL, without an `/api/v3` suffix, and an API Bearer token. The dock accepts HTTP and HTTPS URLs. Use HTTPS for remote servers; Qt's default TLS certificate verification remains enabled.

The Bearer token is held in the dock's memory only. It is not written to the OBS profile or plugin configuration.

## Choose an ingest source

The source selector is populated from `GET /api/v3/rtmp`. The returned channel name is passed unchanged as `source_path` to the relay start endpoint. A source must currently be publishing before a destination can be started.

## Destination controls

The destination list is populated from `GET /api/v3/destinations`.

- Start: `POST /api/v3/destinations/{id}/start` with `{"source_path":"/live/obs"}`.
- Stop: `POST /api/v3/destinations/{id}/stop`.
- Live status: `GET /api/v3/destinations/status`.

The dock refreshes active ingest sources and polls relay status every three seconds. It displays the state, outgoing bitrate, bytes sent, and the last relay error. The Start button remains disabled until an active ingest source is available. Stream keys are never fetched by the dock.

The dock can create and edit destinations through `POST /api/v3/destinations` and `PUT /api/v3/destinations/{id}`. It supports Twitch, YouTube, RTMP, and RTMPS providers. Twitch can use either a single selected video track or Enhanced RTMP multitrack mode; other providers use single-track mode. A blank stream-key field during editing preserves the current encrypted key. The explicit clear-key option removes it. `DELETE /api/v3/destinations/{id}` removes a destination and stops its active relay first.

## Network requirements

The OBS computer must be able to reach the Core HTTP(S) API. The Restreamer server must be able to reach each configured RTMP/RTMPS destination. The OBS ingest stream must already be publishing before the relay is started.

The dock does not configure OBS encoders and does not change Enhanced Broadcasting negotiation. OBS continues to encode each video track; Restreamer forwards encoded packets without invoking FFmpeg or transcoding.
