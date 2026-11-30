#!/bin/sh

go test ./...

# Windows: -H=windowsgui gives dialogs and no console window
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui -s -w" -o g-drive-cleanup.exe .

# Linux
GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o g-drive-cleanup-linux .

# macOS: arm64 for Apple silicon, amd64 for Intel Macs
GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o g-drive-cleanup-macos-arm64 .
GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -o g-drive-cleanup-macos-amd64
