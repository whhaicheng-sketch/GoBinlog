# GoBinlog 工具规格说明 (Specification)

## 1. 项目概述

GoBinlog 是一个 MySQL Binlog 分析工具，用于解析和分析 ROW 格式的 Binlog 文件，帮助 DBA 和开发人员识别潜在的性能问题和异常事务。

### 1.1 核心功能

1. **长事务检测**：识别本 binlog 中长期未提交的事务
2. **大事务检测**：识别本 binlog 中的大事务（支持 rows/size/both 三种类型）
3. **表级统计**：统计每个表生成了多少 binlog
4. **速度分析**：分析本 binlog 的生成速度
5. **阈值显示**：在报告中显示检测阈值参数

### 1.2 使用场景

- **临时排查**：手动分析特定 binlog 文件
- **定期巡检**：批量分析多个 binlog 文件
- **可视化展示**：通过 Web Dashboard 展示分析结果
- **故障容忍**：支持分析活跃/incomplete binlog 文件

---

## 2. 功能规格

### 2.1 长事务检测 (Long Transaction Detection)

**定义**：从事务开始到提交的时间跨度超过配置阈值的事务。

**检测方法**：
- 通过测量**事务间的时间间隔**来推断事务时长
- 如果事务A的GTID到事务B的GTID之间间隔很大，说明事务A执行了很久
- Duration = 下一个事务的BeginTime - 当前事务的BeginTime

**实现要点**：
- 可配置的时间阈值（默认：60秒）
- 输出：事务的起始位置、持续时间、影响行数

**已知限制**：
- MySQL binlog 中，同一事务内的所有事件都使用相同的提交时间戳
- 因此无法直接从事务内部计算执行时长
- 需要在长事务前后都有其他事务作为参考点才能准确检测

### 2.2 大事务检测 (Large Transaction Detection)

**定义**：满足以下任一条件的事务即判定为大事务：
1. 事务影响的总行数超过配置阈值（默认：10,000行）
2. 事务生成的 binlog 字节数超过配置阈值（默认：10MB）

**Reason 类型**：

| Reason | 触发条件 | 示例 |
|--------|----------|------|
| **rows** | Rows > 10000 且 Size ≤ 10MB | 15000 行小数据事务 |
| **size** | Rows ≤ 10000 且 Size > 10MB | 2000 行大数据事务 |
| **both** | Rows > 10000 且 Size > 10MB | 20000 行 x 1KB 数据事务 |

**实现要点**：
- 通过统计 ROWS_EVENT 的数量来估算影响行数
- 每个 ROWS_EVENT 通常包含 1 行数据
- 计算事务占用的 binlog 字节数
- 两个阈值独立配置，任一超标即告警

### 2.3 表级统计 (Per-Table Statistics)

**统计内容**：
- 每个表（`db.table`）生成的 binlog 总字节数
- 每个表的事件数量
- 每个表影响的总行数

**实现要点**：
- 使用原始表名（`database.table` 格式）
- 按 binlog 大小降序排列

### 2.4 速度分析 (Generation Speed Analysis)

**分析维度**：
1. **整体平均速度**：binlog 文件开始时间到结束时间的平均生成速率
2. **时间分段速度**：按自适应时间窗口（固定聚合20段）统计速度波动
3. **峰值检测**：识别速度突变时段，检测异常峰值

**输出内容**：
- 整体：平均字节数/秒、平均事件数/秒
- 分段：每段的时间范围、时长、总量、速度曲线，峰值段用 `*` 标记
- 峰值：Top N 峰值时段及其速度值

**自适应窗口策略**：
- 无论时间跨度多长，固定聚合为约20段
- 窗口大小 = 总时长 / 20
- 例如：6分钟数据 → 每段约18秒；1天数据 → 每段约72秒

### 2.5 阈值显示

**实现方式**：在报告中显示当前使用的检测阈值参数。

**示例输出**：
```
1. Long Transactions   OK: No long transactions found (threshold: 1m0s)
2. Large Transactions   OK: No large transactions found (threshold: >10.0K rows or >10.0 MB)
```

### 2.6 指标详解 (Metric Explanations)

#### 2.6.1 事务相关指标 (Transaction Metrics)

| 指标 | 含义 | 说明 |
|------|------|------|
| **Start Pos / BeginPosition** | 事务起始位置 | 在 binlog 文件中的字节偏移量，可用于 `mysqlbinlog --start-position` |
| **Duration** | 持续时间 | 从事务开始到下一个事务开始的时间间隔，用于识别长事务 |
| **Rows** | 影响行数 | 事务中 ROWS_EVENT 的数量，估算影响的数据行数 |
| **Size** | 事务大小 | 事务在 binlog 中占用的总字节数 |
| **Table** | 关联表 | 事务中操作最多的表，格式：`database.table (操作类型)` |
| **Operation Type** | 操作类型 | INSERT/UPDATE/DELETE，事务中对该表的主要操作类型 |
| **Reason** | 触发原因 | 大事务判定原因：`rows`(行数超标)/`size`(大小超标)/`both`(两者都超标) |

