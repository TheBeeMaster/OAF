# Pin base images by digest in real projects; the container profile's scanners flag mutable tags.
FROM gcr.io/distroless/static-debian12:nonroot
COPY app /app
USER nonroot
ENTRYPOINT ["/app"]
