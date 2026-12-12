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
