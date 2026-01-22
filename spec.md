# GoBinlog 工具规格说明 (Specification)

## 1. 项目概述

GoBinlog 是一个 MySQL Binlog 分析工具，用于解析和分析 ROW 格式的 Binlog 文件，帮助 DBA 和开发人员识别潜在的性能问题和异常事务。

### 1.1 核心功能

1. **长事务检测**：识别本 binlog 中长期未提交的事务
2. **大事务检测**：识别本 binlog中的大事务
3. **表级统计**：统计每个表生成了多少 binlog
4. **速度分析**：分析本 binlog 的生成速度

### 1.2 使用场景

- **临时排查**：手动分析特定 binlog 文件
- **定期巡检**：批量分析多个 binlog 文件
- **可视化展示**：通过 Web Dashboard 展示分析结果

---

## 2. 功能规格

### 2.1 长事务检测 (Long Transaction Detection)

**定义**：从事务开始（BEGIN）到提交（COMMIT）的时间跨度超过配置阈值的事务。

**实现要点**：
- 通过 ROW 格式 binlog 的事务事件时间戳计算持续时间
- 可配置的时间阈值（默认：60秒）
- 输出：事务的起始位置、持续时间、影响行数

### 2.2 大事务检测 (Large Transaction Detection)

**定义**：满足以下任一条件的事务即判定为大事务：
1. 事务影响的总行数超过配置阈值（默认：10,000行）
2. 事务生成的 binlog 字节数超过配置阈值（默认：10MB）

**实现要点**：
- 统计事务内所有行事件的数量
- 计算事务占用的 binlog 字节数
- 两个阈值独立配置，任一超标即告警

### 2.3 表级统计 (Per-Table Statistics)

**统计内容**：
- 每个表（`db.table`）生成的 binlog 总字节数
- 每个表的事件数量
- 每个表影响的总行数

**实现要点**：
- 使用原始表名（`database.table` 格式）
- 按字节数降序排列

### 2.4 速度分析 (Generation Speed Analysis)

**分析维度**：
1. **整体平均速度**：binlog 文件开始时间到结束时间的平均生成速率
2. **时间分段速度**：按固定时间窗口（默认：1分钟）统计速度波动
3. **峰值检测**：识别速度突变时段，检测异常峰值

**输出内容**：
- 整体：平均字节数/秒、平均事件数/秒
- 分段：每分钟的速度曲线
- 峰值：Top N 峰值时段及其速度值

---

## 3. 技术规格

### 3.1 技术栈

| 项目 | 选型 |
|------|------|
| 语言 | Go >= 1.21 |
| Binlog 格式 | ROW 格式 |
| Web 框架 | `net/http` (标准库) |
| 配置格式 | YAML |

### 3.2 设计约束

1. **仅支持 ROW 格式**：不处理 STATEMENT 和 MIXED 格式
2. **单文件事务范围**：仅识别单个 binlog 文件内完整的事务，不支持跨文件事务追踪
3. **表名原始输出**：直接使用 binlog 中的 `database.table` 格式

---

## 4. CLI 接口规格

### 4.1 命令名称

`gobinlog` - 描述性强，语义明确

### 4.2 命令结构

```
gobinlog <command> [flags]
```

### 4.3 子命令

| 子命令 | 功能 |
|--------|------|
| `analyze` | 分析 binlog 文件 |
| `serve` | 启动 Web Dashboard |
| `version` | 显示版本信息 |

### 4.4 核心参数

```
# 文件指定
-f, --file string        # 单个 binlog 文件路径
-d, --directory string   # 批量处理：指定目录
-r, --recursive          # 递归处理子目录

# 阈值配置
--long-transaction-threshold duration   # 长事务时间阈值 (默认 60s)
--large-transaction-rows uint           # 大事务行数阈值 (默认 10000)
--large-transaction-size string         # 大事务大小阈值 (默认 10MB)

# 输出格式
--output-format string   # 输出格式: text|json|markdown (默认 text)
-o, --output string      # 输出文件路径 (默认 stdout)

# 配置文件
-c, --config string      # 配置文件路径 (默认: ~/.gobinlog.yaml)
```

### 4.5 退出码

| 退出码 | 含义 |
|--------|------|
| 0 | 正常完成，无告警 |
| 1 | 发生错误 |
| 2 | 正常完成，但检测到告警项 |

---

## 5. 配置文件规格

### 5.1 配置文件路径

- 默认路径：`~/.gobinlog.yaml`
- 可通过 `-c` 参数指定

### 5.2 配置项

```yaml
# 阈值配置
thresholds:
  longTransaction: 60s          # 长事务时间阈值
  largeTransactionRows: 10000   # 大事务行数阈值
  largeTransactionSize: 10MB    # 大事务大小阈值

# 速度分析配置
speed:
  windowSize: 1m                # 时间分段窗口大小
  peakThreshold: 3.0            # 峰值检测倍数（相对平均值的倍数）

# 输出配置
output:
  format: text                  # 默认输出格式
  color: true                   # 终端彩色输出

# Web服务配置
web:
  port: 8080                    # 监听端口
  host: "0.0.0.0"               # 监听地址
```

