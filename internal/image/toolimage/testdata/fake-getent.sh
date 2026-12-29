#!/bin/sh
# Prints FAKE_HOST_IP like `getent ahostsv4`, or fails without it
[ -n "$FAKE_HOST_IP" ] || exit 2
echo "$FAKE_HOST_IP STREAM"
