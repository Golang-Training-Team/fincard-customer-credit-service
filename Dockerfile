FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY --chmod=0755 dist/app /app/api
COPY config /app/config

EXPOSE 8080

ENTRYPOINT ["/app/api"]
