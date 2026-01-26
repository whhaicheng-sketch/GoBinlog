# GoBinlog

<div align="center">

**MySQL Binlog 分析工具 / A MySQL Binlog Analysis Tool**

[![Go Version](https://img.shields.io/badge/Go-%3E%3D1.21-blue)](https://go.dev/)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Version](https://img.shields.io/badge/version-0.2.0-orange)](https://github.com/whhaicheng-sketch/GoBinlog)

</div>

---

## 概述 / Overview

**中文**

GoBinlog 是一个用 Go 语言编写的强大 MySQL binlog 分析工具。它通过分析 ROW 格式的 binlog 文件，帮助数据库管理员和开发人员识别潜在的性能问题和异常事务。

**English**

GoBinlog is a powerful MySQL binlog analysis tool written in Go. It helps database administrators and developers identify potential performance issues and anomalous transactions by analyzing ROW format binlog files.

### 核心功能 / Key Features

| 中文 | English |
|------|---------|
| **长事务检测**: 识别超过配置时长阈值的事务 | **Long Transaction Detection**: Identify transactions that exceed configurable duration thresholds |
| **大事务检测**: 按行数、大小或两者检测大事务 | **Large Transaction Detection**: Detect transactions by row count, size, or both |
| **表级统计**: 每个受 binlog 事件影响的表的全面统计 | **Per-Table Statistics**: Comprehensive statistics for each table affected by binlog events |
| **生成速度分析**: 使用自适应时间窗口分析 binlog 生成速度 | **Generation Speed Analysis**: Analyze binlog generation speed with adaptive time windowing |
| **Web 控制台**: 基于浏览器的批量分析和可视化界面 | **Web Dashboard**: Browser-based interface for batch analysis and visualization |
| **多种输出格式**: 支持 Text、JSON 和 Markdown 输出 | **Multiple Output Formats**: Text, JSON, and Markdown output support |

---

## 安装 / Installation

### 前置要求 / Prerequisites

- Go 1.21 或更高 / Go 1.21 or higher
- MySQL 5.7+ 或 8.0+ (用于生成测试 binlog 文件 / for generating test binlog files)

### 从源码构建 / Build from Source

```bash
git clone https://github.com/whhaicheng-sketch/GoBinlog.git
cd GoBinlog
make build
```

二进制文件将创建于 `./build/gobinlog` / The binary will be created at `./build/gobinlog`.

---

## 快速开始 / Quick Start

### 分析单个 binlog 文件 / Analyze a Single Binlog File

```bash
./gobinlog analyze -f /path/to/mysql-bin.000001
```

### 使用自定义阈值分析 / Analyze with Custom Thresholds

```bash
./gobinlog analyze \
  -f /path/to/mysql-bin.000001 \
  --long-transaction-threshold 2m \
  --large-transaction-rows 50000 \
  --large-transaction-size 50MB
```

### 输出为不同格式 / Output to Different Formats

```bash
# JSON 格式 / JSON format
./gobinlog analyze -f /path/to/binlog --output-format json -o result.json

# Markdown 格式 / Markdown format
./gobinlog analyze -f /path/to/binlog --output-format markdown -o report.md
```

---

## 使用方法 / Usage

### CLI 命令 / CLI Commands

```bash
# 分析 binlog 文件 / Analyze binlog file
./gobinlog analyze [flags]

# 启动 Web 控制台 / Start web dashboard
./gobinlog serve [flags]

# 显示版本 / Show version
./gobinlog version
```

### 命令行参数 / Flags

| 参数 / Flag | 描述 / Description | 默认值 / Default |
|-------------|-------------------|------------------|
| `-f, --file` | Binlog 文件路径 / Binlog file path | - |
| `-d, --directory` | 批量处理的目录 / Directory for batch processing | - |
| `-r, --recursive` | 递归扫描目录 / Recursive directory scan | false |
| `--long-transaction-threshold` | 长事务阈值 / Long transaction threshold | 60s |
| `--large-transaction-rows` | 大事务行数阈值 / Large transaction row threshold | 10000 |
| `--large-transaction-size` | 大事务大小阈值 / Large transaction size threshold | 10MB |
| `--output-format` | 输出格式 / Output format (text/json/markdown) | text |
| `-o, --output` | 输出文件路径 / Output file path | stdout |
| `-c, --config` | 配置文件路径 / Config file path | ~/.gobinlog.yaml |

---

## Web 控制台 / Web Dashboard

启动 Web 服务器 / Start the web server:

```bash
./gobinlog serve --port 9000
```

然后在浏览器中打开 `http://localhost:9000` / Then open your browser to `http://localhost:9000`.

### 功能特性 / Features

| 中文 | English |
|------|---------|
| **单文件上传**: 上传并分析单个 binlog 文件 | **Single File Upload**: Upload and analyze individual binlog files |
| **批量上传**: 一次上传多个文件 | **Batch Upload**: Upload multiple files at once |
| **两阶段上传**: 1. 上传所有文件到服务器 2. 分析所有已上传文件 | **Two-Phase Upload**: 1. Upload all files to server 2. Analyze all uploaded files |
| **实时进度**: 跟踪上传和分析进度 | **Real-time Progress**: Track upload and analysis progress |
| **可视化报告**: 基于浏览器的分析结果展示 | **Visual Reports**: Browser-based analysis result display |

---

## 输出示例 / Output Example

```
GoBinlog Analysis Report
============================================================

File: mysql-bin.000001
Size: 256.5 MB
Time Range: 2026-01-24 10:00:00 - 2026-01-24 11:30:00 (1h30m)
Server Version: MySQL 5.7.44

1. Long Transactions   OK: No long transactions found (threshold: 1m0s)

2. Large Transactions   WARNING: Found 3 large transactions
   ┌──────────────┬──────────────┬─────────┬──────────┬────────┬────────────────┐
   │ Start Pos    │ Stop Pos     │ Rows    │ Size     │ Reason │ Table           │
   ├──────────────┼──────────────┼─────────┼──────────┼────────┼────────────────┤
   │ 87654321     │ 90123456     │ 25000   │ 28.5 MB  │ both   │ db.orders (INSERT) │
   │ 12345678     │ 13456789     │ 15000   │ 1.5 MB   │ rows   │ db.items (UPDATE) │
   │ 23456789     │ 25678901     │ 2000    │ 12.0 MB  │ size   │ db.logs (INSERT)  │
   └──────────────┴──────────────┴─────────┴──────────┴────────┴────────────────┘

3. Per-Table Statistics
   ┌─────────────────────┬──────────┬─────────┬──────────┐
   │ Table               │ Size     │ Events  │ Rows     │
   ├─────────────────────┼──────────┼─────────┼──────────┤
   │ db1.orders          │ 125.6 MB │ 45,678  │ 1,234,567│
   │ db1.order_items     │ 89.3 MB  │ 34,567  │ 890,123  │
   └─────────────────────┴──────────┴─────────┴──────────┘

4. Generation Speed
   Overall: 47.5 KB/s, 8.4 events/s
   Min: 5.2 KB/s, 1.5 events/s
   Max: 234.5 KB/s, 45.2 events/s
   Peak: 234.5 KB/s at 10:15:00

   Time Segments:
   ┌─────────────────────┬──────────┬─────────┬──────────┬───────────┐
   │ Time Range          │ Duration │ Total   │ Bytes/s  │ Events/s  │
   ├─────────────────────┼──────────┼─────────┼──────────┼───────────┤
   │ 10:00:00 - 10:02:00 │   2m0s   │  5.4 MB │  45.2 KB │    8.5    │
   │ 10:02:00 - 10:04:00 │   2m0s   │  6.2 MB │  52.1 KB │   12.3    │
   │ 10:04:00 - 10:06:00 │   2m0s   │  4.6 MB │  38.7 KB │    6.2    │
   └─────────────────────┴──────────┴─────────┴──────────┴───────────┘
```

---

## 配置文件 / Configuration

在 `~/.gobinlog.yaml` 创建配置文件 / Create a configuration file at `~/.gobinlog.yaml`:

```yaml
# 阈值配置 / Thresholds
thresholds:
  longTransaction: 60s          # 长事务阈值 / Long transaction threshold
  largeTransactionRows: 10000   # 大事务行数阈值 / Large transaction row threshold
  largeTransactionSize: 10MB    # 大事务大小阈值 / Large transaction size threshold

# 速度分析 / Speed analysis
speed:
  windowSize: 1m                # 时间窗口 / Time window for speed analysis
  peakThreshold: 3.0            # 峰值检测倍数 / Peak detection multiplier

# 输出配置 / Output
output:
  format: text                  # 输出格式 / Output format: text/json/markdown
  color: true                   # 启用彩色输出 / Enable colored output

# Web 服务 / Web service
web:
  port: 9000                    # Web 服务端口 / Web server port
  host: "0.0.0.0"               # Web 服务主机 / Web server host
```

---

## 架构 / Architecture

```
GoBinlog/
├── cmd/gobinlog/          # CLI 入口点 / CLI entry point
├── internal/
│   ├── parser/            # Binlog 解析 (自定义 SimpleParser) / Binlog parsing
│   ├── analyzer/          # 分析逻辑 / Analysis logic
│   ├── converter/         # 报告格式转换 / Report format conversion
│   ├── cli/               # CLI 命令处理 / CLI command handling
│   ├── config/            # 配置管理 / Configuration management
│   └── web/               # Web 服务器 / Web server
├── docs/                  # 文档 / Documentation
│   ├── test_cases.md      # 测试用例 / Test cases
│   └── binlog_event_spec.md # Binlog 事件规范 / Binlog event specification
├── specs/                 # 技术规范 / Technical specifications
└── constitution.md        # 项目开发宪法 / Project development constitution
```

---

## 开发 / Development

### 运行测试 / Running Tests

```bash
# 运行所有测试 / Run all tests
make test

# 运行测试并生成覆盖率报告 / Run tests with coverage
make test-coverage

# 运行特定包的测试 / Run specific package tests
go test ./internal/analyzer/
```

### 构建 / Build

```bash
# 构建所有目标 / Build all targets
make build

# 仅构建 CLI / Build CLI only
make cli

# 仅构建 Web 服务器 / Build web server only
make web
```

### 代码检查 / Linting

```bash
make lint
```

---

## 贡献 / Contributing

请阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 和 [constitution.md](constitution.md) 了解我们的行为准则和开发理念 / Please read for details on our code of conduct and development philosophy.

---

## 许可证 / License

本项目基于 MIT 许可证开源 - 详见 [LICENSE](LICENSE) 文件 / This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

---

## 致谢 / Acknowledgments

- MySQL binlog format documentation
- go-mysql community for binlog parsing insights
- All contributors to this project

---

## 链接 / Links

- [完整规格说明 / Full Specification](./spec.md)
- [测试用例 / Test Cases](./docs/test_cases.md)
- [开发计划 / Development Plan](./specs/001-core-functionality/plan.md)
- [问题追踪 / Issue Tracker](https://github.com/whhaicheng-sketch/GoBinlog/issues)

---

**版本 / Version**: 0.2.0 | **最后更新 / Last Updated**: 2026-01-24
