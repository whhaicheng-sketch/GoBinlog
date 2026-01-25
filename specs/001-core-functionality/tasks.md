# GoBinlog 任务列表 (Task List)

**生成时间**: 2025-01-21
**更新时间**: 2026-01-24
**基于**: specs/001-core-functionality/plan.md v2.0
**宪法遵循**: 测试先行铁律 (constitution.md 第二条)

---

## 符号说明

| 符号 | 含义 |
|------|------|
| `[T]` | 测试任务 - 定义测试用例（预期失败） |
| `[I]` | 实现任务 - 实现功能使测试通过 |
| `[P]` | 可并行 - 无前置依赖，可与其他 `[P]` 任务并行 |
| `[R]` | 重构任务 - 代码清理和优化 |
| `→` | 依赖关系 - 前置任务完成后可执行 |

---

## Phase 1: Foundation (基础设施)

> 目标：建立项目基础设施，实现配置管理功能

### 1.1 项目初始化

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 1.1.1 | 创建 go.mod | `go.mod` | - | 定义模块和依赖 |
| 1.1.2 | 创建 Makefile | `Makefile` | 1.1.1 | 定义 build/test/lint 目标 |
| 1.1.3 | 创建测试数据目录 | `testdata/binlog/.gitkeep` | - | 存放测试用 binlog 文件 |

### 1.2 Config 包 - 数据结构

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 1.2.1 `[T]` | Config 结构体测试 | `internal/config/config_test.go` | - | 表格驱动测试 |
| 1.2.2 `[I]` | 实现 Config 结构体 | `internal/config/config.go` | → 1.2.1 | 定义 Config 及子结构 |

### 1.3 Config 包 - 加载器

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 1.3.1 `[T]` | Load() 函数测试 | `internal/config/loader_test.go` | → 1.2.2 | 测试配置文件加载 |
| 1.3.2 `[T]` | LoadDefault() 函数测试 | `internal/config/loader_test.go` | `[P]` | 测试默认配置加载 |
| 1.3.3 `[T]` | Defaults() 函数测试 | `internal/config/defaults_test.go` | `[P]` | 测试默认值返回 |
| 1.3.4 `[I]` | 实现 Load() 函数 | `internal/config/loader.go` | → 1.3.1 | YAML 文件解析 |
| 1.3.5 `[I]` | 实现 LoadDefault() 函数 | `internal/config/loader.go` | → 1.3.2 | ~/.gobinlog.yaml 加载 |
| 1.3.6 `[I]` | 实现 Defaults() 函数 | `internal/config/defaults.go` | → 1.3.3 | 返回默认配置 |

### 1.4 Config 包 - 命令行合并

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 1.4.1 `[T]` | MergeFlags() 测试 | `internal/config/loader_test.go` | → 1.3.6 | 测试参数合并优先级 |
| 1.4.2 `[I]` | 定义 Flags 结构 | `internal/config/loader.go` | → 1.4.1 | 命令行参数结构 |
| 1.4.3 `[I]` | 实现 MergeFlags() | `internal/config/loader.go` | → 1.4.2 | 命令行优先合并 |

---

## Phase 2: Parser Layer (解析层，TDD)

> 目标：实现 Binlog 文件解析，提取 Event 和 Transaction

### 2.1 Event 类型定义

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 2.1.1 `[T]` | EventType 枚举测试 | `internal/parser/event_test.go` | - | 表格驱动测试 |
| 2.1.2 `[I]` | 实现 EventType 枚举 | `internal/parser/event.go` | → 2.1.1 | 事件类型常量 |
| 2.1.3 `[T]` | Event 结构体测试 | `internal/parser/event_test.go` | → 2.1.2 | 字段验证测试 |
| 2.1.4 `[I]` | 实现 Event 结构体 | `internal/parser/event.go` | → 2.1.3 | 事件数据结构 |

### 2.2 Transaction 类型定义

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 2.2.1 `[T]` | Transaction 结构体测试 | `internal/parser/transaction_test.go` | - | 字段验证测试 |
| 2.2.2 `[I]` | 实现 Transaction 结构体 | `internal/parser/transaction.go` | → 2.2.1 | 事务数据结构 |
| 2.2.3 `[T]` | Duration() 方法测试 | `internal/parser/transaction_test.go` | → 2.2.2 | 持续时间计算 |
| 2.2.4 `[I]` | 实现 Duration() 方法 | `internal/parser/transaction.go` | → 2.2.3 | EndTime - BeginTime |

