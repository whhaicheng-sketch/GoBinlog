# GoBinlog 包结构与 API 草图

## 1. 项目目录结构

```
GoBinlog/
├── cmd/
│   ├── GoBinlog/          # CLI 入口
│   └── GoBinlogWeb/       # Web Dashboard 入口
│
├── internal/
│   ├── parser/            # Binlog 解析与类型识别
│   ├── analyzer/          # 分析逻辑（长事务、大事务、表统计、速度分析）
│   ├── converter/         # 报告格式转换（Text/JSON/Markdown）
│   ├── cli/               # CLI 命令行接口
│   ├── config/            # 配置文件加载与管理
│   └── web/               # Web 服务处理器
│
├── web/
│   ├── templates/         # HTML 模板
│   └── static/            # 静态资源（CSS/JS）
│
├── specs/                 # 功能规格文档
│   └── 001-core-functionality/
│       └── api-sketch.md  # 本文档
│
├── spec.md                # 总体规格说明
├── constitution.md        # 项目开发宪法
└── CLAUDE.md              # AI 协作指令
```

## 2. 包职责划分

### 2.1 `internal/parser/` - Binlog 解析层

**职责**：负责读取和解析 MySQL ROW 格式的 Binlog 文件，提取原始事件数据。

**核心类型**：
```go
// Event 表示一个 binlog 事件
type Event struct {
    Position    uint64        // binlog 位置
    Timestamp   time.Time     // 事件时间戳
    EventType   EventType     // 事件类型
    Database    string        // 数据库名
    Table       string        // 表名
    RowsAffected uint64       // 影响行数
    Size        uint64        // 事件大小（字节）
    Data        []byte        // 原始数据
}

// EventType 枚举
type EventType int
const (
    QueryEvent    EventType = iota
    TableMapEvent
    WriteRowsEvent
    UpdateRowsEvent
    DeleteRowsEvent
    XIDEvent      // 事务提交
    BeginEvent    // 事务开始
)

// Transaction 表示一个完整的事务
type Transaction struct {
    BeginPosition uint64        // 开始位置
    EndPosition   uint64        // 结束位置
    BeginTime     time.Time     // 开始时间
    EndTime       time.Time     // 提交时间
    Events        []Event       // 事务内的事件列表
    TotalRows     uint64        // 总影响行数
    TotalSize     uint64        // 总大小
}
```

**核心接口**：
```go
// Parser binlog 解析器接口
type Parser interface {
    // Parse 解析 binlog 文件，返回所有事件
    Parse(ctx context.Context, r io.ReadSeeker) ([]Event, error)

    // ParseTransactions 解析 binlog 文件，返回所有完整事务
    // 仅返回在同一文件内开始和结束的事务
    ParseTransactions(ctx context.Context, r io.ReadSeeker) ([]Transaction, error)

    // GetServerVersion 返回 MySQL 服务器版本
    GetServerVersion() string
}

// NewParser 创建一个新的解析器
func NewParser(opts ...ParserOption) Parser
```

### 2.2 `internal/analyzer/` - 分析逻辑层

**职责**：基于解析出的事件和事务数据，执行各类分析检测。

**核心类型**：
```go
// AnalysisResult 分析结果总览
type AnalysisResult struct {
    File         FileInfo              // 文件信息
    Transactions TransactionAnalysis   // 事务分析
    Tables       []TableStatistic      // 表级统计
    Speed        SpeedAnalysis         // 速度分析
    Summary      Summary               // 汇总信息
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
    LongTransactions  []LongTransaction   // 长事务列表
    LargeTransactions []LargeTransaction  // 大事务列表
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
    Reason        string  // "rows" 或 "size" 或 "both"
    Table         string  // 关联表: database.table (操作类型)
}

// TableStatistic 表级统计
type TableStatistic struct {
    Table      string // "database.table"
    TotalSize  uint64
    EventCount uint64
    TotalRows  uint64
}

// SpeedAnalysis 速度分析结果
type SpeedAnalysis struct {
    Overall   OverallSpeed      // 整体速度
    Segments  []SpeedSegment    // 分段速度
    Peaks     []SpeedPeak       // 峰值信息
}

// OverallSpeed 整体速度统计
type OverallSpeed struct {
    BytesPerSecond  float64
    EventsPerSecond float64
    Duration        time.Duration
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
    Time            time.Time
    BytesPerSecond  float64
    EventsPerSecond float64
    IsAnomaly       bool
}

// Summary 汇总信息
type Summary struct {
    HasWarnings   bool
    WarningCount  int
    Warnings      []string
}
```

