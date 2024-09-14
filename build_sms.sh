export CGO_ENABLED=1
export GOOS=linux
export GOARCH=arm64
export CC=aarch64-linux-gnu-gcc
/home/mrcong/softs/go_sdk/go1.22.2/bin/go build ./cmd/SMSCall.go