### 2.3 Parser 接口定义

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 2.3.1 `[T]` | Parser 接口测试 | `internal/parser/parser_test.go` | → 2.1.4, → 2.2.4 | 接口契约测试 |
| 2.3.2 `[I]` | 定义 Parser 接口 | `internal/parser/parser.go` | → 2.3.1 | Parse() / ParseTransactions() |
| 2.3.3 `[T]` | NewParser() 测试 | `internal/parser/parser_test.go` | `[P]` | 构造函数测试 |
| 2.3.4 `[I]` | 实现 NewParser() | `internal/parser/parser.go` | → 2.3.3 | 返回 Parser 实例 |
| 2.3.5 `[T]` | ParseError 测试 | `internal/parser/parser_test.go` | `[P]` | 错误类型测试 |
| 2.3.6 `[I]` | 实现 ParseError | `internal/parser/parser.go` | → 2.3.5 | 带位置信息的错误 |

### 2.4 BinlogParser 实现

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 2.4.1 `[T]` | Parse() 集成测试 | `internal/parser/binlog_parser_test.go` | → 2.3.2 | 使用真实 binlog 文件 |
| 2.4.2 `[I]` | 实现 Parse() 方法 | `internal/parser/binlog_parser.go` | → 2.4.1 | go-mysql 集成 |
| 2.4.3 `[T]` | ParseTransactions() 测试 | `internal/parser/binlog_parser_test.go` | → 2.4.2 | 事务提取测试 |
| 2.4.4 `[I]` | 实现 ParseTransactions() | `internal/parser/binlog_parser.go` | → 2.4.3 | 事件聚合为事务 |
| 2.4.5 `[R]` | Parser 代码审查 | `internal/parser/*.go` | → 2.4.4 | 错误处理检查 |

---

## Phase 3: Analyzer Layer (分析层，TDD)

> 目标：实现 4 类分析检测（长事务、大事务、表统计、速度）

### 3.1 Result 类型定义

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.1.1 `[T]` | AnalysisResult 测试 | `internal/analyzer/result_test.go` | - | 结构体验证 |
| 3.1.2 `[I]` | 实现 AnalysisResult | `internal/analyzer/result.go` | → 3.1.1 | 分析结果总览 |
| 3.1.3 `[T]` | FileInfo 测试 | `internal/analyzer/result_test.go` | `[P]` | 文件信息结构 |
| 3.1.4 `[I]` | 实现 FileInfo | `internal/analyzer/result.go` | → 3.1.3 | 文件基础信息 |
| 3.1.5 `[T]` | Summary 测试 | `internal/analyzer/result_test.go` | `[P]` | 汇总信息结构 |
| 3.1.6 `[I]` | 实现 Summary | `internal/analyzer/result.go` | → 3.1.5 | 警告汇总 |

### 3.2 事务分析 - 长事务检测

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.2.1 `[T]` | LongTransaction 测试 | `internal/analyzer/transaction_test.go` | - | 结构体验证 |
| 3.2.2 `[I]` | 实现 LongTransaction | `internal/analyzer/transaction.go` | → 3.2.1 | 长事务信息 |
| 3.2.3 `[T]` | DetectLongTransactions() | `internal/analyzer/transaction_test.go` | → 3.2.2 | 表格驱动测试 |
| 3.2.4 `[I]` | 实现长事务检测 | `internal/analyzer/transaction.go` | → 3.2.3 | 阈值比较逻辑 |

### 3.3 事务分析 - 大事务检测

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.3.1 `[T]` | LargeTransaction 测试 | `internal/analyzer/transaction_test.go` | - | 结构体验证 |
| 3.3.2 `[I]` | 实现 LargeTransaction | `internal/analyzer/transaction.go` | → 3.3.1 | 大事务信息 |
| 3.3.3 `[T]` | DetectLargeTransactions() | `internal/analyzer/transaction_test.go` | → 3.3.2 | rows/size/both 场景 |
| 3.3.4 `[I]` | 实现大事务检测 | `internal/analyzer/transaction.go` | → 3.3.3 | 双阈值判断逻辑 |

