FROM golang:1.25.12 AS build

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download
COPY main.go ./
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/api .

FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY --from=build /out/api /app/api
COPY config /app/config

EXPOSE 8080

ENTRYPOINT ["/app/api"]