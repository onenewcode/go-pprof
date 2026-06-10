APP_NAME := go-pprof

.PHONY: build run test e2e load load-ping load-duration \
	capture-cpu capture-alloc capture-retain capture-goroutine capture-mutex capture-block capture-io capture-error \
	capture-db-query capture-db-tx capture-db-pool \
	capture-rpc-call capture-rpc-fanout capture-rpc-retry capture-rpc-timeout

build:
	mkdir -p bin
	go build -o bin/$(APP_NAME) .

run:
	go run .

test:
	go test ./...

e2e:
	bash scripts/e2e.sh

load:
	bash scripts/load.sh -n 5000 -c 100

load-ping:
	bash scripts/load.sh -n 5000 -c 100 -u "http://127.0.0.1:8080/ping"

load-duration:
	bash scripts/load.sh -d 30s -c 50

capture-cpu:
	bash scripts/capture.sh -s cpu

capture-alloc:
	bash scripts/capture.sh -s alloc

capture-retain:
	bash scripts/capture.sh -s retain

capture-goroutine:
	bash scripts/capture.sh -s goroutine

capture-mutex:
	bash scripts/capture.sh -s mutex

capture-block:
	bash scripts/capture.sh -s block

capture-io:
	bash scripts/capture.sh -s io

capture-error:
	bash scripts/capture.sh -s error

capture-db-query:
	bash scripts/capture.sh -s db-query

capture-db-tx:
	bash scripts/capture.sh -s db-tx

capture-db-pool:
	bash scripts/capture.sh -s db-pool

capture-rpc-call:
	bash scripts/capture.sh -s rpc-call

capture-rpc-fanout:
	bash scripts/capture.sh -s rpc-fanout

capture-rpc-retry:
	bash scripts/capture.sh -s rpc-retry

capture-rpc-timeout:
	bash scripts/capture.sh -s rpc-timeout
