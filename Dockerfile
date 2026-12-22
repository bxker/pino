# Keep this Go version identical to the one in .github/workflows/ci.yml.
FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod *.go ./
COPY app ./app
ARG VERSION=
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$VERSION" -o /out/pino . && mkdir /out/data /out/backups

# Only the program and the certificate list it needs to reach push services. No shell.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/pino /pino
COPY --from=build --chown=1000:1000 /out/data /data
COPY --from=build --chown=1000:1000 /out/backups /backups
ENV DATA_DIR=/data PORT=8080
# Volumes mounted on /data and /backups must be writable by uid 1000.
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/pino"]
