FROM golang:1.25.12 AS build

ARG GOPRIVATE=github.com/Golang-Training-Team/*
ENV GOPRIVATE=${GOPRIVATE}

WORKDIR /app


RUN apt-get update && apt-get install -y --no-install-recommends git openssh-client \
    && mkdir -p -m 0700 /root/.ssh \
    && ssh-keyscan github.com >> /root/.ssh/known_hosts \
    && git config --global url."git@github.com:".insteadOf "https://github.com/" \
    && rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN --mount=type=ssh go mod download

COPY main.go ./
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -o /out/api .

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /out/api /app/api
COPY config /app/config
EXPOSE 8080
ENTRYPOINT ["/app/api"]