#!/usr/bin/env bash
exec go test -mod=readonly -trimpath -count=1 -tags=releasecheck -run '^TestExtractedRelease$' ./tests/operations
