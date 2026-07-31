BINARY := qrtools
BIN_DIR := bin
ARGS ?=

.PHONY: all build run test fmt vet tidy install clean

all: build

build: ## build binary vào bin/qrtools
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(BINARY) .

run: ## chạy trực tiếp, ví dụ: make run ARGS='encode -o qr.png "hello"'
	go run . $(ARGS)

test: ## chạy toàn bộ unit test
	go test ./...

fmt: ## định dạng lại code
	gofmt -w .

vet: ## kiểm tra tĩnh
	go vet ./...

tidy: ## dọn dẹp go.mod / go.sum
	go mod tidy

install: ## cài binary vào $GOPATH/bin
	go install .

clean: ## xoá thư mục build
	rm -rf $(BIN_DIR)