**关于 Table 列的说明**：
- 当一个事务涉及多个表时，显示操作次数最多的表
- 操作类型显示该表的主要 DML 类型
- 示例：`sbtest.sbtest1 (INSERT)` 表示该事务主要对 sbtest.sbtest1 表执行插入操作

#### 2.6.2 表级统计指标 (Per-Table Statistics)

| 指标 | 含义 | 说明 |
|------|------|------|
| **Table** | 表名 | `database.table` 格式，与 MySQL 中的一致 |
| **Size** | Binlog 大小 | 该表生成的 binlog 总字节数，反映表的写操作规模 |
| **Events** | 事件数量 | 该表相关的事件总数，包括 TABLE_MAP_EVENT 和 ROWS_EVENT |
| **Rows** | 影响行数 | 该表被影响的总行数估算 |

**使用场景**：
- 识别写操作最频繁的表（Size 最大）
- 排查哪些表是 binlog 增长的主要贡献者
- 评估表级别的数据变更压力

#### 2.6.3 生成速度指标 (Generation Speed)

| 指标 | 含义 | 说明 |
|------|------|------|
| **Overall** | 整体平均速度 | 从 binlog 开始到结束的平均生成速率 |
| **Min** | 最小速度 | 时间分段中的最低速度，用于识别低谷期 |
| **Max** | 最大速度 | 时间分段中的最高速度，用于识别高峰期 |
| **Peak** | 峰值时刻 | 速度最高的具体时间点，便于关联业务事件 |
| **Time Range** | 时间范围 | 每个时间段的起始和结束时间 |
| **Duration** | 持续时长 | 每个时间段的实际持续时间 |
| **Total** | 总数据量 | 每个时间段内的总字节数 |
| **Time Segments** | 时间分段 | 按自适应窗口统计的速度曲线，固定约20段 |
| `*` | 峰值标记 | 标记为峰值的段（速度超过平均值×阈值） |

**速度分析的应用**：
- **Overall**：评估系统整体负载水平
- **Min/Max**：识别性能波动范围，类似 Linux 负载的 1/5/15 分钟指标
- **Time Segments**：观察 binlog 生成的时间分布趋势，发现规律性峰值
- **Duration + Total**：了解每个时间段的数据量分布，定位批量任务
- `*` **标记**：快速识别异常高峰时段

**示例分析**：
```
Overall: 47.5 KB/s, 8.4 events/s    # 平均速度，反映基线负载
Min: 5.2 KB/s, 1.5 events/s        # 最低点，可能是空闲时段
Max: 234.5 KB/s, 45.2 events/s     # 最高点，可能存在批量任务
Peak: 234.5 KB/s at 10:15:00       # 精确定位峰值时间

Time Segments:
┌─────────────────────┬──────────┬─────────┬──────────┬───────────┐
│ Time Range          │ Duration │ Total   │ Bytes/s  │ Events/s  │
├─────────────────────┼──────────┼─────────┼──────────┼───────────┤
│ 10:14:30 - 10:15:00 │   30.2s  │  6.8 MB │  230.5 KB│   45.2    │*  ← 峰值段
│ 10:15:00 - 10:15:30 │   30.0s  │  1.2 MB │   41.2 KB│    8.1    │
└─────────────────────┴──────────┴─────────┴──────────┴───────────┘
```

---

## 3. 技术规格

### 3.1 技术栈

| 项目 | 选型 |
|------|------|
| 语言 | Go >= 1.21 |
| Binlog 格式 | ROW 格式 |
| Web 框架 | `net/http` (标准库) |
| 配置格式 | YAML |
| 解析器 | 自定义 SimpleParser (不依赖 go-mysql) |

### 3.2 设计约束

1. **仅支持 ROW 格式**：不处理 STATEMENT 和 MIXED 格式
2. **单文件事务范围**：仅识别单个 binlog 文件内完整的事务，不支持跨文件事务追踪
3. **表名原始输出**：直接使用 binlog 中的 `database.table` 格式
4. **自定义解析器**：使用 SimpleParser 而非 go-mysql 库，以支持活跃/incomplete binlog 文件解析

### 3.3 架构设计

