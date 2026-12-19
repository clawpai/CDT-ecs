FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG TARGETOS
ARG TARGETARCH
ARG ECS_VERSION=dev
ARG ECS_COMMIT=dev
ARG ECS_BUILD_DATE=unknown

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath \
    -ldflags="-s -w -X github.com/clawpai/CDT-ecs/internal/app.Version=${ECS_VERSION} -X github.com/clawpai/CDT-ecs/internal/app.Commit=${ECS_COMMIT} -X github.com/clawpai/CDT-ecs/internal/app.BuildDate=${ECS_BUILD_DATE}" \
    -o /out/app/ecs-controller ./cmd/ecs-controller \
    && cp template.html /out/app/template.html \
    && cp -R static /out/app/static \
    && cp docker/entrypoint-go.sh /out/entrypoint-go.sh \
    && chmod 0755 /out/app/ecs-controller /out/entrypoint-go.sh \
    && chmod 0644 /out/app/template.html \
    && find /out/app/static -type d -exec chmod 0755 {} + \
    && find /out/app/static -type f -exec chmod 0644 {} +

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata su-exec \
    && addgroup -S -g 10001 ecs-controller \
    && adduser -S -D -H -u 10001 -G ecs-controller ecs-controller \
    && mkdir -p /var/lib/ecs-controller /app \
    && chown ecs-controller:ecs-controller /var/lib/ecs-controller \
    && chmod 0700 /var/lib/ecs-controller \
    && chown root:root /app \
    && chmod 0755 /app

WORKDIR /app
COPY --from=builder --chown=root:root /out/app/ /app/
COPY --from=builder --chown=root:root /out/entrypoint-go.sh /entrypoint-go.sh
RUN ln -sf /app/ecs-controller /usr/local/bin/ecs-controller

ENV TZ=Asia/Shanghai \
    GOMEMLIMIT=192MiB \
    GOGC=75 \
    ECS_APP_DIR=/app \
    ECS_DATA_DIR=/var/lib/ecs-controller \
    ECS_HTTP_ADDR=:8080

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -q -O - http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/entrypoint-go.sh"]
CMD ["/app/ecs-controller"]