### 3.4 表级统计

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.4.1 `[T]` | TableStatistic 测试 | `internal/analyzer/table_test.go` | - | 结构体验证 |
| 3.4.2 `[I]` | 实现 TableStatistic | `internal/analyzer/table.go` | → 3.4.1 | 表统计信息 |
| 3.4.3 `[T]` | AnalyzePerTableStatistics() | `internal/analyzer/table_test.go` | → 3.4.2 | 多表聚合测试 |
| 3.4.4 `[I]` | 实现表级统计 | `internal/analyzer/table.go` | → 3.4.3 | 按 database.table 分组 |

### 3.5 速度分析

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.5.1 `[T]` | SpeedAnalysis 测试 | `internal/analyzer/speed_test.go` | - | 结构体验证 |
| 3.5.2 `[I]` | 实现 SpeedAnalysis | `internal/analyzer/speed.go` | → 3.5.1 | 速度分析结果 |
| 3.5.3 `[T]` | AnalyzeSpeed() - 整体 | `internal/analyzer/speed_test.go` | → 3.5.2 | 整体平均速度 |
| 3.5.4 `[I]` | 实现整体速度计算 | `internal/analyzer/speed.go` | → 3.5.3 | 总字节/总时长 |
| 3.5.5 `[T]` | AnalyzeSpeed() - 分段 | `internal/analyzer/speed_test.go` | → 3.5.4 | 时间分段测试 |
| 3.5.6 `[I]` | 实现分段速度计算 | `internal/analyzer/speed.go` | → 3.5.5 | 窗口聚合逻辑 |
| 3.5.7 `[T]` | AnalyzeSpeed() - 峰值 | `internal/analyzer/speed_test.go` | → 3.5.6 | 峰值检测测试 |
| 3.5.8 `[I]` | 实现峰值检测 | `internal/analyzer/speed.go` | → 3.5.7 | 异常值识别 |

### 3.6 Analyzer 接口集成

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 3.6.1 `[T]` | Analyzer 接口测试 | `internal/analyzer/analyzer_test.go` | → 3.2.4, → 3.3.4, → 3.4.4, → 3.5.8 | 完整分析流程 |
| 3.6.2 `[I]` | 定义 Analyzer 接口 | `internal/analyzer/analyzer.go` | → 3.6.1 | 4 大方法签名 |
| 3.6.3 `[T]` | NewAnalyzer() 测试 | `internal/analyzer/analyzer_test.go` | `[P]` | 构造函数测试 |
| 3.6.4 `[I]` | 实现 NewAnalyzer() | `internal/analyzer/analyzer.go` | → 3.6.3 | 返回 Analyzer 实例 |
| 3.6.5 `[I]` | 实现 Analyze() 方法 | `internal/analyzer/analyzer.go` | → 3.6.2 | 调用 4 个分析函数 |
| 3.6.6 `[R]` | Analyzer 代码审查 | `internal/analyzer/*.go` | → 3.6.5 | 错误处理检查 |

---

## Phase 4: Converter Layer (转换层，TDD)

> 目标：实现 Text/JSON/Markdown 三种报告格式转换

### 4.1 Converter 接口定义

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 4.1.1 `[T]` | Converter 接口测试 | `internal/converter/converter_test.go` | → 3.6.5 | 接口契约测试 |
| 4.1.2 `[I]` | 定义 Converter 接口 | `internal/converter/converter.go` | → 4.1.1 | Convert() 方法 |
| 4.1.3 `[T]` | NewConverter() 测试 | `internal/converter/converter_test.go` | `[P]` | 工厂函数测试 |
| 4.1.4 `[I]` | 实现 NewConverter() | `internal/converter/converter.go` | → 4.1.3 | 格式路由逻辑 |

### 4.2 Text 格式转换

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 4.2.1 `[T]` | TextConverter 测试 | `internal/converter/text_test.go` | → 4.1.2 | 输出格式验证 |
| 4.2.2 `[I]` | 实现 TextConverter | `internal/converter/text.go` | → 4.2.1 | 表格化输出 |
| 4.2.3 `[T]` | ColorOutput 选项测试 | `internal/converter/text_test.go` | → 4.2.2 | ANSI 颜色代码 |
| 4.2.4 `[I]` | 实现彩色输出 | `internal/converter/text.go` | → 4.2.3 | 条件着色逻辑 |