```
GoBinlog
├── cmd/gobinlog/          # CLI 入口
├── internal/
│   ├── parser/            # Binlog 解析
│   │   ├── parser.go      # Parser 接口和 go-mysql 实现
│   │   └── simple_parser.go # 自定义解析器实现
│   ├── analyzer/          # 分析逻辑
│   ├── converter/         # 报告转换
│   ├── cli/               # CLI 命令处理
│   ├── config/            # 配置管理
│   └── web/               # Web 服务
└── docs/
    ├── binlog_event_spec.md  # Binlog 事件格式规范
    └── test_cases.md         # 测试用例文档
```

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

# 故障容忍模式
--fault-tolerant         # 启用故障容忍模式，支持分析活跃/incomplete binlog 文件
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
  port: 9000                    # 监听端口
  host: "0.0.0.0"               # 监听地址
```

---

## 6. 输出格式规格

### 6.1 文本格式 (Text)

```
GoBinlog Analysis Report
============================================================

File: mysql-bin.000123
Size: 256.5 MB
Time Range: 2024-01-15 10:00:00 - 2024-01-15 11:30:00 (1h30m)

1. Long Transactions   OK: No long transactions found (threshold: 1m0s)

2. Large Transactions   WARNING: Found 3 large transactions
   ┌──────────────┬─────────┬──────────┬────────┬────────────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │ Table           │
   ├──────────────┼─────────┼──────────┼────────┼────────────────┤
   │ 87654321     │ 25000   │ 28.5 MB  │ both   │ db.orders (INS) │
   │ 12345678     │ 15000   │ 1.5 MB   │ rows   │ db.items (UPD)  │
   │ 23456789     │ 2000    │ 12.0 MB  │ size   │ db.logs (INS)   │
   └──────────────┴─────────┴──────────┴────────┴────────────────┘

3. Per-Table Statistics
   ┌─────────────────────┬──────────┬─────────┬──────────┐
   │ Table               │ Size     │ Events  │ Rows     │
   ├─────────────────────┼──────────┼─────────┼──────────┤
   │ db1.orders          │ 125.6MB  │ 45,678  │ 1,234,567│
   │ db1.order_items     │ 89.3MB   │ 34,567  │ 890,123  │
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

### 6.2 JSON 格式

```json
{
  "file": "mysql-bin.000123",
  "size": 256500000,
  "timeRange": {
    "start": "2024-01-15T10:00:00Z",
    "end": "2024-01-15T11:30:00Z"
  },
  "transactions": {
    "longTransactionThreshold": 60000000000,
    "largeTxRowsThreshold": 10000,
    "largeTxSizeThreshold": 10485760,
    "longTransactions": [
      {
        "beginPosition": 12345678,
        "duration": "2m15s",
        "rows": 5432,
        "size": 1200000,
        "tableName": "db.orders",
        "operationType": "INSERT"
      }
    ],
    "largeTransactions": [
      {
        "beginPosition": 87654321,
        "rows": 25000,
        "size": 28500000,
        "reason": "both",
        "tableName": "db.orders",
        "operationType": "INSERT"
      }
    ]
  },
  "tables": [...],
  "speed": {
    "overall": {
      "bytesPerSecond": 47623.5,
      "eventsPerSecond": 8.4,
      "duration": "1h30m0s",
      "minBytesPerSec": 5200.0,
      "maxBytesPerSec": 234500.0,
      "minEventsPerSec": 1.5,
      "maxEventsPerSec": 45.2
    },
    "segments": [...],
    "peaks": [...]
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

✅ OK: No long transactions found (threshold: 1m0s)

## 2. Large Transactions

⚠️ **WARNING**: Found **3** large transaction(s) (threshold: >10.0K rows or >10.0 MB)

| Start Pos | Rows | Size | Reason | Table |
|-----------|------|------|--------|-------|
| 87654321 | 25.0K | 28.5 MB | **both** | db.orders (INSERT) |
| 12345678 | 15.0K | 1.5 MB | **rows** | db.items (UPDATE) |
| 23456789 | 2.0K | 12.0 MB | **size** | db.logs (INSERT) |

## 3. Per-Table Statistics

| Table | Size | Events | Rows |
|-------|------|--------|------|
| db1.orders | 125.6 MB | 45,678 | 1,234,567 |
| db1.order_items | 89.3 MB | 34,567 | 890,123 |

## 4. Generation Speed

- **Overall**: 47.5 KB/s, 8.4 events/s
- **Min**: 5.2 KB/s, 1.5 events/s
- **Max**: 234.5 KB/s, 45.2 events/s
- **Peak**: 234.5 KB/s at 10:15:00

### Time Segments

| Time Range | Duration | Total | Bytes/s | Events/s |
|------------|----------|-------|---------|----------|
| 10:00:00 - 10:02:00 | 2m0s | 5.4 MB | 45.2 KB | 8.5 |
| 10:02:00 - 10:04:00 | 2m0s | 6.2 MB | 52.1 KB | 12.3 |
| 10:04:00 - 10:06:00 | 2m0s | 4.6 MB | 38.7 KB | 6.2 |
```