---

## 6. 输出格式规格

### 6.1 文本格式 (Text)

```
GoBinlog Analysis Report
========================

File: mysql-bin.000123
Size: 256.5 MB
Time Range: 2024-01-15 10:00:00 - 2024-01-15 11:30:00 (1h30m)

1. Long Transactions (Threshold: 60s)
   WARNING: Found 2 long transactions
   ┌──────────────┬─────────────┬─────────┬──────────┐
   │ Start Pos    │ Duration    │ Rows    │ Size     │
   ├──────────────┼─────────────┼─────────┼──────────┤
   │ 12345678     │ 2m15s       │ 5,432   │ 1.2MB    │
   │ 87654321     │ 5m30s       │ 12,345  │ 2.8MB    │
   └──────────────┴─────────────┴─────────┴──────────┘

2. Large Transactions (Rows > 10000 OR Size > 10MB)
   WARNING: Found 3 large transactions
   ...

3. Per-Table Statistics
   ┌─────────────────────┬──────────┬─────────┬──────────┐
   │ Table               │ Size     │ Events  │ Rows     │
   ├─────────────────────┼──────────┼─────────┼──────────┤
   │ db1.orders          │ 125.6MB  │ 45,678  │ 1,234,567│
   │ db1.order_items     │ 89.3MB   │ 34,567  │ 890,123  │
   └─────────────────────┴──────────┴─────────┴──────────┘

4. Generation Speed
   Overall: 47.5 KB/s, 8.4 events/s
   Peak: 234.5 KB/s at 10:15:00
```

### 6.2 JSON 格式

```json
{
  "file": "mysql-bin.000123",
  "size": 256500000,
  "timeRange": {
    "start": "2024-01-15T10:00:00Z",
    "end": "2024-01-15T11:30:00Z"
  },
  "longTransactions": [
    {
      "startPos": 12345678,
      "duration": "2m15s",
      "rows": 5432,
      "size": 1200000
    }
  ],
  "largeTransactions": [...],
  "perTableStats": [...],
  "speed": {
    "overall": {
      "bytesPerSecond": 47500,
      "eventsPerSecond": 8.4
    },
    "segments": [...],
    "peaks": [...]
  },
  "summary": {
    "hasWarnings": true,
    "warningCount": 5
  }
}
```

### 6.3 Markdown 格式

```markdown
# GoBinlog Analysis Report

**File**: mysql-bin.000123
**Size**: 256.5 MB
**Time Range**: 2024-01-15 10:00:00 - 2024-01-15 11:30:00 (1h30m)

## 1. Long Transactions

⚠️ **WARNING**: Found 2 long transactions (Threshold: 60s)

| Start Pos | Duration | Rows | Size |
|-----------|----------|------|------|
| 12345678 | 2m15s | 5,432 | 1.2MB |
...
```

---

## 7. Web Dashboard 规格

### 7.1 功能

- 上传 binlog 文件进行分析
- 可视化展示分析结果
- 支持下载分析报告（多格式）

### 7.2 页面结构

```
/
├── /          # 上传页面
├── /analyze   # 分析结果展示页
└── /api       # REST API
    ├── POST /api/upload     # 上传文件
    └── GET  /api/result/:id # 获取分析结果
```

### 7.3 API 规格

**POST /api/upload**
```
Request: multipart/form-data, file字段
Response: {"id": "uuid", "filename": "..."}
```

**GET /api/result/:id**
```
Response: JSON格式的分析结果
```

---

## 8. 开发里程碑

### Phase 1: 核心解析 (CLI)
- [ ] Binlog 文件解析 (ROW 格式)
- [ ] 长事务检测
- [ ] 大事务检测
- [ ] 表级统计
- [ ] 速度分析
- [ ] 多格式输出

### Phase 2: 批量处理
- [ ] 目录批量处理
- [ ] 递归扫描
- [ ] 汇总报告

### Phase 3: Web Dashboard
- [ ] 文件上传接口
- [ ] 分析结果可视化
- [ ] 报告下载

---

## 9. 非功能需求

### 9.1 性能

- 单个 1GB binlog 文件分析时间 < 30秒
- 内存占用 < 500MB

### 9.2 可靠性

- 所有错误必须被显式处理
- 损坏的 binlog 文件应给出明确的错误信息
- 支持中断恢复（可选）

### 9.3 可维护性

- 代码遵循 Go 标准项目布局
- 核心逻辑单元测试覆盖率 > 80%
- 使用表格驱动测试

---

## 10. 参考资料

- [MySQL Binlog 官方文档](https://dev.mysql.com/doc/refman/8.0/en/binary-log.html)
- [Go replication package](https://github.com/go-mysql-org/go-mysql)
- [Binlog Event Types](https://dev.mysql.com/doc/dev/mysql-server/latest/PAGE_PROTOCOL_RPL_EVENTS.html)
