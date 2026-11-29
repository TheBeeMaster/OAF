# Example: containerised application

Shows the container profile: Dockerfile misconfiguration scanning, image vulnerability scanning and SBOM.

The image is a small Go program, built by a multi-stage `Dockerfile` whose base images are
pinned by digest. CI builds it without pushing and scans it with trivy.
