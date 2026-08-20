FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY dist/app /app/api
COPY config /app/config

EXPOSE 8080

ENTRYPOINT ["/app/api"]
