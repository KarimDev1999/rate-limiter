.PHONY: build test bench run clean proto

build:
	go build -o bin/rate-limiter ./cmd/server

test:
	go test -race -cover ./...

bench:
	go test ./benchmarks/ -bench=. -benchmem -count=3

run:
	go run cmd/server/main.go

proto:
	protoc --proto_path=. \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/ratelimiter/v1/ratelimiter.proto

clean:
	go clean
	rm -rf bin/
