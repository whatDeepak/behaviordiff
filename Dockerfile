# behaviordiff in a container, for Docker Desktop on Windows. How to run it: README, "Run it with Docker".
FROM golang:1.22@sha256:1cf6c45ba39db9fd6db16922041d074a63c935556a05c5ccb62d181034df7f02 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /behaviordiff ./cmd/behaviordiff

FROM node:24-bookworm-slim@sha256:57701ab7c5e907b8a28c043c4ae5dad66156fc2016bc05602f07d688cf2c0202 AS node

FROM ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09
RUN apt-get update \
 && apt-get install -y --no-install-recommends bubblewrap strace git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
# Node goes under /usr, which the sandbox already mounts, so no --tool-root is needed.
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/include/node /usr/local/include/node
COPY --from=node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
 && npm install -g --no-audit --no-fund npm@11 \
 && rm -rf /root/.npm
COPY --from=build /behaviordiff /usr/bin/behaviordiff
# The mounted project belongs to another user, which git otherwise refuses to read.
RUN git config --system safe.directory /work/project \
 && mkdir -p /work/project
USER ubuntu
WORKDIR /work/project
ENTRYPOINT ["behaviordiff"]
