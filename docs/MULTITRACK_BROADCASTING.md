# Multitrack destination UI implementation

This document describes the ProjectBW UI workstream for Twitch Enhanced Broadcasting and Custom RTMP E-RTMP.

## Compatibility rule

The UI must never imply that enabling enhanced codec signaling enables multitrack E-RTMP. The existing generic RTMP service already passes FFmpeg's `-rtmp_enhanced_codecs` option for supported codecs; this is codec signaling only.

## Destination settings contract

Each destination stores an explicit output policy:

- `classic`: one conventional RTMP/FLV program. Safe default for Custom RTMP.
- `auto`: use multitrack only when the Core reports that the exact receiver profile is supported and configured; otherwise classic.
- `enhanced`: require the negotiated E-RTMP multitrack path. Never silently downgrade.

Twitch remains a separate service with Twitch-specific negotiation; it must not use a generic Custom RTMP profile.

## UI requirements

- Keep the existing Source RTMP/SRT controls unchanged.
- Add the output policy under each destination's Encoding/Advanced settings.
- For Custom RTMP, show a receiver profile selector only for Auto/Enhanced.
- Clearly label user-defined profiles as unverified.
- Show the actual negotiated mode and track list from Core runtime status; do not infer support from URL or successful TCP connection.
- In Classic mode retain the existing H.264 + AAC compatibility path.
- Keep settings backward compatible: missing policy means `classic`.

## Implementation sequencing

Do not expose an active Enhanced mode until the Core API advertises E-RTMP ingest/output capability and runtime negotiation/status. UI-only toggles would be misleading.
