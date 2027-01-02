FROM golang:1.27.5-alpine AS go-builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o family-hub .

FROM alpine:3.25
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /app/family-hub .

# Names the release in logs, metrics and traces. It is last, so a new commit keeps the layers above.
ARG VERSION=dev
ENV SERVICE_VERSION=$VERSION
# 9090 serves metrics and profiles. Never route public traffic to it.
EXPOSE 8080 9090
CMD ["./family-hub"]
