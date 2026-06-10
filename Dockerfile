# edigo CMS — multi-stage build, static binary, non-root runtime (R13).
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /edigo ./cmd/edigo

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget && adduser -D -u 10001 edigo
COPY --from=build /edigo /edigo
USER edigo
EXPOSE 8080
ENTRYPOINT ["/edigo"]