### 4.3 JSON 格式转换

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 4.3.1 `[T]` | JSONConverter 测试 | `internal/converter/json_test.go` | → 4.1.2 | 序列化验证 |
| 4.3.2 `[I]` | 实现 JSONConverter | `internal/converter/json.go` | → 4.3.1 | json.Marshal 封装 |
| 4.3.3 `[T]` | Indent 选项测试 | `internal/converter/json_test.go` | → 4.3.2 | 格式化输出 |
| 4.3.4 `[I]` | 实现格式化输出 | `internal/converter/json.go` | → 4.3.3 | MarshalIndent |

### 4.4 Markdown 格式转换

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 4.4.1 `[T]` | MarkdownConverter 测试 | `internal/converter/markdown_test.go` | → 4.1.2 | Markdown 语法验证 |
| 4.4.2 `[I]` | 实现 MarkdownConverter | `internal/converter/markdown.go` | → 4.4.1 | 模板渲染 |

### 4.5 Converter 集成

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 4.5.1 `[R]` | Converter 代码审查 | `internal/converter/*.go` | → 4.2.4, → 4.3.4, → 4.4.2 | 错误处理检查 |

---

## Phase 5: CLI Assembly (CLI 集成)

> 目标：实现命令行接口，集成所有功能模块

### 5.1 参数解析

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.1.1 `[T]` | Flags 结构测试 | `internal/cli/flags_test.go` | - | 参数结构验证 |
| 5.1.2 `[I]` | 实现 Flags 结构 | `internal/cli/flags.go` | → 5.1.1 | 命令行参数定义 |
| 5.1.3 `[T]` | ParseFlags() 测试 | `internal/cli/flags_test.go` | → 5.1.2 | 参数解析测试 |
| 5.1.4 `[I]` | 实现 ParseFlags() | `internal/cli/flags.go` | → 5.1.3 | flag 包封装 |

### 5.2 Command 接口

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.2.1 `[T]` | Command 接口测试 | `internal/cli/command_test.go` | - | 接口契约测试 |
| 5.2.2 `[I]` | 定义 Command 接口 | `internal/cli/command.go` | → 5.2.1 | Run() / Name() / Description() |

### 5.3 CLI 结构

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.3.1 `[T]` | CLI 结构测试 | `internal/cli/cli_test.go` | → 5.2.2 | CLI 骨架测试 |
| 5.3.2 `[I]` | 实现 CLI 结构 | `internal/cli/cli.go` | → 5.3.1 | 命令路由逻辑 |
| 5.3.3 `[T]` | RegisterCommand() 测试 | `internal/cli/cli_test.go` | → 5.3.2 | 子命令注册 |
| 5.3.4 `[I]` | 实现命令注册 | `internal/cli/cli.go` | → 5.3.3 | RegisterCommand() |
| 5.3.5 `[T]` | CLI.Run() 测试 | `internal/cli/cli_test.go` | → 5.3.4 | 路由逻辑测试 |
| 5.3.6 `[I]` | 实现 CLI.Run() | `internal/cli/cli.go` | → 5.3.5 | 子命令分发 |

### 5.4 analyze 子命令

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.4.1 `[T]` | AnalyzeCommand 测试 | `internal/cli/cmd_analyze_test.go` | → 5.3.6 | 端到端测试 |
| 5.4.2 `[I]` | 实现 AnalyzeCommand | `internal/cli/cmd_analyze.go` | → 5.4.1 | analyze 子命令 |
| 5.4.3 `[T]` | 退出码语义测试 | `internal/cli/cmd_analyze_test.go` | → 5.4.2 | 0/1/2 退出码 |
| 5.4.4 `[I]` | 实现退出码逻辑 | `internal/cli/cmd_analyze.go` | → 5.4.3 | 告警检测 |

### 5.5 serve 子命令

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.5.1 `[T]` | ServeCommand 测试 | `internal/cli/cmd_serve_test.go` | → 5.3.6 | 启动测试 |
| 5.5.2 `[I]` | 实现 ServeCommand | `internal/cli/cmd_serve.go` | → 5.5.1 | serve 子命令 |

### 5.6 version 子命令

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.6.1 `[T]` | VersionCommand 测试 | `internal/cli/cmd_version_test.go` | → 5.3.6 | 输出测试 |
| 5.6.2 `[I]` | 实现 VersionCommand | `internal/cli/cmd_version.go` | → 5.6.1 | version 子命令 |

