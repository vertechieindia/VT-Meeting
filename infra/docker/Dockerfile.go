# Realtime Go binary. Build from **repository root**:
#   docker build -f infra/docker/Dockerfile.go -t vt-meeting-realtime:local .

FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY services/realtime/go.mod services/realtime/go.sum* ./services/realtime/
WORKDIR /src/services/realtime
RUN go mod download
COPY services/realtime/ .
COPY shared/contracts/schemas /vt-contracts/schemas
ENV VT_CONTRACT_SCHEMAS_DIR=/vt-contracts/schemas/v1
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/realtime ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/realtime /realtime
COPY --from=build /vt-contracts/schemas /vt-contracts/schemas
ENV VT_CONTRACT_SCHEMAS_DIR=/vt-contracts/schemas/v1
USER nonroot:nonroot
ENTRYPOINT ["/realtime"]
