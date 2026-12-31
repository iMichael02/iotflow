# Build context: the repository root (go.mod replaces the proto module with ../../packages/proto).
FROM golang:1.26 AS build
WORKDIR /src
COPY packages/proto/go.mod packages/proto/go.sum* packages/proto/
COPY apps/device-service/go.mod apps/device-service/go.sum apps/device-service/
WORKDIR /src/apps/device-service
RUN go mod download
COPY packages/proto/gen /src/packages/proto/gen
COPY apps/device-service /src/apps/device-service
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/device-service ./cmd/device-service

# Static binary on a minimal base image, running as the non-root user it provides.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/device-service /device-service
EXPOSE 50051
ENTRYPOINT ["/device-service"]
