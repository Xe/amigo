# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/server/ cmd/server/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /amigo ./cmd/server

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /amigo /amigo
ENV APP_ENV=staging
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/amigo"]
