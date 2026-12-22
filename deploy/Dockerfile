# One file builds every Go service. SERVICE chooses the folder under cmd/.

FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
# Dependencies change rarely, so downloading them first keeps rebuilds fast.
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY gen ./gen
COPY internal ./internal
ARG SERVICE
# Without CGO the program needs no system libraries.
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/service "./cmd/${SERVICE:?}"

FROM golang:1.27.5-alpine3.25 AS build-goose
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" github.com/pressly/goose/v3/cmd/goose@v3.30.2

# Applies the database migrations, then exits.
FROM alpine:3.25.1 AS migrate
COPY --from=build-goose /go/bin/goose /usr/local/bin/goose
COPY db/migrations /migrations
COPY db/login /login
USER 65532:65532
ENTRYPOINT ["sh", "-c", "goose -dir /migrations up && goose -no-versioning -dir /login up"]

# The final image has the program but not the source code or the compiler.
FROM alpine:3.25.1 AS service
COPY --from=build /out/service /usr/local/bin/service
# A new Docker volume copies the owner of this folder, so the engine can write.
RUN install -d -o 65532 -g 65532 /var/lib/exchange
USER 65532:65532
ENTRYPOINT ["service"]
