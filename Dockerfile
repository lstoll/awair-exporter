FROM debian:bookworm
ARG TARGETARCH

WORKDIR /app

RUN apt-get update && \
    apt-get install -y ca-certificates

COPY awair-exporter-$TARGETARCH /usr/bin/awair-exporter

CMD ["/usr/bin/awair-exporter"]
