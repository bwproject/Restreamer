# ProjectBW Restreamer monorepo

This repository is the single source of truth for the ProjectBW Restreamer product.

## Repository layout

- `core/` — Go streaming server, RTMP ingest/egress, REST API and process engine.
- `ui/` — Restreamer web interface.
- `obs-enhanced-rtmp/` — OBS Studio service plugin and future control dock.
- `deploy/` — deployment manifests and environment examples.
- `docs/` — product architecture, API contracts and operator documentation.
- `scripts/` — repository-wide development and release helpers.

## Source-of-truth policy

All new development happens in this repository. The former component repositories are migration sources only; after the monorepo import is reviewed and merged, component changes should be made under the corresponding directory here.

The initial import was completed with `git subtree` without `--squash`, so the component commit histories are retained in the monorepo. All three component trees are now committed under their respective directories.

## Build

The ProjectBW Docker image is built from the repository root. The build uses local BuildKit contexts:

- `core=./core`
- `ui=./ui`

The OBS plugin is built separately because it targets OBS Studio's platform-specific plugin ABI and produces installable artifacts for Windows, Linux and macOS. It is not embedded in the Restreamer server image.

## Streaming design constraints

- OBS performs encoding and controls resolution, FPS, bitrate and track production.
- Restreamer is responsible for receiving and forwarding streams; it must not transcode the pass-through paths.
- Twitch Enhanced Broadcasting must retain the complete multitrack structure end-to-end.
- Destinations such as YouTube may select one OBS-produced track without re-encoding it.
- Destination credentials and routing configuration are managed by Restreamer and exposed through authenticated APIs.

These constraints are acceptance criteria for future implementation; they are not claims that all pass-through behavior is already implemented.
