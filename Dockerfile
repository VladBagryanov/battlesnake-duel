FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/snake ./cmd/snake
COPY internal/game ./internal/game
COPY internal/bot ./internal/bot
COPY internal/server ./internal/server
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /snake ./cmd/snake
FROM scratch
COPY --from=build /snake /snake
USER 65532:65532
ENV PORT=8080 GOMAXPROCS=1
EXPOSE 8080
ENTRYPOINT ["/snake"]
