FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git ca-certificates
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/api ./cmd/api
RUN GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/api /app/api
COPY --from=builder /out/goose /usr/local/bin/goose
COPY migrations /app/migrations
COPY docs /app/docs

EXPOSE 8080

CMD ["sh", "-c", "goose -dir /app/migrations postgres \"$DATABASE_URL\" up && /app/api"]
