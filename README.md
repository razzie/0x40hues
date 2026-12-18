# 0x40hues

Run `docker compose up --build -d` and open [the pack selector](http://127.0.0.1:8080/).
Compose binds to loopback. For public access, place a TLS reverse proxy in front
of it. Stop the service with `docker compose down`.

The image runs as UID and GID 65532 on a scratch filesystem. Compose also
makes the root filesystem read-only, drops all capabilities, prevents privilege
escalation and limits the service to one CPU, 256 MiB and 128 tasks.
These settings require runtime configuration. To run a published image with
the same limits, set `TAG` to a release built by this workflow and run

```sh
docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges \
  --cpus 1 --memory 256m --pids-limit 128 -p 127.0.0.1:8080:8080 \
  "ghcr.io/razzie/0x40hues:${TAG:?set TAG to a release tag}"
```

## Resource packs

The image includes the 95 pack names shipped with v1.5. The build downloads
only files in [respacks.sha256](respacks.sha256) from
[the pack server](https://respacks.mon.im/) and checks each SHA-256 digest.
A changed or unavailable file stops the build. The initial pins for
`420_snoop.zip` and `Halloween+Hues+v0.98.zip` use the newer upstream files.
The other 93 match v1.5 byte for byte.

When updating a pack, verify its origin and review its contents before changing
the digest. Use two spaces between the digest and the URL filename, with spaces
encoded as `%20` and plus signs as `%2B`. Rebuild and check the selector and
playback. Checksums enforce the reviewed version, but cannot establish authorship.

To replace the bundled packs, mount a trusted ZIP directory read-only at
`/respacks`. Mounted packs bypass the build manifest. For local development
with Go 1.27.5 or later, run `go test ./...`, `go vet ./...` and
`go run . -addr 127.0.0.1:8080 -respacks /path/to/packs`.

## Releases

GitHub Actions builds and smoke-tests the image on pull requests and pushed
tags. Only tag pushes publish to `ghcr.io/<owner>/<repository>`. The repository
workflow token needs write access to the GHCR package. Restrict tag creation
to release maintainers. Docker-compatible tag names are preserved. Other names
use `git-` followed by the first 32 hex characters of the tag name's SHA-256.
The workflow does not update a floating `latest` alias.

Review weekly Dependabot updates for the Go image digest and Actions.
Push a new tag after merging updates to release a rebuilt image.