---

## 7. Web Dashboard 规格

### 7.1 功能

- 上传 binlog 文件进行分析（支持单文件和批量上传）
- 两阶段上传流程：Upload All → Analyze All
- 可视化展示分析结果
- 支持下载分析报告（多格式）

### 7.2 页面结构

```
/
├── /          # 上传页面（支持多文件选择）
├── /health    # 健康检查
├── /upload    # 文件上传接口
└── /jobs/     # 查询分析结果
    └── /{id}   # 获取指定任务结果
```

### 7.3 两阶段上传流程

**阶段1 - Upload All（上传所有文件）**:
1. 用户在界面上选择一个或多个 binlog 文件
2. 点击"Upload All (N files)"按钮
3. 文件被逐个上传到服务器，显示上传进度
4. 每个文件状态：pending → uploading → uploaded

**阶段2 - Analyze All（分析所有文件）**:
1. 所有文件上传完成后，按钮变为"Analyze All (N files)"
2. 点击按钮开始逐个分析已上传的文件
3. 文件状态变化：uploaded → analyzing → completed/failed
4. 分析完成后显示汇总结果

**文件状态类型**:
- `pending`: 等待上传
- `uploading`: 正在上传（显示进度百分比）
- `uploaded`: 已上传，等待分析
- `analyzing`: 正在分析
- `completed`: 分析完成
- `failed`: 上传或分析失败

### 7.3 API 规格

**POST /upload**
```
Request: multipart/form-data, file字段
Response: {"id": "job-uuid", "filename": "...", "status": "pending"}
```

**GET /jobs/{id}**
```
Response (pending): {"id": "job-uuid", "status": "running"}
Response (completed): {"id": "job-uuid", "status": "completed", "result": {...}}
Response (failed): {"id": "job-uuid", "status": "failed", "error": "..."}
```

**GET /health**
```
Response: {"status": "ok"}
```

---

## 8. 开发里程碑

### Phase 1: 核心解析 (CLI) ✅
- [x] Binlog 文件解析 (ROW 格式)
- [x] 长事务检测
- [x] 大事务检测 (rows/size/both)
- [x] 表级统计
- [x] 速度分析
- [x] 多格式输出 (text/json/markdown)

### Phase 2: 批量处理 ✅
- [x] 目录批量处理
- [x] 递归扫描
- [x] 汇总报告

### Phase 3: Web Dashboard ✅
- [x] 文件上传接口
- [x] 分析结果展示
- [x] 健康检查接口
- [x] 任务状态查询

### Phase 4: 增强功能 ✅
- [x] 自定义 SimpleParser (支持活跃/incomplete binlog)
- [x] 故障容忍模式
- [x] 阈值显示功能
- [x] 完整测试用例

### Phase 5: 显示增强 (v0.2.0) ✅
- [x] Stop Pos 列（长事务和大事务表）
- [x] Table 列（显示表名和操作类型）
- [x] Rows 格式优化（使用逗号分隔）
- [x] MySQL 版本提取（从 FORMAT_DESCRIPTION_EVENT）
- [x] 自适应窗口（固定约20段聚合）
- [x] Duration 和 Total 列（Time Segments）
- [x] 峰值标记（* 标记最高速段）

### Phase 6: Web 批量上传 (v0.2.0) ✅
- [x] 多文件选择上传
- [x] 两阶段上传流程（Upload → Analyze）
- [x] 文件队列管理
- [x] 上传进度显示
- [x] 汇总结果展示

---

## 9. 非功能需求

### 9.1 性能

- 单个 1GB binlog 文件分析时间 < 30秒
- 内存占用 < 500MB

### 9.2 可靠性

- 所有错误必须被显式处理
- 损坏的 binlog 文件应给出明确的错误信息
- 支持分析活跃/incomplete binlog 文件（故障容忍模式）

### 9.3 可维护性

- 代码遵循 Go 标准项目布局
- 核心逻辑单元测试覆盖率 > 80%
- 使用表格驱动测试

---

## 10. 参考资料

- [MySQL Binlog 官方文档](https://dev.mysql.com/doc/refman/8.0/en/binary-log.html)
- [Binlog Event Types](https://dev.mysql.com/doc/dev/mysql-server/latest/PAGE_PROTOCOL_RPL_EVENTS.html)
- [GoBinlog 测试用例](./docs/test_cases.md)
- [Binlog 事件格式规范](./docs/binlog_event_spec.md)

---

*最后更新: 2026-01-24*
*版本: v0.2.0*
