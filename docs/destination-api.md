# ProjectBW destination registry API

The destination registry is available under the authenticated Core API:

- `GET /api/v3/destinations` — list destination definitions.
- `POST /api/v3/destinations` — create a destination.
- `PUT /api/v3/destinations/:id` — update a destination.
- `DELETE /api/v3/destinations/:id` — delete a destination.

Example create request:

```json
{
  "name": "Main Twitch channel",
  "provider": "twitch",
  "url": "rtmps://live.example.invalid/app",
  "stream_key": "replace-with-stream-key",
  "track_mode": "multitrack"
}
```

Supported providers are `twitch`, `youtube`, `rtmp`, and `rtmps`. URLs must use RTMP or RTMPS and must not embed credentials. Track modes are `single` and `multitrack`; multitrack is currently accepted only for Twitch. For single-track destinations, `track_id` selects the OBS-produced track (default 0).

Stream keys are encrypted with AES-GCM before being persisted in the Restreamer metadata database. The encryption key is derived from the stable `CORE_API_AUTH_JWT_SECRET` configuration value. API responses never include the stream key; they expose only `has_stream_key`. To preserve an existing key during an update, omit `stream_key`; to remove it, set `clear_stream_key: true`.

This API slice stores and manages destination definitions only. It does not yet start or stop outgoing relays, expose live relay status, or implement packet-preserving Enhanced RTMP egress. Those capabilities must be added separately; do not route these destinations through FFmpeg transcoding as a substitute.

## Relay lifecycle

A destination can be started from an active RTMP ingest channel:

```http
POST /api/v3/destinations/{id}/start
Authorization: Bearer <token>
Content-Type: application/json

{"source_path":"/live/obs"}
```

The API appends the stored stream key to the configured RTMP/RTMPS application URL internally. The key is never returned by the API.

- `POST /api/v3/destinations/{id}/stop` stops the relay.
- `GET /api/v3/destinations/{id}/status` returns one relay's state.
- `GET /api/v3/destinations/status` returns all known relay states.

The relay uses the packet reader/writer in the bundled Joy4 RTMP implementation. It does not invoke FFmpeg, decode, or re-encode media. Twitch multitrack mode writes all source tracks using Enhanced RTMP v2 track signalling. Single mode selects the zero-based video-track ordinal and carries the first audio track, if present.

Relay states include `connecting`, `live`, `reconnecting`, and `stopped`. A destination reconnects when the source ends or its bounded packet fan-out is overrun. A slow destination is detached rather than allowed to block OBS ingest.
