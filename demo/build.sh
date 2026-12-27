#!/bin/sh
# Rebuilds the files in raft/ that the home page loads. Needs Go 1.24 or newer.
set -e
cd "$(dirname "$0")"
gofmt -l . && go vet ./cluster
go test ./cluster -run Opening -update
go test ./cluster
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o ../raft/raft.wasm ./wasm
gzip -9 -n -f ../raft/raft.wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" ../raft/
ls -l ../raft
