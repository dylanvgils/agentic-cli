#!/bin/sh
# Docker CLI of a dockerd that answers from the second call on if FAKE_DOCKERD is starting
[ "$FAKE_DOCKERD" = starting ] || exit 1
if [ ! -e dockerd-started ]; then
  touch dockerd-started
  exit 1
fi
[ "$1" != pull ] || echo pulled
