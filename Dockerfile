FROM golang:1.22-alpine AS builder
WORKDIR /app

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -o /out/tfview ./cmd/server

FROM alpine:3.20
WORKDIR /app

COPY --from=builder /out/tfview /usr/local/bin/tfview
COPY web ./web
COPY icons ./icons

ENV PORT=8090
EXPOSE 8090

CMD ["tfview"]
