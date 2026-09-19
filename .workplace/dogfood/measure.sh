#!/bin/bash
# Thin wrapper: measure.sh <binary> --label <name> [--sound] [--projects a,b] [--runs N]
exec node --experimental-strip-types "$(dirname "$0")/measure.ts" "$@"
