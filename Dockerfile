FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /launcher ./cmd/launcher

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /launcher /launcher
COPY presets /app/presets
ENV PORT=8080 DATA_DIR=/data PRESETS_DIR=/app/presets
EXPOSE 8080
ENTRYPOINT ["/launcher"]
