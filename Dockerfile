# Runtime image only: the static linux/amd64 binary is cross-compiled by
# deploy.sh (see docs/DECISIONS.md D15). No base image to pull, no libc, no shell.
FROM scratch
COPY dist/velouse /velouse
ENTRYPOINT ["/velouse"]
