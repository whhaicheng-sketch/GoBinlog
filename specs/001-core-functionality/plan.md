# GoBinlog 技术实现方案

**版本**: 2.0 | **状态**: 已完成 | **基于**: specs/001-core-functionality/spec.md v0.2.0

---

## 1. 技术上下文总结

### 1.1 核心技术栈

| 组件 | 选型 | 理由 |
|------|------|------|
| **语言** | Go >= 1.21.0 | 项目宪法要求 |
| **Web 框架** | `net/http` (标准库) | 宪法 1.2 条：标准库优先 |
| **Binlog 解析** | `github.com/go-mysql-org/go-mysql` | spec.md 第10节参考资料 |
| **配置格式** | YAML | spec.md 3.1 节要求 |
| **输出格式** | Text / JSON / Markdown | spec.md 6 节要求 |

### 1.2 项目外部依赖

```go
// go.mod
module github.com/yourusername/GoBinlog

go 1.21

require (
    github.com/go-mysql-org/go-mysql v1.7.0
    gopkg.in/yaml.v3 v3.0.1
)
```

### 1.3 架构设计原则

| 原则 | 描述 |
|------|------|
| **简单性优先** | 仅实现 spec.md 明确要求的 4 大分析功能，不引入额外抽象 |
| **包内聚性** | 每个包职责单一明确：parser(解析) / analyzer(分析) / converter(转换) |
| **可测试性** | 核心逻辑通过接口隔离，支持使用真实 binlog 文件进行集成测试 |
| **错误透明** | 所有错误使用 `fmt.Errorf("...: %w", err)` 包装，保留原始错误链 |

---

## 2. "合宪性"审查

### 2.1 符合性检查表

| 宪法条款 | 符合性 | 具体体现 |
|---------|--------|----------|
| **第一条：简单性原则** | ✅ 完全符合 | - 仅实现 spec.md 要求的长事务、大事务、表统计、速度分析<br>- Web 使用 `net/http`，不引入 Gin/Echo<br>- 数据结构扁平，无过度抽象 |
| **第二条：测试先行铁律** | ✅ 完全符合 | - 所有功能从失败的测试开始<br>- 单元测试优先采用表格驱动风格<br>- 使用真实 binlog 文件进行集成测试，拒绝 Mocks |
| **第三条：明确性原则** | ✅ 完全符合 | - 所有错误显式处理并包装<br>- 依赖通过函数参数或结构体成员显式注入<br>- 无全局变量 |

### 2.2 具体合规措施

| 宪法原则 | 实施措施 |
|---------|---------|
| **1.1 YAGNI** | 功能清单严格对照 spec.md 第 2 节，不添加"可能有用"的功能 |
| **1.2 标准库优先** | Web 服务仅使用 `net/http`，Markdown 输出使用 `text/template` |
| **1.3 反过度工程** | Analyzer 直接返回结构体，不定义 ResultBuilder 等中间层 |
| **2.1 TDD 循环** | 每个包的开发流程：写测试 → 运行失败 → 实现功能 → 测试通过 → 重构 |
| **2.2 表格驱动** | 所有核心函数的单元测试采用 `[]struct{...}` 表格驱动模式 |
| **2.3 拒绝 Mocks** | 测试使用 `testdata/` 下的真实 binlog 文件 |
| **3.1 错误处理** | 所有错误返回使用 `fmt.Errorf("context: %w", err)` 格式 |
| **3.2 无全局变量** | 配置通过 `Config` 结构体显式传递，Parser 通过构造函数注入 |

---

## 3. 项目结构细化

### 3.1 完整目录结构

