FROM --platform=$BUILDPLATFORM node:24-alpine AS ui
WORKDIR /src
RUN npm install --global pnpm@10.22.0
COPY qzt-go-admin/package.json qzt-go-admin/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY qzt-go-admin/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS backend
ARG TARGETARCH
WORKDIR /src
COPY qzt-go-server/go.mod qzt-go-server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY qzt-go-server/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w" -o /out/qzt-server ./cmd/server
RUN mkdir /seed && awk '/^INSERT INTO `sys_user(_role)?` / {skip=1} !skip {print} /;[[:space:]]*$/ {skip=0}' \
      docs/sql/qztgo.sql > /seed/10-base.sql && \
    sed 's/^INSERT INTO `sys_role_menu` /INSERT IGNORE INTO `sys_role_menu` /; s/^INSERT INTO sys_role_menu /INSERT IGNORE INTO sys_role_menu /' \
      docs/sql/oa-rbac-seed-20261116.sql > /seed/20-oa-rbac.sql && \
    sed -n '/^CREATE TABLE IF NOT EXISTS/,/^).*;$/p' docs/sql/workflow.sql > /seed/30-workflow.sql

FROM rust:alpine AS oa-cli
RUN apk add --no-cache musl-dev
WORKDIR /src
COPY cli/Cargo.toml cli/Cargo.lock ./
COPY cli/src/ src/
RUN cargo build --release --locked --bin oa && ./target/release/oa --version

FROM nginx:alpine
RUN apk add --no-cache tzdata && rm /etc/nginx/conf.d/default.conf && \
    mkdir -p /app/storage/public /app/storage/private /app/logs
WORKDIR /app
COPY --from=oa-cli /src/target/release/oa /app/bin/oa
COPY --from=backend /out/qzt-server /app/qzt-server
COPY --from=backend /seed /app/seed
COPY --from=ui /src/dist /usr/share/nginx/html
COPY qzt-go-server/config/rbac_model.conf /app/config/rbac_model.conf
COPY deploy/apeiron/config.prod.yaml /app/config/config.prod.yaml
COPY deploy/apeiron/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY deploy/apeiron/bootstrap.sh /app/seed/90-bootstrap.sh
RUN chmod 0644 /app/seed/90-bootstrap.sh
COPY deploy/apeiron/migrations/ /app/migrations/
COPY LICENSE /app/LICENSE
ENV ENV=prod TZ=Asia/Shanghai QZT_APEIRON_PILOT=1

# Apeiron also uses this image as a non-root CLI init container.
RUN sed -i 's|/run/nginx.pid|/tmp/nginx.pid|; /^user /d' /etc/nginx/nginx.conf && chown -R 101:101 /etc/nginx/conf.d /var/cache/nginx
USER 101:101