### 5.7 CLI 入口

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 5.7.1 `[T]` | main() 测试 | `cmd/gobinlog/main_test.go` | → 5.4.4, → 5.5.2, → 5.6.2 | 入口测试 |
| 5.7.2 `[I]` | 实现 main() | `cmd/gobinlog/main.go` | → 5.7.1 | CLI 入口点 |

---

## Phase 6: Web Dashboard (Web 服务)

> 目标：实现 HTTP 服务和文件上传功能

### 6.1 Web Server 结构

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 6.1.1 `[T]` | Server 结构测试 | `internal/web/server_test.go` | - | 结构体验证 |
| 6.1.2 `[I]` | 实现 Server 结构 | `internal/web/server.go` | → 6.1.1 | HTTP 服务器 |
| 6.1.3 `[T]` | NewServer() 测试 | `internal/web/server_test.go` | `[P]` | 构造函数测试 |
| 6.1.4 `[I]` | 实现 NewServer() | `internal/web/server.go` | → 6.1.3 | 返回 Server 实例 |
| 6.1.5 `[T]` | ListenAndServe() 测试 | `internal/web/server_test.go` | → 6.1.4 | 启动测试 |
| 6.1.6 `[I]` | 实现 ListenAndServe() | `internal/web/server.go` | → 6.1.5 | HTTP 服务启动 |

### 6.2 任务管理

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 6.2.1 `[T]` | Job 结构测试 | `internal/web/job_test.go` | - | 任务状态验证 |
| 6.2.2 `[I]` | 实现 Job 结构 | `internal/web/job.go` | → 6.2.1 | 分析任务 |
| 6.2.3 `[T]` | 任务状态转换测试 | `internal/web/job_test.go` | → 6.2.2 | pending→running→completed |
| 6.2.4 `[I]` | 实现状态转换逻辑 | `internal/web/job.go` | → 6.2.3 | 状态机 |

### 6.3 HTTP 处理器

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 6.3.1 `[T]` | HandleIndex 测试 | `internal/web/handlers_test.go` | → 6.1.6 | 首页响应 |
| 6.3.2 `[I]` | 实现 HandleIndex | `internal/web/handlers.go` | → 6.3.1 | 渲染上传页面 |
| 6.3.3 `[T]` | HandleUpload 测试 | `internal/web/handlers_test.go` | → 6.1.6, → 6.2.4 | 文件上传 |
| 6.3.4 `[I]` | 实现 HandleUpload | `internal/web/handlers.go` | → 6.3.3 | multipart 处理 |
| 6.3.5 `[T]` | HandleResult 测试 | `internal/web/handlers_test.go` | → 6.3.4 | 结果获取 |
| 6.3.6 `[I]` | 实现 HandleResult | `internal/web/handlers.go` | → 6.3.5 | JSON 响应 |

### 6.4 HTML 模板

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 6.4.1 `[I]` | 创建 index.html | `web/templates/index.html` | → 6.3.2 | 上传页面 |
| 6.4.2 `[I]` | 创建 result.html | `web/templates/result.html` | → 6.3.6 | 结果展示页 |

### 6.5 Web 入口

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 6.5.1 `[T]` | main() 测试 | `cmd/gobinlogweb/main_test.go` | → 6.3.6 | 入口测试 |
| 6.5.2 `[I]` | 实现 main() | `cmd/gobinlogweb/main.go` | → 6.5.1 | Web 入口点 |

---

## Phase 7: Display Enhancements (v0.2.0 显示增强) ✅

> 目标：增强报告显示功能，包括Stop Pos、Table列、版本信息等

### 7.1 事务表增强

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 7.1.1 `[I]` | 添加 Stop Pos 列 | `internal/analyzer/analyzer.go` | - | 长事务和大事务显示结束位置 |
| 7.1.2 `[I]` | 添加 Table 列 | `internal/analyzer/analyzer.go` | - | 显示关联表和操作类型 |
| 7.1.3 `[I]` | Rows 格式优化 | `internal/converter/converter.go` | - | 使用逗号分隔（如2,676,480） |

### 7.2 版本信息提取

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 7.2.1 `[I]` | GetServerVersion() | `internal/parser/parser.go` | - | 从FORMAT_DESCRIPTION_EVENT提取版本 |
| 7.2.2 `[I]` | 添加 ServerVersion 字段 | `internal/analyzer/result.go` | - | FileInfo 包含 MySQL 版本 |

