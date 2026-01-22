# GoBinlog Makefile
.PHONY: build test lint clean run-web run-cli

# 变量
BINARY_CLI=gobinlog
BINARY_WEB=gobinlogweb
BUILD_DIR=build
GO=go
GOFLAGS=-v

# 默认目标
all: build

# 构建所有二进制文件
build: build-cli build-web

# 构建 CLI
build-cli:
	@echo "Building CLI..."
	@mkdir -p $(BUILD_DIR)
	$(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_CLI) ./cmd/gobinlog

# 构建 Web
build-web:
	@echo "Building Web Dashboard..."
	@mkdir -p $(BUILD_DIR)
	$(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_WEB) ./cmd/gobinlogweb

# 运行所有测试
test:
	@echo "Running tests..."
	$(GO) test -v -race -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

# 运行指定包的测试
test-coverage:
	@echo "Running tests with coverage..."
	$(GO) test -cover ./...

# 代码检查
lint:
	@echo "Running linters..."
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed. Run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
	fi

# 格式化代码
fmt:
	@echo "Formatting code..."
	$(GO) fmt ./...

# 静态分析
vet:
	@echo "Running go vet..."
	$(GO) vet ./...

# 清理构建产物
clean:
	@echo "Cleaning..."
	rm -rf $(BUILD_DIR)
	rm -f coverage.out coverage.html

# 运行 CLI
run-cli: build-cli
	@echo "Running CLI..."
	$(BUILD_DIR)/$(BINARY_CLI)

# 运行 Web 服务
run-web: build-web
	@echo "Running Web Dashboard..."
	$(BUILD_DIR)/$(BINARY_WEB)

# 安装到 GOPATH/bin
install: build
	@echo "Installing binaries..."
	$(GO) install ./cmd/gobinlog
	$(GO) install ./cmd/gobinlogweb

# 依赖下载
deps:
	@echo "Downloading dependencies..."
	$(GO) mod download
	$(GO) mod tidy

# 帮助信息
help:
	@echo "Available targets:"
	@echo "  all         - Build all binaries (default)"
	@echo "  build-cli   - Build CLI binary"
	@echo "  build-web   - Build Web Dashboard binary"
	@echo "  test        - Run all tests"
	@echo "  test-coverage - Run tests with coverage"
	@echo "  lint        - Run linters"
	@echo "  fmt         - Format code"
	@echo "  vet         - Run go vet"
	@echo "  clean       - Clean build artifacts"
	@echo "  run-cli     - Build and run CLI"
	@echo "  run-web     - Build and run Web Dashboard"
	@echo "  install     - Install to GOPATH/bin"
	@echo "  deps        - Download and tidy dependencies"
	@echo "  help        - Show this help message"