```
GoBinlog/
├── cmd/
│   ├── gobinlog/
│   │   └── main.go              # CLI 入口
│   └── gobinlogweb/
│       └── main.go              # Web Dashboard 入口
│
├── internal/
│   ├── parser/
│   │   ├── parser.go            # Parser 接口定义
│   │   ├── binlog_parser.go     # go-mysql 实现
│   │   ├── event.go             # Event 类型定义
│   │   ├── transaction.go       # Transaction 类型定义
│   │   └── parser_test.go       # 表格驱动测试
│   │
│   ├── analyzer/
│   │   ├── analyzer.go          # Analyzer 接口
│   │   ├── transaction.go       # 长事务/大事务检测
│   │   ├── table.go             # 表级统计
│   │   ├── speed.go             # 速度分析
│   │   ├── result.go            # AnalysisResult 定义
│   │   └── analyzer_test.go     # 表格驱动测试
│   │
│   ├── converter/
│   │   ├── converter.go         # Converter 接口
│   │   ├── text.go              # Text 格式实现
│   │   ├── json.go              # JSON 格式实现
│   │   ├── markdown.go          # Markdown 格式实现
│   │   └── converter_test.go    # 测试
│   │
│   ├── cli/
│   │   ├── cli.go               # CLI 结构
│   │   ├── command.go           # Command 接口
│   │   ├── flags.go             # 命令行参数解析
│   │   ├── cmd_analyze.go       # analyze 子命令实现
│   │   ├── cmd_serve.go         # serve 子命令实现
│   │   ├── cmd_version.go       # version 子命令实现
│   │   └── cli_test.go          # 测试
│   │
│   ├── config/
│   │   ├── config.go            # Config 结构定义
│   │   ├── loader.go            # 配置加载
│   │   ├── defaults.go          # 默认值
│   │   └── config_test.go       # 测试
│   │
│   └── web/
│       ├── server.go            # Server 结构
│       ├── handlers.go          # HTTP 处理器
│       ├── job.go               # 任务管理
│       └── server_test.go       # 测试
│
├── web/
│   ├── templates/
│   │   ├── index.html           # 上传页面
│   │   └── result.html          # 结果展示页
│   └── static/
│       ├── css/
│       └── js/
│
├── testdata/
│   └── binlog/
│       ├── small.binlog                    # 小文件测试
│       ├── with_long_transaction.binlog    # 长事务测试
│       ├── with_large_transaction.binlog   # 大事务测试
│       └── multiple_tables.binlog          # 多表测试
│
├── specs/001-core-functionality/
│   ├── spec.md                  # 功能规格
│   ├── api-sketch.md            # API 草图
│   └── plan.md                  # 本文档
│
├── spec.md                      # 总体规格
├── constitution.md              # 项目宪法
├── CLAUDE.md                    # AI 协作指令
├── Makefile                     # 构建脚本
├── go.mod
├── go.sum
└── README.md
```

### 3.2 包职责与依赖关系

#### 包职责矩阵

| 包 | 核心职责 | 输入 | 输出 |
|---|---------|------|------|
| `parser` | 解析 ROW 格式 binlog | `io.ReadSeeker` | `[]Event`, `[]Transaction` |
| `analyzer` | 执行 4 类分析检测 | `[]Event`, `[]Transaction` | `*AnalysisResult` |
| `converter` | 报告格式转换 | `*AnalysisResult` | `[]byte` |
| `config` | 配置管理 | 文件路径 / 命令行参数 | `*Config` |
| `cli` | CLI 接口 | 命令行参数 | 进程退出码 |
| `web` | HTTP 服务 | HTTP 请求 | HTTP 响应 |

#### 依赖关系图

```
┌─────────────────────────────────────────────────────────────┐
│                         cmd/                                 │
│  ┌──────────────┐              ┌──────────────┐             │
│  │  gobinlog    │              │ gobinlogweb  │             │
│  └──────┬───────┘              └──────┬───────┘             │
└─────────┼──────────────────────────────┼────────────────────┘
          │                              │
          ▼                              ▼
┌──────────────────────┐      ┌──────────────────────┐
│     internal/cli     │      │    internal/web      │
│  - 子命令路由         │      │  - HTTP 服务         │
│  - 参数解析           │      │  - 文件上传          │
└──────────┬───────────┘      └──────────┬───────────┘
           │                              │
           ▼                              │
┌──────────────────────┐                  │
│    internal/config   │                  │
│  - 配置加载           │                  │
│  - 参数合并           │                  │
└───────────────────────┘                  │
           │                              │
           ▼                              ▼
┌─────────────────────────────────────────────────────┐
│              internal/analyzer                       │
│  - DetectLongTransactions()                          │
│  - DetectLargeTransactions()                         │
│  - AnalyzePerTableStatistics()                       │
│  - AnalyzeSpeed()                                    │
└────────────────────────┬────────────────────────────┘
                         │
         ┌───────────────┴───────────────┐
         ▼                               ▼
┌──────────────────┐            ┌─────────────────┐
│ internal/parser  │            │internal/        │
│  - Parse()       │            │  converter      │
│  - ParseTx()     │            │  - Convert()    │
└──────────────────┘            └─────────────────┘
```