**核心接口**：
```go
// Analyzer 分析器接口
type Analyzer interface {
    // Analyze 执行完整的分析
    Analyze(ctx context.Context, events []Event, transactions []Transaction) (*AnalysisResult, error)

    // DetectLongTransactions 检测长事务
    DetectLongTransactions(transactions []Transaction, threshold time.Duration) []LongTransaction

    // DetectLargeTransactions 检测大事务
    DetectLargeTransactions(transactions []Transaction, rowThreshold uint64, sizeThreshold uint64) []LargeTransaction

    // AnalyzePerTableStatistics 表级统计
    AnalyzePerTableStatistics(events []Event) []TableStatistic

    // AnalyzeSpeed 速度分析
    AnalyzeSpeed(events []Event, windowSize time.Duration, peakThreshold float64) (*SpeedAnalysis, error)
}

// Config 分析器配置
type Config struct {
    LongTransactionThreshold   time.Duration
    LargeTransactionRows       uint64
    LargeTransactionSize       uint64
    SpeedWindowSize            time.Duration
    SpeedPeakThreshold         float64
}

// NewAnalyzer 创建分析器
func NewAnalyzer(cfg Config) Analyzer
```

### 2.3 `internal/converter/` - 报告格式转换层

**职责**：将分析结果转换为不同格式的报告输出。

**核心接口**：
```go
// Converter 报告转换器接口
type Converter interface {
    // Convert 转换分析结果为字节输出
    Convert(result *analyzer.AnalysisResult) ([]byte, error)
}

// Format 输出格式枚举
type Format string

const (
    FormatText     Format = "text"
    FormatJSON     Format = "json"
    FormatMarkdown Format = "markdown"
)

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

### 2.4 `internal/config/` - 配置管理层

**职责**：加载和管理配置，支持命令行参数和配置文件。

**核心类型**：
```go
// Config 总配置结构
type Config struct {
    Thresholds   ThresholdConfig   `yaml:"thresholds"`
    Speed        SpeedConfig       `yaml:"speed"`
    Output       OutputConfig      `yaml:"output"`
    Web          WebConfig         `yaml:"web"`
}

// ThresholdConfig 阈值配置
type ThresholdConfig struct {
    LongTransaction   time.Duration `yaml:"longTransaction"`
    LargeTransactionRows uint64     `yaml:"largeTransactionRows"`
    LargeTransactionSize uint64     `yaml:"largeTransactionSize"`
}

// SpeedConfig 速度分析配置
type SpeedConfig struct {
    WindowSize    time.Duration `yaml:"windowSize"`
    PeakThreshold float64       `yaml:"peakThreshold"`
}

// OutputConfig 输出配置
type OutputConfig struct {
    Format string `yaml:"format"`
    Color  bool   `yaml:"color"`
}

// WebConfig Web服务配置
type WebConfig struct {
    Port int    `yaml:"port"`
    Host string `yaml:"host"`
}
```

**核心接口**：
```go
// Load 从路径加载配置文件
func Load(path string) (*Config, error)

// LoadDefault 加载默认配置 (~/.gobinlog.yaml)
func LoadDefault() (*Config, error)

// MergeFlags 将命令行标志合并到配置中
func (c *Config) MergeFlags(flags *Flags) *Config

// Defaults 返回默认配置
func Defaults() *Config
```

### 2.5 `internal/cli/` - 命令行接口层

**职责**：处理命令行参数解析、子命令路由、用户交互。

**核心类型**：
```go
// CLI 命令行接口
type CLI struct {
    config *config.Config
    stdout io.Writer
    stderr io.Writer
}

// Command 可执行的命令
type Command interface {
    Run(ctx context.Context, args []string) error
    Name() string
    Description() string
}

// Subcommands 注册的子命令
type Subcommands map[string]Command

// NewCLI 创建 CLI 实例
func NewCLI(cfg *config.Config, stdout, stderr io.Writer) *CLI

// RegisterCommand 注册子命令
func (c *CLI) RegisterCommand(cmd Command)

// Run 执行 CLI
func (c *CLI) Run(ctx context.Context, args []string) error

