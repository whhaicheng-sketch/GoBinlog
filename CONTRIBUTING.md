# Contributing to GoBinlog

Thank you for your interest in contributing to GoBinlog! This document provides guidelines and instructions for contributing to the project.

---

## 项目简介 / Project Overview

GoBinlog is a MySQL binlog analysis tool written in Go. It helps database administrators and developers identify potential performance issues and anomalous transactions by analyzing ROW format binlog files.

GoBinlog 是一个用 Go 语言编写的 MySQL binlog 分析工具。它通过分析 ROW 格式的 binlog 文件，帮助数据库管理员和开发人员识别潜在的性能问题和异常事务。

---

## 贡献流程 / Contribution Workflow

1. **Fork the repository** / **Fork 仓库**
2. **Create a feature branch** / **创建功能分支**
   ```bash
   git checkout -b feature/your-feature-name
   ```
3. **Make your changes** / **进行修改**
4. **Run tests** / **运行测试**
   ```bash
   make test
   ```
5. **Commit your changes** / **提交更改**
   - Follow our [Commit Message 规范](#commit-message-规范) below
   - 遵循下面的 [Commit Message 规范](#commit-message-规范)
6. **Push to your fork** / **推送到你的 fork**
   ```bash
   git push origin feature/your-feature-name
   ```
7. **Create a Pull Request** / **创建 Pull Request**

---

## 项目宪法 / Project Constitution

All contributors must adhere to the principles outlined in our [`constitution.md`](constitution.md):
所有贡献者必须遵守 [`constitution.md`](constitution.md) 中概述的原则：

### 第一条：简单性原则 (Simplicity First)
- **1.1 (YAGNI)**: Only implement features explicitly required in `spec.md`
- **1.2 (标准库优先)**: Prioritize Go standard library (e.g., use `net/http` for web services)
- **1.3 (反过度工程)**: Simple functions and data structures over complex abstractions

### 第二条：测试先行铁律 (Test-First Imperative)
- **2.1 (TDD循环)**: Follow "Red-Green-Refactor" cycle
- **2.2 (表格驱动)**: Unit tests must use table-driven test style
- **2.3 (拒绝Mocks)**: Prefer integration tests with real dependencies

### 第三条：明确性原则 (Clarity and Explicitness)
- **3.1 (错误处理)**: All errors must be explicitly handled using `fmt.Errorf("...: %w", err)`
- **3.2 (无全局变量)**: No global variables for state passing; use explicit dependency injection

---

## Commit Message 规范 / Commit Message Convention

We follow the **Conventional Commits** specification:
我们遵循 **Conventional Commits** 规范：

### 格式 / Format

```
<type>(<scope>): <subject>

<body>

<footer>
```

### 类型 / Types

| Type | Description | 描述 |
|------|-------------|------|
| `feat` | A new feature | 新功能 |
| `fix` | A bug fix | 修复 Bug |
| `docs` | Documentation only changes | 仅文档修改 |
| `style` | Code style changes (formatting, etc.) | 代码风格修改 |
| `refactor` | Code refactoring | 代码重构 |
| `test` | Adding or updating tests | 添加或更新测试 |
| `chore` | Maintenance tasks | 维护任务 |

### 示例 / Examples

```
feat(analyzer): add large transaction detection by size

Implement detection of transactions exceeding the configured
size threshold in bytes.

Closes #123
```

```
fix(parser): handle corrupted binlog headers gracefully

The parser now returns a descriptive error when encountering
invalid header magic numbers instead of panicking.

Fixes #456
```

```
test(cli): add table-driven tests for analyze command

Add comprehensive test coverage for the analyze CLI command
including edge cases for invalid flags.
```

---

## 开发工作流 / Development Workflow

### 环境设置 / Environment Setup

```bash
# Clone the repository / 克隆仓库
git clone https://github.com/whhaicheng-sketch/GoBinlog.git
cd GoBinlog

# Install dependencies / 安装依赖
go mod download

# Run tests / 运行测试
make test
```

### 运行测试 / Running Tests

```bash
# Run all tests / 运行所有测试
make test

# Run tests with coverage / 运行测试并生成覆盖率报告
make test-coverage

# Run specific package tests / 运行特定包的测试
go test ./internal/analyzer/
```

### 构建 / Building

```bash
# Build all targets / 构建所有目标
make build

# Build CLI only / 仅构建 CLI
make cli

# Build web server only / 仅构建 Web 服务器
make web
```

### 代码检查 / Linting

```bash
make lint
```

---

## Pull Request 审查清单 / Pull Request Checklist

Before submitting a PR, please ensure:
在提交 PR 之前，请确保：

- [ ] All tests pass (`make test`)
- [ ] Code follows the [项目宪法](constitution.md)
- [ ] Commit messages follow [Conventional Commits](#commit-message-规范)
- [ ] New features include tests
- [ ] Documentation is updated (if applicable)
- [ ] No unintended side effects or breaking changes

---

## 行为准则 / Code of Conduct

- Be respectful and inclusive
- Focus on constructive feedback
- Assume good intentions
- 做到尊重和包容
- 专注于建设性反馈
- 假设善意

---

## 获取帮助 / Getting Help

- **Issues**: [GitHub Issues](https://github.com/whhaicheng-sketch/GoBinlog/issues)
- **Discussions**: [GitHub Discussions](https://github.com/whhaicheng-sketch/GoBinlog/discussions)

---

Thank you for contributing to GoBinlog! / 感谢您对 GoBinlog 的贡献！
