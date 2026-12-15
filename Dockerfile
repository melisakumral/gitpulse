# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/gitpulse ./cmd/gitpulse

FROM alpine:3.25
# git is needed to read a mounted repository; saved logs work without it.
RUN apk add --no-cache git && adduser -D -H -u 10001 gitpulse \
 && git config --system --add safe.directory '*'
COPY --from=build /out/gitpulse /usr/local/bin/gitpulse
COPY testdata/demo.log /srv/gitpulse/testdata/demo.log
WORKDIR /srv/gitpulse
USER gitpulse
EXPOSE 7979
# Inside the container the dashboard must listen on all interfaces; publish
# the port on the host loopback only (see deploy/docker-compose.yml).
ENTRYPOINT ["gitpulse"]
CMD ["serve", "-demo", "-addr", "0.0.0.0:7979", "-allow-remote"]
