# whoami: a static Go binary on an empty image (scratch): no shell, no package manager, no OS packages that could
# have vulnerabilities. Runs as UID 65532; the health check is the binary itself (whoami --healthcheck).
# Base images are pinned by digest; Dependabot proposes updates.

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG TARGETOS TARGETARCH TARGETVARIANT
ARG VERSION=dev COMMIT=unknown DATE=unknown
WORKDIR /src
COPY go.mod ./
COPY *.go ./
# no modules to download: the program uses the standard library only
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