---

## 4. 核心数据结构

### 4.1 统一资源表示（Parser 层）

```go
// internal/parser/event.go

// EventType 定义 binlog 事件类型
type EventType int

const (
    QueryEvent    EventType = iota
    TableMapEvent
    WriteRowsEvent
    UpdateRowsEvent
    DeleteRowsEvent
    XIDEvent      // 事务提交
    BeginEvent    // 事务开始
    UnknownEvent
)

// Event 表示一个 binlog 事件
type Event struct {
    Position     uint64      // binlog 文件位置偏移
    Timestamp    time.Time   // 事件时间戳
    Type         EventType   // 事件类型
    Database     string      // 数据库名
    Table        string      // 表名
    RowsAffected uint64      // 影响行数
    Size         uint64      // 事件大小（字节）
}
```

```go
// internal/parser/transaction.go

// Transaction 表示一个完整的数据库事务
// 约束：仅包含在单个 binlog 文件内开始和结束的事务
type Transaction struct {
    BeginPosition uint64        // 事务开始位置
    EndPosition   uint64        // 事务结束位置
    BeginTime     time.Time     // 事务开始时间
    EndTime       time.Time     // 事务提交时间
    Events        []Event       // 事务内的事件列表
    TotalRows     uint64        // 事务影响的总行数
    TotalSize     uint64        // 事务占用的 binlog 总字节数
}

// Duration 返回事务持续时间
func (t *Transaction) Duration() time.Duration {
    return t.EndTime.Sub(t.BeginTime)
}
```

### 4.2 分析结果结构（Analyzer 层）

```go
// internal/analyzer/result.go

// AnalysisResult 是完整的分析结果
// 这是 analyzer 包对外输出的核心结构
type AnalysisResult struct {
    File         FileInfo            // 文件基础信息
    Transactions TransactionAnalysis // 事务分析结果
    Tables       []TableStatistic    // 表级统计
    Speed        SpeedAnalysis       // 速度分析
    Summary      Summary             // 汇总警告信息
}

// FileInfo 文件基础信息
type FileInfo struct {
    Path          string    // 文件路径
    Size          uint64    // 文件大小（字节）
    StartTime     time.Time // 第一个事件时间
    EndTime       time.Time // 最后一个事件时间
    EventCount    uint64    // 总事件数
    ServerVersion string    // MySQL 服务器版本
}

// TransactionAnalysis 事务分析结果
type TransactionAnalysis struct {
    LongTransactions  []LongTransaction  // 长事务列表
    LargeTransactions []LargeTransaction // 大事务列表
}

// LongTransaction 长事务信息
type LongTransaction struct {
    BeginPosition uint64        // 开始位置
    EndPosition   uint64        // 结束位置 (Stop Pos)
    Duration      time.Duration // 持续时间
    Rows          uint64        // 影响行数
    Size          uint64        // 占用字节数
    Table         string        // 关联表: database.table (操作类型)
}

// LargeTransaction 大事务信息
type LargeTransaction struct {
    BeginPosition uint64  // 开始位置
    EndPosition   uint64  // 结束位置 (Stop Pos)
    Rows          uint64  // 影响行数
    Size          uint64  // 占用字节数
    Reason        string  // 超标原因: "rows", "size", "both"
    Table         string  // 关联表: database.table (操作类型)
}

// TableStatistic 表级统计
type TableStatistic struct {
    Table      string // "database.table"
    TotalSize  uint64 // binlog 总字节数
    EventCount uint64 // 事件总数
    TotalRows  uint64 // 影响的总行数
}

// SpeedAnalysis 速度分析结果
type SpeedAnalysis struct {
    Overall   OverallSpeed   // 整体速度
    Segments  []SpeedSegment // 时间分段速度
    Peaks     []SpeedPeak    // 速度峰值
}

// OverallSpeed 整体速度统计
type OverallSpeed struct {
    BytesPerSecond  float64       // 平均字节/秒
    EventsPerSecond float64       // 平均事件/秒
    Duration        time.Duration // 总时长
}

// SpeedSegment 时间分段速度
type SpeedSegment struct {
    StartTime       time.Time     // 分段开始时间
    EndTime         time.Time     // 分段结束时间
    Duration        time.Duration // 持续时长
    TotalBytes      uint64        // 总字节数
    TotalEvents     int           // 总事件数
    BytesPerSecond  float64       // 该段平均字节/秒
    EventsPerSecond float64       // 该段平均事件/秒
    IsPeak          bool          // 是否为峰值段
}

// SpeedPeak 速度峰值
type SpeedPeak struct {
    Time            time.Time // 峰值时间
    BytesPerSecond  float64   // 字节/秒
    EventsPerSecond float64   // 事件/秒
    IsAnomaly       bool      // 是否为异常峰值
}

// Summary 汇总信息
type Summary struct {
    HasWarnings  bool     // 是否有警告项
    WarningCount int      // 警告总数
    Warnings     []string // 警告详情
}
```

