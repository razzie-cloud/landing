FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go index.html landing.css ./
COPY assets/ ./assets/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/landing .

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/landing /usr/local/bin/landing
USER 10001:10001
ENV SERVICE_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/landing", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/landing"]