### 7.3 速度分析增强

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 7.3.1 `[I]` | 自适应窗口 | `internal/analyzer/analyzer.go` | - | 固定约20段聚合 |
| 7.3.2 `[I]` | 添加 Duration/Total 列 | `internal/converter/converter.go` | - | Time Segments 显示时长和总量 |
| 7.3.3 `[I]` | 峰值标记 | `internal/analyzer/analyzer.go` | - | 用 `*` 标记最高速段 |

---

## Phase 8: Web Batch Upload (v0.2.0 Web批量上传) ✅

> 目标：实现Web界面批量上传和两阶段上传流程

### 8.1 批量上传功能

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 8.1.1 `[I]` | 多文件选择 | `internal/web/server.go` | - | input file 添加 multiple 属性 |
| 8.1.2 `[I]` | 文件队列管理 | `internal/web/server.go` | - | FileQueueItem 结构体 |
| 8.1.3 `[I]` | 上传进度显示 | `internal/web/server.go` | - | XMLHttpRequest 进度回调 |

### 8.2 两阶段上传流程

| ID | 任务 | 文件 | 依赖 | 说明 |
|----|------|------|------|------|
| 8.2.1 `[I]` | Upload All 阶段 | `internal/web/server.go` | → 8.1.2 | 逐个上传文件 |
| 8.2.2 `[I]` | Analyze All 阶段 | `internal/web/server.go` | → 8.2.1 | 逐个分析文件 |
| 8.2.3 `[I]` | 按钮状态切换 | `internal/web/server.go` | → 8.2.2 | Upload All ↔ Analyze All |

---

## 任务统计

| Phase | 任务总数 | 测试任务 | 实现任务 | 重构任务 | 状态 |
|-------|----------|----------|----------|----------|------|
| Phase 1: Foundation | 14 | 8 | 6 | 0 | ✅ 完成 |
| Phase 2: Parser Layer | 15 | 8 | 6 | 1 | ✅ 完成 |
| Phase 3: Analyzer Layer | 28 | 17 | 10 | 1 | ✅ 完成 |
| Phase 4: Converter Layer | 14 | 8 | 5 | 1 | ✅ 完成 |
| Phase 5: CLI Assembly | 20 | 11 | 9 | 0 | ✅ 完成 |
| Phase 6: Web Dashboard | 16 | 8 | 8 | 0 | ✅ 完成 |
| Phase 7: Display Enhancements (v0.2.0) | 9 | 0 | 9 | 0 | ✅ 完成 |
| Phase 8: Web Batch Upload (v0.2.0) | 6 | 0 | 6 | 0 | ✅ 完成 |
| **总计** | **122** | **60** | **59** | **3** | **100%** |

---

## 执行指南

### 1. 任务执行顺序

1. 按顺序执行 Phase 1 → Phase 6
2. 每个 Phase 内严格按照依赖关系执行
3. 遇到 `[P]` 标记的任务可并行执行

### 2. TDD 循环

```
[T] 测试任务 → 运行测试 (失败)
       ↓
[I] 实现任务 → 运行测试 (通过)
       ↓
[R] 重构任务 → 运行测试 (通过)
```

### 3. 验收标准

- 所有测试通过: `go test ./...`
- 测试覆盖率 > 80%: `go test -cover ./...`
- 代码格式化: `go fmt ./...`
- 静态检查: `go vet ./...`

---

## 附录

### A. 并行执行示例

```
Phase 1.3 可并行执行：
├── 1.3.1 Load() 测试
├── 1.3.2 LoadDefault() 测试  [P]
└── 1.3.3 Defaults() 测试     [P]
```

### B. 依赖链示例

```
Phase 2.4 BinlogParser 实现：
2.3.2 Parser 接口 → 2.4.1 Parse() 测试 → 2.4.2 Parse() 实现 → 2.4.3 ParseTransactions() 测试 → 2.4.4 实现
```

### C. 测试文件命名规范

| 类型 | 文件名 | 示例 |
|------|--------|------|
| 单元测试 | `{package}_test.go` | `config_test.go` |
| 集成测试 | `{component}_test.go` | `binlog_parser_test.go` |
| 子包测试 | `{subpackage}_test.go` | `transaction_test.go` |