### 4.3 配置结构（Config 层）

```go
// internal/config/config.go

// Config 是总配置结构
type Config struct {
    Thresholds ThresholdConfig `yaml:"thresholds"`
    Speed      SpeedConfig     `yaml:"speed"`
    Output     OutputConfig    `yaml:"output"`
    Web        WebConfig       `yaml:"web"`
}

// ThresholdConfig 阈值配置
type ThresholdConfig struct {
    LongTransaction    time.Duration `yaml:"longTransaction"`    // 如 60s
    LargeTransactionRows uint64      `yaml:"largeTransactionRows"` // 如 10000
    LargeTransactionSize uint64      `yaml:"largeTransactionSize"` // 如 10MB
}

// SpeedConfig 速度分析配置
type SpeedConfig struct {
    WindowSize    time.Duration `yaml:"windowSize"`    // 如 1m
    PeakThreshold float64       `yaml:"peakThreshold"` // 如 3.0
}

// OutputConfig 输出配置
type OutputConfig struct {
    Format string `yaml:"format"` // text, json, markdown
    Color  bool   `yaml:"color"`  // 是否彩色输出
}

// WebConfig Web 服务配置
type WebConfig struct {
    Port int    `yaml:"port"` // 如 8080
    Host string `yaml:"host"` // 如 "0.0.0.0"
}
```

---

## 5. 接口设计

### 5.1 Parser 接口

```go
// internal/parser/parser.go

package parser

import (
    "context"
    "io"
)

// Parser 定义 binlog 解析器接口
type Parser interface {
    // Parse 解析 binlog 文件，返回所有事件
    Parse(ctx context.Context, r io.ReadSeeker) ([]Event, error)

    // ParseTransactions 解析 binlog 文件，返回所有完整事务
    // 约束：仅返回在同一文件内开始和结束的事务
    ParseTransactions(ctx context.Context, r io.ReadSeeker) ([]Transaction, error)

    // GetServerVersion 返回 MySQL 服务器版本
    GetServerVersion() string
}

// NewParser 创建一个新的 binlog 解析器
func NewParser() Parser

// ParseError binlog 解析错误（带位置信息）
type ParseError struct {
    Position uint64
    Message  string
    Err      error
}

func (e *ParseError) Error() string
func (e *ParseError) Unwrap() error
```

### 5.2 Analyzer 接口

```go
// internal/analyzer/analyzer.go

package analyzer

import (
    "context"
    "time"
)

// Analyzer 定义分析器接口
type Analyzer interface {
    // Analyze 执行完整的分析
    Analyze(ctx context.Context, events []Event, transactions []Transaction) (*AnalysisResult, error)

    // DetectLongTransactions 检测长事务
    DetectLongTransactions(transactions []Transaction, threshold time.Duration) []LongTransaction

    // DetectLargeTransactions 检测大事务
    DetectLargeTransactions(transactions []Transaction, rowThreshold, sizeThreshold uint64) []LargeTransaction

    // AnalyzePerTableStatistics 表级统计
    AnalyzePerTableStatistics(events []Event) []TableStatistic

    // AnalyzeSpeed 速度分析
    AnalyzeSpeed(events []Event, windowSize time.Duration, peakThreshold float64) (*SpeedAnalysis, error)
}

// Config 分析器配置
type Config struct {
    LongTransactionThreshold time.Duration
    LargeTransactionRows     uint64
    LargeTransactionSize     uint64
    SpeedWindowSize          time.Duration
    SpeedPeakThreshold       float64
}

// NewAnalyzer 创建分析器
func NewAnalyzer(cfg Config) Analyzer
```

