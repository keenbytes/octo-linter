FROM golang:alpine AS builder
LABEL maintainer="Mikołaj Gąsior"

RUN apk add --update git bash openssh make gcc musl-dev

WORKDIR /go/src/octo-linter
COPY . .
RUN go generate ./... && cd cmd/octo-linter && go build -o octo-linter

FROM alpine:latest
RUN apk --no-cache add ca-certificates

WORKDIR /bin
COPY --from=builder /go/src/octo-linter/cmd/octo-linter/octo-linter octo-linter
RUN chmod +x /bin/octo-linter
RUN /bin/octo-linter
ENTRYPOINT ["/bin/octo-linter"]
