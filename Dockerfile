FROM golang:1.27 AS build
WORKDIR /build
RUN apt update && \
  apt install unzip
RUN curl -fsSL https://bun.sh/install | bash
ENV PATH="/root/.bun/bin:${PATH}"
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile
COPY tsconfig.json vite.config.ts ./
COPY frontend ./frontend
RUN bun run typecheck
RUN bun run build
COPY go.mod go.sum ./
RUN go mod download
COPY ./ ./
RUN go build -o /app ./cmd/wp/main.go

FROM debian:12.2
RUN mkdir -p /data
RUN apt update && \
  rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /build/frontend/dist ./frontend/dist
COPY --from=build /app ./app
VOLUME /data
EXPOSE 8080/tcp
ENTRYPOINT [ "/app/app" ]