### 5.3 Converter 接口

```go
// internal/converter/converter.go

package converter

import "github.com/yourusername/GoBinlog/internal/analyzer"

// Format 输出格式
type Format string

const (
    FormatText     Format = "text"
    FormatJSON     Format = "json"
    FormatMarkdown Format = "markdown"
)

// Converter 报告转换器接口
type Converter interface {
    Convert(result *analyzer.AnalysisResult) ([]byte, error)
}

// NewConverter 创建对应格式的转换器
func NewConverter(format Format) (Converter, error)

// TextConverter 文本格式转换器
type TextConverter struct {
    ColorOutput bool
}

// JSONConverter JSON 格式转换器
type JSONConverter struct {
    Indent bool
}

// MarkdownConverter Markdown 格式转换器
type MarkdownConverter struct{}
```

### 5.4 Config 接口

```go
// internal/config/loader.go

package config

import (
    "time"
)

// Load 从指定路径加载配置文件
func Load(path string) (*Config, error)

// LoadDefault 加载默认配置文件 (~/.gobinlog.yaml)
// 如果文件不存在，返回默认配置
func LoadDefault() (*Config, error)

// Defaults 返回默认配置
func Defaults() *Config

// Flags 命令行标志结构
type Flags struct {
    File                      string
    Directory                 string
    Recursive                 bool
    LongTransactionThreshold  *time.Duration
    LargeTransactionRows      *uint64
    LargeTransactionSize      *uint64
    OutputFormat              string
    OutputPath                string
    ConfigPath                string
}

// MergeFlags 将命令行标志合并到配置中（命令行优先）
func (c *Config) MergeFlags(flags *Flags) *Config
```

---

## 6. 实施计划与优先级

### 6.1 开发阶段划分

#### 阶段 1：基础设施（第 1 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| 项目初始化 | 目录结构、go.mod | `make test` 通过 |
| Config 包 | 配置加载/合并 | 表格驱动测试覆盖 |
| Makefile | build/test/lint | 所有命令可执行 |

#### 阶段 2：解析层（第 2-3 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| Event/Transaction 类型 | 结构体定义 | 字段完整性检查 |
| Parser 接口实现 | go-mysql 集成 | 真实 binlog 文件解析成功 |
| Parser 测试 | 表格驱动测试 | 覆盖率 > 80% |

#### 阶段 3：分析层（第 4-5 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| 长事务检测 | DetectLongTransactions | 边界值测试通过 |
| 大事务检测 | DetectLargeTransactions | rows/size/both 场景覆盖 |
| 表级统计 | AnalyzePerTableStatistics | 多表聚合正确 |
| 速度分析 | AnalyzeSpeed | 整体/分段/峰值全部实现 |
| Analyzer 测试 | 表格驱动测试 | 覆盖率 > 80% |

#### 阶段 4：转换层（第 6 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| Text 格式 | 表格化输出 | 终端对齐正确 |
| JSON 格式 | 结构化输出 | 可反序列化验证 |
| Markdown 格式 | 文档输出 | 渲染正确 |
| Converter 测试 | 格式验证 | 输出符合 spec.md 第 6 节 |

#### 阶段 5：CLI 集成（第 7 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| 参数解析 | Flags 结构 | 所有 4.4 节参数支持 |
| 子命令实现 | analyze/serve/version | 功能正确 |
| 退出码语义 | 0/1/2 退出码 | 符合 spec.md 4.5 节 |

#### 阶段 6：Web Dashboard（第 8 周）

| 任务 | 交付物 | 验收标准 |
|------|--------|----------|
| HTTP 服务 | net/http 实现 | POST /api/upload 工作 |
| 文件上传 | multipart 处理 | 支持大文件 |
| 结果展示 | HTML 模板 | 可视化正确 |

