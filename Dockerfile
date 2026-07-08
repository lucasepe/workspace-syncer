FROM golang:1.26.4 AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /workspace-syncer ./cmd/workspace-syncer

FROM gcr.io/distroless/static:nonroot
COPY --from=build /workspace-syncer /workspace-syncer
USER 65532:65532
ENTRYPOINT ["/workspace-syncer"]
