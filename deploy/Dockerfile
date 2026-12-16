FROM scratch
COPY relgated /relgated
COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 65532:65532
ENTRYPOINT ["/relgated"]
