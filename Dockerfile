# GoReleaser builds this image, with the binaries that it puts in a release: a plain `docker build .` has none to copy.
# `mise run release-check` builds it on this machine, and publishes nothing.
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS base

# Nothing of the platform of the image runs here, so a machine of any other builds it, with no emulator.
FROM --platform=$BUILDPLATFORM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS system
COPY --from=base / /system
# Git reads the history. It refuses a repository of another user, and one that is mounted here nearly always is of another.
# What git guards against is a repository whose own settings run a program: here that is a user with no rights, in a
# container that only has what was mounted. On the machine of a person the refusal stands, and is theirs to lift.
RUN apk add --root /system --no-cache --no-scripts git \
  && printf '[safe]\n\tdirectory = *\n' > /system/etc/gitconfig

FROM scratch
COPY --from=system /system /
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/golang-coupling /usr/local/bin/
COPY LICENSE THIRD_PARTY_LICENSES /usr/share/licenses/golang-coupling/
# By number, for a cluster that has to see that it is not root.
USER 65532:65532
WORKDIR /workspace
ENTRYPOINT ["golang-coupling"]
