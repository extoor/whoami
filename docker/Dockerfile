# whoami: a static Go binary on an empty image (scratch): no shell, no package manager, no OS packages that could
# have vulnerabilities. Runs as UID 65532; the health check is the binary itself (whoami --healthcheck).
# Base images are pinned by digest; Dependabot proposes updates.

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG TARGETOS TARGETARCH TARGETVARIANT
ARG VERSION=dev COMMIT=unknown DATE=unknown
WORKDIR /src
# modules first, in their own layer: checked against go.sum, downloaded once for all platforms
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go ./
# GOARM from the variant (linux/arm/v7 -> 7); empty for other platforms
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} GOTOOLCHAIN=local go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.date=$DATE" -o /out/whoami . \
 && go version -m /out/whoami

FROM scratch
COPY --from=build /out/whoami /whoami
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/whoami", "--healthcheck"]
ENTRYPOINT ["/whoami"]
