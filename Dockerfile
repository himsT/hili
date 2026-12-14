# Build the frontend first so the Go image only carries static files.
FROM node:22-alpine AS web
WORKDIR /app/web
COPY web/package.json web/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi
COPY web/ ./
RUN npm run build

FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hili ./cmd/hili

FROM alpine:3.22
RUN adduser -D -u 10001 hili && apk add --no-cache ca-certificates tzdata curl
WORKDIR /app
COPY --from=build /out/hili /app/hili
COPY --from=web /app/web/dist /app/web/dist
USER hili
EXPOSE 8080
ENTRYPOINT ["/app/hili"]
