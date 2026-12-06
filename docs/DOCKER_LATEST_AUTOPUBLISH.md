# Automatic GHCR latest publishing

The ProjectBW Restreamer bundle publishes these mutable tags on every successful build:

- `ghcr.io/bwproject/restreamer:latest` — multi-architecture default image.
- `ghcr.io/bwproject/restreamer:rpi-latest` — Raspberry Pi image.
- `ghcr.io/bwproject/restreamer:vaapi-latest` — VAAPI image.
- `ghcr.io/bwproject/restreamer:cuda-latest` — CUDA image.

A push to `bwproject/Restreamer` on `main` starts the build directly.
Pushes to `main` in `bwproject/core` and `bwproject/restreamer-ui` send a
`repository_dispatch` event to the bundle, which starts the same build and
updates the mutable tags after successful publication.

## One-time secret setup

Create a fine-grained GitHub token with **Contents: read and write** access
to `bwproject/Restreamer`, then add it as an Actions repository secret named
`PROJECTBW_RESTREAMER_DISPATCH_TOKEN` in both source repositories:

- `bwproject/core`
- `bwproject/restreamer-ui`

The token is only used to call the Restreamer repository-dispatch endpoint.
The source workflows intentionally skip dispatch when the secret is absent.

A daily scheduled build remains enabled as a fallback. Version and commit-SHA
tags are also retained for reproducible deployments; `latest` is the moving
tag intended for routine updates.
