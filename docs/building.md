# Building

## Binary
Run the following commands to compile the binary.

````
go generate ./...
cd cmd/octo-linter
go build -o octo-linter
````

Use `GOOS` and `GOARCH` environment variables to build binary for a specific platform.  More information
can be found in the [Go docs](https://go.dev/doc/install/source#environment).

### Generator
Certain `*.go` files are generated from a template. Search for `go:generate` directives, and look into
[`gen.go`](../gen.go) to get details.

## Docker image
To build the docker image, use the following command.

````
docker build -t octo-linter .
````

The image is built for the platform of the machine, e.g. `linux/arm64` on a Mac with Apple Silicon.  The binary is
cross-compiled, so an image for another platform builds quickly without emulation, e.g. with
`docker buildx build --platform linux/amd64,linux/arm64 .`.  See
[command reference](https://docs.docker.com/reference/cli/docker/buildx/build/#platform) for `docker buildx build`.

The version shown by `octo-linter version` can be set with `--build-arg VERSION=v1.2.3`.  Without it, the version
from `cmd/octo-linter/version.go` is used.

The released images in `ghcr.io/keenbytes/octo-linter/octo-linter` are built for `linux/amd64` and `linux/arm64`, so
`docker run` needs no `--platform` argument on either.