### 6.2 TDD 实施策略

#### Red-Green-Refactor 循环

```
┌─────────┐     ┌─────────┐     ┌─────────────┐
│   Red   │────►│  Green  │────►│  Refactor   │
│ (写测试) │     │ (实现)   │     │  (重构)     │
└─────────┘     └─────────┘     └─────────────┘
    │               │                 │
    ▼               ▼                 ▼
 运行失败        测试通过          清理代码
```

#### 表格驱动测试模板

```go
func TestDetectLongTransactions(t *testing.T) {
    tests := []struct {
        name         string
        transactions []Transaction
        threshold    time.Duration
        want         []LongTransaction
    }{
        {
            name:         "no transactions",
            transactions: []Transaction{},
            threshold:    60 * time.Second,
            want:         nil,
        },
        {
            name: "one long transaction",
            transactions: []Transaction{
                {
                    BeginTime: time.Now().Add(-2 * time.Minute),
                    EndTime:   time.Now(),
                },
            },
            threshold: 60 * time.Second,
            want: []LongTransaction{
                {Duration: 2 * time.Minute},
            },
        },
        // 更多测试用例...
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            a := NewAnalyzer(Config{})
            got := a.DetectLongTransactions(tt.transactions, tt.threshold)

            if !reflect.DeepEqual(got, tt.want) {
                t.Errorf("got %v, want %v", got, tt.want)
            }
        })
    }
}
```

---

## 7. 关键技术决策与理由

| 决策 | 选择 | 理由 |
|------|------|------|
| **Web 框架** | `net/http` | 宪法 1.2 条要求，避免不必要的依赖 |
| **Binlog 库** | `go-mysql-org/go-mysql` | spec.md 第 10 节参考资料，社区活跃 |
| **配置格式** | YAML | 人类可读，支持注释，符合 spec.md |
| **测试数据** | 真实 binlog 文件 | 宪法 2.3 条：拒绝 Mocks，保证真实性 |
| **输出格式** | 三格式支持 | spec.md 要求，覆盖不同使用场景 |
| **事务范围** | 单文件内 | 简化实现，符合 spec.md 3.2 节约束 |
| **表名处理** | 原始输出 | 避免复杂性，符合 spec.md 3.2 节 |

---

## 8. 风险评估与缓解策略

| 风险 | 影响 | 概率 | 缓解策略 |
|------|------|------|----------|
| **go-mysql API 变更** | 解析失败 | 低 | 固定版本号，隔离 parser 包 |
| **大文件内存占用** | OOM | 中 | 流式解析，设置内存限制 |
| **损坏 binlog 处理** | 崩溃 | 中 | 明确错误位置，优雅降级 |
| **性能不达标** | 超时 | 低 | 基准测试，优化热点代码 |

---

## 9. 成功标准

### 9.1 功能完整性

- [ ] 长事务检测：正确识别超过阈值的事务
- [ ] 大事务检测：正确识别行数或大小超标的事务
- [ ] 表级统计：准确统计每个表的 binlog 生成量
- [ ] 速度分析：输出整体/分段/峰值速度数据
- [ ] 多格式输出：Text/JSON/Markdown 三种格式

### 9.2 质量指标

| 指标 | 目标 | 测量方法 |
|------|------|----------|
| 测试覆盖率 | > 80% | `go test -cover` |
| 性能 | 1GB < 30秒 | 基准测试 |
| 内存 | < 500MB | pprof |
| 代码审查 | 100% | 每次 commit |

### 9.3 合宪性验证

| 宪法条款 | 验证方法 |
|---------|----------|
| 第一条：简单性 | Code Review 检查过度抽象 |
| 第二条：测试先行 | 确认所有功能先有测试 |
| 第三条：明确性 | 检查错误处理和依赖注入 |

---

## 10. 参考资料

- [MySQL Binlog 官方文档](https://dev.mysql.com/doc/refman/8.0/en/binary-log.html)
- [go-mysql replication](https://github.com/go-mysql-org/go-mysql/tree/master/replication)
- [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- [Effective Go](https://go.dev/doc/effective_go)