// Flags 命令行标志
type Flags struct {
    File                      string
    Directory                 string
    Recursive                 bool
    LongTransactionThreshold  time.Duration
    LargeTransactionRows      uint64
    LargeTransactionSize      uint64
    OutputFormat              string
    OutputPath                string
    ConfigPath                string
}

// ParseFlags 解析命令行标志
func ParseFlags(args []string) (*Flags, error)
```

### 2.6 `internal/web/` - Web 服务层

**职责**：提供 HTTP 接口和文件上传处理。支持批量上传和两阶段上传流程。

**核心类型**：
```go
// Server Web 服务器
type Server struct {
    config     *config.Config
    analyzer   analyzer.Analyzer
    converter  converter.Converter
    uploadDir  string
}

// NewServer 创建 Web 服务器
func NewServer(cfg *config.Config, analyzer analyzer.Analyzer) *Server

// ListenAndServe 启动服务
func (s *Server) ListenAndServe(ctx context.Context) error

// JobID 分析任务 ID
type JobID string

// JobStatus 任务状态
type JobStatus string

const (
    StatusPending   JobStatus = "pending"
    StatusUploading JobStatus = "uploading"
    StatusUploaded  JobStatus = "uploaded"
    StatusRunning   JobStatus = "running"
    StatusCompleted JobStatus = "completed"
    StatusFailed    JobStatus = "failed"
)

// Job 分析任务
type Job struct {
    ID        JobID
    Filename  string
    Status    JobStatus
    Result    *analyzer.AnalysisResult
    Error     error
    CreatedAt time.Time
    UpdatedAt time.Time
}

// FileQueueItem 文件队列项
type FileQueueItem struct {
    ID       string    // 唯一标识
    File     *File     // 文件对象
    Status   JobStatus // 上传状态
    Progress int       // 上传进度百分比
    Error    string    // 错误信息
}
```

**HTTP 处理器签名**：
```go
// HandleUpload 处理文件上传（单文件或批量）
func (s *Server) HandleUpload(w http.ResponseWriter, r *http.Request)

// HandleResult 获取分析结果
func (s *Server) HandleResult(w http.ResponseWriter, r *http.Request)

// HandleIndex 首页（带批量上传界面）
func (s *Server) HandleIndex(w http.ResponseWriter, r *http.Request)
```

**两阶段上传流程**：
1. **阶段1 - Upload All**: 用户选择多个文件，点击"Upload All"上传所有文件到服务器
2. **阶段2 - Analyze All**: 上传完成后，按钮变为"Analyze All"，点击后开始分析所有文件
3. **文件队列管理**: 使用 FileQueueItem 跟踪每个文件的状态（pending → uploading → uploaded → analyzing → completed/failed）

## 3. 包依赖关系

```
┌─────────────────────────────────────────────────────────────┐
│                         cmd/GoBinlog                         │
│                         cmd/GoBinlogWeb                      │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                      internal/cli                           │
│                      internal/web                           │
└─────────────────────────────────────────────────────────────┘
         │                              │
         ▼                              ▼
┌──────────────────────┐    ┌──────────────────────────────────┐
│  internal/config     │    │  internal/analyzer               │
└──────────────────────┘    └──────────────────────────────────┘
                                       │
                         ┌─────────────┴─────────────┐
                         ▼                           ▼
                ┌──────────────────┐        ┌─────────────────┐
                │ internal/parser  │        │internal/converter│
                └──────────────────┘        └─────────────────┘
```

## 4. 数据流

```
Binlog File
    │
    ▼
┌─────────────────┐
│  parser.Parser  │ ──► []Event, []Transaction
└─────────────────┘
                      │
                      ▼
              ┌──────────────────┐
              │ analyzer.Analyzer│ ──► *AnalysisResult
              └──────────────────┘
                           │
                           ▼
              ┌────────────────────┐
              │ converter.Converter│ ──► []byte (报告)
              └────────────────────┘
```

## 5. 开发顺序建议

1. **Phase 1**: `internal/config` → 配置管理基础
2. **Phase 2**: `internal/parser` → Binlog 解析核心
3. **Phase 3**: `internal/analyzer` → 分析逻辑
4. **Phase 4**: `internal/converter` → 报告生成
5. **Phase 5**: `internal/cli` → CLI 集成
6. **Phase 6**: `internal/web` → Web Dashboard
