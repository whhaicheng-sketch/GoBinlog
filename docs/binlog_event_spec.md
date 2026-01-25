# MySQL Binlog Event 结构完全解析指南

> 为 GoBinlog 工具开发提供完整的 MySQL Binlog 底层数据结构参考

---

## 目录

1. [Binlog 文件结构概览](#1-binlog-文件结构概览)
2. [Event 通用头部结构](#2-event-通用头部结构)
3. [核心 Event 类型详解](#3-核心-event-类型详解)
4. [事务边界识别](#4-事务边界识别)
5. [大事务/长事务检测关键指标](#5-大事务长事务检测关键指标)
6. [表级统计相关 Event](#6-表级统计相关-event)
7. [速度分析相关数据](#7-速度分析相关数据)
8. [Go 语言结构体映射参考](#8-go-语言结构体映射参考)

---

## 1. Binlog 文件结构概览

### 1.1 文件布局

```
+========================================================+
| Binlog File                                            |
+------------------+-------------------------------------+
| File Header      | 4 bytes magic number: 0xFE 0x62 0x69 0x6E |
+------------------+-------------------------------------+
| Event 1          | Common Header + Post Header + Body + Footer |
+------------------+-------------------------------------+
| Event 2          | Common Header + Post Header + Body + Footer |
+------------------+-------------------------------------+
| ...              |                                     |
+------------------+-------------------------------------+
| Event N          | Common Header + Post Header + Body + Footer |
+------------------+-------------------------------------+
```

### 1.2 File Header (文件头)

```c
#define BIN_LOG_HEADER_SIZE 4U
// Magic Number: 0xFE 0x62 0x69 0x6E (fe'bin')
```

**位置**: `libbinlogevents/include/binlog_event.h:84-86`

### 1.3 单个 Event 结构

```
+================================================================+
| Event                                                         |
+================================================================+
| Common Header (19 bytes)  | 所有 event 共有                    |
+----------------------------------------------------------------+
| Post-Header (variable)    | event 类型特定的固定数据           |
+----------------------------------------------------------------+
| Body (variable)           | event 类型特定的可变数据           |
+----------------------------------------------------------------+
| Footer (optional)         | checksum (4 bytes, 如果启用)      |
+================================================================+
```

---

## 2. Event 通用头部结构

### 2.1 Common Header (19 字节固定)

**源文件**: `libbinlogevents/include/binlog_event.h:663-755`

```c
class Log_event_header {
public:
    struct timeval when;              // offset 0,  4 bytes - 时间戳
    Log_event_type type_code;         // offset 4,  1 byte  - 事件类型
    unsigned int unmasked_server_id;  // offset 5,  4 bytes - 服务器ID
    size_t data_written;              // offset 9,  4 bytes - 事件总长度
    unsigned long long log_pos;       // offset 13, 4 bytes - 下一个事件位置
    uint16_t flags;                   // offset 17, 2 bytes - 标志位
};
```

**字段说明**:

| 字段 | 偏移量 | 长度 | 说明 | GoBinlog 用途 |
|------|--------|------|------|---------------|
| `when` | 0 | 4 | Unix 时间戳 (秒) | **长事务检测**: 计算事务持续时间 |
| `type_code` | 4 | 1 | Event 类型枚举值 | 事件分类处理 |
| `server_id` | 5 | 4 | 产生此 event 的服务器 ID | 多源复制场景识别 |
| `data_written` | 9 | 4 | 整个 event 的字节数 | **大事务检测**: 累计事务大小 |
| `log_pos` | 13 | 4 | 下一个 event 在 binlog 中的位置 | 事件定位、跳转 |
| `flags` | 17 | 2 | 标志位 | 特殊事件处理 |

### 2.2 Event Type 枚举

**源文件**: `libbinlogevents/include/binlog_event.h:275-366`

```c
enum Log_event_type {
    UNKNOWN_EVENT = 0,
    START_EVENT_V3 = 1,
    QUERY_EVENT = 2,
    STOP_EVENT = 3,
    ROTATE_EVENT = 4,
    INTVAR_EVENT = 5,
    SLAVE_EVENT = 7,
    APPEND_BLOCK_EVENT = 9,
    DELETE_FILE_EVENT = 11,
    RAND_EVENT = 13,
    USER_VAR_EVENT = 14,
    FORMAT_DESCRIPTION_EVENT = 15,  // ← 重要: 定义 binlog 格式
    XID_EVENT = 16,                 // ← 重要: 事务提交标记
    BEGIN_LOAD_QUERY_EVENT = 17,
    EXECUTE_LOAD_QUERY_EVENT = 18,
    TABLE_MAP_EVENT = 19,           // ← 重要: 表 ID 映射
    WRITE_ROWS_EVENT_V1 = 23,
    UPDATE_ROWS_EVENT_V1 = 24,
    DELETE_ROWS_EVENT_V1 = 25,
    INCIDENT_EVENT = 26,
    HEARTBEAT_LOG_EVENT = 27,
    IGNORABLE_LOG_EVENT = 28,
    ROWS_QUERY_LOG_EVENT = 29,
    WRITE_ROWS_EVENT = 30,          // ← ROW 格式: INSERT
    UPDATE_ROWS_EVENT = 31,         // ← ROW 格式: UPDATE
    DELETE_ROWS_EVENT = 32,         // ← ROW 格式: DELETE
    GTID_LOG_EVENT = 33,            // ← 重要: 全局事务 ID
    ANONYMOUS_GTID_LOG_EVENT = 34,
    PREVIOUS_GTIDS_LOG_EVENT = 35,
    TRANSACTION_CONTEXT_EVENT = 36,
    VIEW_CHANGE_EVENT = 37,
    XA_PREPARE_LOG_EVENT = 38,
    PARTIAL_UPDATE_ROWS_EVENT = 39,
    TRANSACTION_PAYLOAD_EVENT = 40,
    HEARTBEAT_LOG_EVENT_V2 = 41,
    ENUM_END_EVENT
};
```

### 2.3 Footer (可选)

**源文件**: `libbinlogevents/include/binlog_event.h:527-594`

```c
enum enum_binlog_checksum_alg {
    BINLOG_CHECKSUM_ALG_OFF = 0,      // 无 checksum
    BINLOG_CHECKSUM_ALG_CRC32 = 1,    // CRC32 校验
    BINLOG_CHECKSUM_ALG_UNDEF = 255
};

#define BINLOG_CHECKSUM_LEN 4  // CRC32 签名长度
```

---

## 3. 核心 Event 类型详解

### 3.1 FORMAT_DESCRIPTION_EVENT (FDE)

**源文件**: `libbinlogevents/include/control_events.h:231-355`

**作用**: 描述整个 binlog 文件的格式，通常是文件中的第一个 event

**Post-Header 结构**:

```c
class Format_description_event : public Binary_log_event {
public:
    time_t created;                    // 4 bytes - binlog 创建时间
    uint16_t binlog_version;           // 2 bytes - binlog 版本 (MySQL 5.0+ = 4)
    char server_version[50];           // 50 bytes - 服务器版本字符串
    uint8_t common_header_len;         // 1 byte - 通用 header 长度 (19)
    std::vector<uint8_t> post_header_len; // 每种 event 类型的 post-header 长度
    unsigned char server_version_split[3]; // {major, minor, micro}
};
```

**GoBinlog 用途**:
- 确定每种 event 类型的 post-header 长度
- 判断 checksum 算法类型
- 获取服务器版本信息

### 3.2 GTID_EVENT

**源文件**: `libbinlogevents/include/control_events.h:1006-1204`

**作用**: 标识一个全局事务 (Global Transaction ID)

**Body 结构**:

```c
class Gtid_event : public Binary_log_event {
public:
    // Post-Header
    unsigned char gtid_flags;          // 1 byte - 标志位
    char SID[16];                      // 16 bytes - Source Identifier (UUID)
    long long gno;                     // 8 bytes - Group Number

    // Body (variable length)
    long long int last_committed;      // 逻辑时钟: 事务的父事务
    long long int sequence_number;     // 逻辑时钟: 当前事务序号
    unsigned long long int original_commit_timestamp;  // 原始提交时间戳
    unsigned long long int immediate_commit_timestamp; // 立即提交时间戳
    unsigned long long int transaction_length;         // 事务长度 (bytes)
    uint32_t original_server_version;  // 原始服务器版本
    uint32_t immediate_server_version; // 立即服务器版本
};
```

**GoBinlog 用途**:
- **事务边界识别**: GTID_EVENT 标志事务开始
- **并行复制分析**: 通过 `last_committed` 和 `sequence_number` 分析事务依赖关系

### 3.3 QUERY_EVENT

**源文件**: `libbinlogevents/include/statement_events.h:451-698`

**作用**: 记录 SQL 查询语句 (STATEMENT/MIXED 模式) 或 BEGIN/COMMIT 语句

**Post-Header 结构**:

```c
class Query_event : public Binary_log_event {
public:
    // Post-Header (固定部分)
    uint32_t thread_id;         // 4 bytes - 线程 ID
    uint32_t query_exec_time;   // 4 bytes - 执行时间 (秒)
    size_t db_len;              // 1 byte  - 数据库名长度
    uint16_t error_code;        // 2 bytes - 错误码
    uint16_t status_vars_len;   // 2 bytes - 状态变量长度

    // Body (可变部分)
    // status_vars (status_vars_len bytes)
    // database_name (null-terminated)
    // sql_query (variable length)
};
```

**GoBinlog 用途**:
- **事务边界识别**: BEGIN 和 COMMIT 查询
- **DDL 追踪**: CREATE/ALTER/DROP 语句
- **状态变量解析**: 提取字符集、时区等上下文信息

### 3.4 TABLE_MAP_EVENT

**源文件**: `libbinlogevents/include/rows_event.h:524-711`

**作用**: 将表 ID 映射到具体的表结构

**Post-Header 结构**:

```c
class Table_map_event : public Binary_log_event {
public:
    // Post-Header
    uint64_t table_id;            // 6 bytes - 表 ID
    uint16_t flags;               // 2 bytes - 标志位 (保留)

    // Body
    std::string m_dbnam;          // 数据库名 (length-prefixed)
    std::string m_tblnam;         // 表名 (length-prefixed)
    unsigned long m_colcnt;       // 列数量 (packed integer)
    unsigned char *m_coltype;     // 列类型数组 (每列 1 byte)
    unsigned long m_field_metadata_size;  // metadata 长度
    unsigned char *m_field_metadata;      // metadata 块
    unsigned char *m_null_bits;    // nullable 列位图
};
```

**列类型枚举 (部分)**:

```c
enum enum_field_types {
    MYSQL_TYPE_DECIMAL = 0,
    MYSQL_TYPE_TINY = 1,
    MYSQL_TYPE_SHORT = 2,
    MYSQL_TYPE_LONG = 3,
    MYSQL_TYPE_FLOAT = 4,
    MYSQL_TYPE_DOUBLE = 5,
    MYSQL_TYPE_NULL = 6,
    MYSQL_TYPE_TIMESTAMP = 7,
    MYSQL_TYPE_LONGLONG = 8,
    MYSQL_TYPE_INT24 = 9,
    MYSQL_TYPE_DATE = 10,
    MYSQL_TYPE_TIME = 11,
    MYSQL_TYPE_DATETIME = 12,
    MYSQL_TYPE_YEAR = 13,
    MYSQL_TYPE_VARCHAR = 15,
    MYSQL_TYPE_BIT = 16,
    MYSQL_TYPE_NEWDECIMAL = 246,
    MYSQL_TYPE_BLOB = 252,
    MYSQL_TYPE_VAR_STRING = 253,
    MYSQL_TYPE_STRING = 254,
    MYSQL_TYPE_GEOMETRY = 255
};
```

**GoBinlog 用途**:
- **表级统计**: 记录每个表的变更操作
- 维护 table_id → `db.table` 的映射表
- 解析行数据时的结构参考

### 3.5 ROWS_EVENT (Write/Update/Delete)

**源文件**: `libbinlogevents/include/rows_event.h:879-1102`

**作用**: ROW 格式下记录具体的行变更

**Post-Header 结构**:

```c
class Rows_event : public Binary_log_event {
public:
    // Post-Header
    uint64_t m_table_id;           // 6 bytes - 表 ID (引用 TABLE_MAP_EVENT)
    uint16_t m_flags;              // 2 bytes - 标志位

    // Body
    unsigned long m_width;         // 列数 (packed integer)
    std::vector<uint8_t> columns_before_image;  // UPDATE/DELETE 的列位图
    std::vector<uint8_t> columns_after_image;   // UPDATE/INSERT 的列位图
    std::vector<uint8_t> row;      // 实际行数据
};
```

**Rows Event 类型**:

| Event Type | 操作 | columns_before | columns_after |
|------------|------|----------------|---------------|
| WRITE_ROWS_EVENT | INSERT | NULL | 新行数据 |
| UPDATE_ROWS_EVENT | UPDATE | 旧行数据 | 新行数据 |
| DELETE_ROWS_EVENT | DELETE | 旧行数据 | NULL |

**行数据格式**:
```
对于每一行:
  1. NULL 位图 (int((n_used_columns + 7) / 8) bytes)
  2. 列值 (仅非 NULL 且被使用的列)
```

**GoBinlog 用途**:
- **大事务检测**: 统计事务内的行操作数量
- **表级统计**: 按表统计 binlog 字节数和事件数

### 3.6 XID_EVENT

**源文件**: `libbinlogevents/include/control_events.h:515-537`

**作用**: 标记 XA 事务的提交

**Body 结构**:

```c
class Xid_event : public Binary_log_event {
public:
    uint64_t xid;  // 8 bytes - 事务 XID
};
```

**GoBinlog 用途**:
- **事务边界识别**: XID_EVENT 标志 ROW 格式事务的提交
- 配合 GTID_EVENT 或 BEGIN QUERY 确定事务完整边界

---

## 4. 事务边界识别

### 4.1 ROW 模式事务边界

```
事务边界事件序列:
┌─────────────┬──────────────┬───────────────────────────────┬────────────┐
│ GTID_EVENT  │ BEGIN_QUERY  │ TABLE_MAP + ROWS_EVENTS ...   │ XID_EVENT  │
│ (可选)      │ (可选)       │                               │            │
└─────────────┴──────────────┴───────────────────────────────┴────────────┘
     │              │                    │                        │
     └── 事务开始 ──┴──────── 变更事件 ──┴────────── 事务提交 ───┘
```

**识别规则**:

| 场景 | 开始事件 | 结束事件 |
|------|----------|----------|
| GTID 开启 + ROW | GTID_EVENT | XID_EVENT |
| GTID 关闭 + ROW | QUERY_EVENT("BEGIN") | XID_EVENT |
| GTID 开启 + STATEMENT | GTID_EVENT | QUERY_EVENT("COMMIT") |
| GTID 关闭 + STATEMENT | QUERY_EVENT("BEGIN") | QUERY_EVENT("COMMIT") |

### 4.2 事务状态机

```
                    ┌─────────────┐
                    │   IDLE      │
                    └──────┬──────┘
                           │ GTID_EVENT or BEGIN
                           ▼
                    ┌─────────────┐
              ┌────▶│  IN_TRX     │
              │     └──────┬──────┘
              │            │ XID_EVENT or COMMIT
              │            ▼
              │     ┌─────────────┐
              │     │   TRX_END   │
              │     └─────────────┘
              │           │
              └───────────┤ (collect stats)
                          ▼
                    ┌─────────────┐
                    │   IDLE      │
                    └─────────────┘
```

### 4.3 Go 伪代码示例

```go
type TransactionState int

const (
    Idle TransactionState = iota
    InTransaction
)

type Transaction struct {
    StartPos      uint64
    EndPos        uint64
    StartTime     time.Time
    EndTime       time.Time
    TableStats    map[string]*TableStat  // db.table -> stats
    RowCount      uint64
    SizeBytes     uint64
    Gtid          string
}

type TableStat struct {
    EventCount  uint64
    RowCount    uint64
    SizeBytes   uint64
}

func ProcessEvent(event Event, state *ParserState) {
    switch event.Type() {
    case GTID_EVENT:
        state.Txn = &Transaction{
            StartTime: event.Header().Timestamp,
            StartPos:  event.Header().LogPos,
            Gtid:      event.(*GtidEvent).GTID(),
            TableStats: make(map[string]*TableStat),
        }
        State.CurrentState = InTransaction

    case TABLE_MAP_EVENT:
        tme := event.(*TableMapEvent)
        state.CurrentTableID = tme.TableID
        state.TableIDMap[tme.TableID] = tme.DBName() + "." + tme.TableName()

    case WRITE_ROWS_EVENT, UPDATE_ROWS_EVENT, DELETE_ROWS_EVENT:
        if state.CurrentState == InTransaction {
            re := event.(*RowsEvent)
            tableName := state.TableIDMap[re.TableID]

            stat := state.Txn.TableStats[tableName]
            if stat == nil {
                stat = &TableStat{}
                state.Txn.TableStats[tableName] = stat
            }

            stat.EventCount++
            stat.RowCount += re.RowCount
            stat.SizeBytes += event.Header().DataWritten

            state.Txn.RowCount += re.RowCount
            state.Txn.SizeBytes += event.Header().DataWritten
        }

    case XID_EVENT:
        if state.CurrentState == InTransaction {
            state.Txn.EndTime = event.Header().Timestamp
            state.Txn.EndPos = event.Header().LogPos
            AnalyzeTransaction(state.Txn)  // 检测长/大事务
            state.CurrentState = Idle
        }
    }
}
```

---

## 5. 大事务/长事务检测关键指标

### 5.1 长事务检测

**定义**: 从事务开始到提交的时间跨度超过阈值

**计算公式**:
```
duration = transaction_end_time - transaction_start_time
```

**关键数据来源**:
- `transaction_start_time`: GTID_EVENT 或 BEGIN QUERY 事件头中的 `when` 字段
- `transaction_end_time`: XID_EVENT 或 COMMIT QUERY 事件头中的 `when` 字段

### 5.2 大事务检测

**定义**: 满足以下任一条件
1. 事务影响的总行数超过阈值
2. 事务生成的 binlog 字节数超过阈值

**关键指标**:

| 指标 | 计算方式 | 数据来源 |
|------|----------|----------|
| 影响行数 | 累加所有 ROWS_EVENT 的行数 | RowsEvent.row 字段解析 |
| binlog 字节数 | 累加事务内所有 event 的 data_written | EventHeader.data_written |

### 5.3 Packed Integer 解析

**源文件**: `libbinlogevents/include/binlog_event.h:782-820`

```
Packed Integer 格式 (用于行数、列数等可变长度整数):

┌─────────────┬─────────────────────────────────────────┐
│ First Byte  │ Meaning                                 │
├─────────────┼─────────────────────────────────────────┤
│ 0-250       │ 值就是 first byte 本身                  │
│ 252         │ 后跟 2 bytes (值范围: 251-0xffff)      │
│ 253         │ 后跟 3 bytes (值范围: 0xffff-0xffffff) │
│ 254         │ 后跟 8 bytes (值范围: ≥ 0xffffff)      │
└─────────────┴─────────────────────────────────────────┘
```

**Go 解析代码**:

```go
func ReadPackedInteger(r io.Reader) (uint64, error) {
    b := make([]byte, 1)
    if _, err := io.ReadFull(r, b); err != nil {
        return 0, err
    }
    switch b[0] {
    case 252:
        buf := make([]byte, 2)
        if _, err := io.ReadFull(r, buf); err != nil {
            return 0, err
        }
        return uint64(binary.LittleEndian.Uint16(buf)), nil
    case 253:
        buf := make([]byte, 3)
        if _, err := io.ReadFull(r, buf); err != nil {
            return 0, err
        }
        return uint64(buf[0]) | uint64(buf[1])<<8 | uint64(buf[2])<<16, nil
    case 254:
        buf := make([]byte, 8)
        if _, err := io.ReadFull(r, buf); err != nil {
            return 0, err
        }
        return binary.LittleEndian.Uint64(buf), nil
    default:
        return uint64(b[0]), nil
    }
}
```

---

## 6. 表级统计相关 Event

### 6.1 需要追踪的 Event 类型

| Event Type | 统计维度 |
|------------|----------|
| TABLE_MAP_EVENT | 建立表名映射 |
| WRITE_ROWS_EVENT | INSERT 操作计数 |
| UPDATE_ROWS_EVENT | UPDATE 操作计数 |
| DELETE_ROWS_EVENT | DELETE 操作计数 |

### 6.2 统计数据结构

```go
type PerTableStats struct {
    TableName  string  // "db.table" 格式
    SizeBytes  uint64  // 该表生成的 binlog 总字节数
    EventCount uint64  // 该表的事件数量
    RowCount   uint64  // 该表影响的总行数
}

// 统计时按 SizeBytes 降序排列
```

### 6.3 表名解析流程

```
1. 遇到 TABLE_MAP_EVENT
   ↓
2. 提取 table_id (6 bytes)
   ↓
3. 提取 db_name (length-prefixed string)
   ↓
4. 提取 table_name (length-prefixed string)
   ↓
5. 存储映射: table_id -> db_name.table_name
   ↓
6. 后续 ROWS_EVENT 引用 table_id 时查表获取表名
```

---

## 7. 速度分析相关数据

### 7.1 整体速度计算

```
文件时间范围:
  start_time = 第一个 event 的 when 字段
  end_time   = 最后一个 event 的 when 字段
  duration   = end_time - start_time

整体平均速度:
  bytes_per_second   = file_size / duration
  events_per_second  = total_event_count / duration
```

### 7.2 时间分段速度

```
按时间窗口 (默认 1 分钟) 分段:

for each event:
    window_key = floor(event.when / window_size) * window_size
    windows[window_key].event_count++
    windows[window_key].byte_count += event.data_written
```

### 7.3 峰值检测

```
1. 计算所有窗口的平均速度
2. 峰值 = 平均速度 × 峰值阈值倍数 (默认 3.0)
3. 标记超过峰值的时间段
```

---

## 8. Go 语言结构体映射参考

### 8.1 Event Header

```go
// Source: libbinlogevents/include/binlog_event.h:663-755
type EventHeader struct {
    Timestamp     uint32    // 4 bytes - when.tv_sec
    TypeCode      uint8     // 1 byte
    ServerID      uint32    // 4 bytes
    EventLength   uint32    // 4 bytes - data_written
    LogPos        uint32    // 4 bytes - 下一个事件位置
    Flags         uint16    // 2 bytes
}
```

### 8.2 GTID Event

```go
// Source: libbinlogevents/include/control_events.h:1006-1204
type GtidEvent struct {
    Header    EventHeader
    Flags     uint8
    SID       [16]byte  // UUID
    GNO       uint64

    // Logical timestamps
    LastCommitted    int64
    SequenceNumber   int64

    // Commit timestamps (optional)
    OriginalCommitTimestamp   uint64
    ImmediateCommitTimestamp  uint64

    TransactionLength uint64
    OriginalServerVersion  uint32
    ImmediateServerVersion uint32
}

func (e *GtidEvent) GTIDString() string {
    uuid := uuid.UUID(e.SID)
    return fmt.Sprintf("%s:%d", uuid.String(), e.GNO)
}
```

### 8.3 Table Map Event

```go
// Source: libbinlogevents/include/rows_event.h:524-711
type TableMapEvent struct {
    Header    EventHeader
    TableID   uint64    // 6 bytes
    Flags     uint16    // 2 bytes

    DBName    string
    TableName string
    ColumnCount uint64
    ColumnTypes []byte
    Metadata    []byte
    NullBits    []byte
}
```

### 8.4 Rows Event

```go
// Source: libbinlogevents/include/rows_event.h:879-1102
type RowsEvent struct {
    Header    EventHeader
    TableID   uint64    // 6 bytes
    Flags     uint16    // 2 bytes

    ColumnWidth uint64
    ColumnUsedBefore []byte  // bitset
    ColumnUsedAfter  []byte  // bitset
    RowsData    []byte
}

// 事件类型
const (
    WriteRowsEventV1  = 23
    UpdateRowsEventV1 = 24
    DeleteRowsEventV1 = 25
    WriteRowsEvent    = 30
    UpdateRowsEvent   = 31
    DeleteRowsEvent   = 32
)
```

### 8.5 XID Event

```go
// Source: libbinlogevents/include/control_events.h:515-537
type XidEvent struct {
    Header EventHeader
    XID    uint64    // 8 bytes
}
```

### 8.6 Query Event

```go
// Source: libbinlogevents/include/statement_events.h:451-698
type QueryEvent struct {
    Header EventHeader

    ThreadID       uint32
    ExecutionTime  uint32
    DBLength       uint8
    ErrorCode      uint16
    StatusVarsLen  uint16

    StatusVars  []byte
    DBName      string
    Query       string
}
```

### 8.7 Format Description Event

```go
// Source: libbinlogevents/include/control_events.h:231-355
type FormatDescriptionEvent struct {
    Header EventHeader

    Created             uint32
    BinlogVersion       uint16
    ServerVersion       string
    CommonHeaderLen     uint8
    PostHeaderLen       []byte  // 每种 event 类型的 post-header 长度数组
    ServerVersionSplit  [3]uint8
}

func (fde *FormatDescriptionEvent) GetPostHeaderLength(eventType uint8) uint8 {
    if eventType >= uint8(len(fde.PostHeaderLen)) {
        return 0
    }
    return fde.PostHeaderLen[eventType]
}
```

---

## 9. 辅助常量和宏

### 9.1 事件头部偏移量

```c
// Source: libbinlogevents/include/binlog_event.h:409-413
#define EVENT_TYPE_OFFSET 4
#define SERVER_ID_OFFSET 5
#define EVENT_LEN_OFFSET 9
#define LOG_POS_OFFSET 13
#define FLAGS_OFFSET 17
#define LOG_EVENT_HEADER_LEN 19U
```

### 9.2 Rows Event 偏移量

```c
// Source: libbinlogevents/include/rows_event.h:52-54
#define ROWS_MAPID_OFFSET 0      // table_id 偏移
#define ROWS_FLAGS_OFFSET 6      // flags 偏移
#define ROWS_VHLEN_OFFSET 8      // variable header length 偏移
```

### 9.3 Checksum 相关

```c
// Source: libbinlogevents/include/binlog_event.h:440-464
enum enum_binlog_checksum_alg {
    BINLOG_CHECKSUM_ALG_OFF = 0,
    BINLOG_CHECKSUM_ALG_CRC32 = 1,
    BINLOG_CHECKSUM_ALG_UNDEF = 255
};

#define CHECKSUM_CRC32_SIGNATURE_LEN 4
#define BINLOG_CHECKSUM_LEN 4
```

---

## 10. 关键文件索引

| 功能 | 文件路径 | 说明 |
|------|----------|------|
| Event 基类 | `libbinlogevents/include/binlog_event.h` | Binary_log_event, Log_event_header/footer |
| Event 类型枚举 | `libbinlogevents/include/binlog_event.h` | Log_event_type (行 275-366) |
| 控制事件 | `libbinlogevents/include/control_events.h` | Rotate, Format_description, XID, GTID |
| 行事件 | `libbinlogevents/include/rows_event.h` | Table_map, Write/Update/Delete_rows |
| 语句事件 | `libbinlogevents/include/statement_events.h` | Query, Intvar, User_var, Rand |

---

## 11. GoBinlog 实现检查清单

### 11.1 文件解析
- [ ] 跳过 4 字节 File Header (Magic Number)
- [ ] 读取 FORMAT_DESCRIPTION_EVENT 确定格式
- [ ] 循环读取 Event: 读取 19 字节 Common Header
- [ ] 根据 data_written 定位下一个 Event

### 11.2 事务分析
- [ ] 检测 GTID_EVENT / BEGIN QUERY 作为事务开始
- [ ] 检测 XID_EVENT / COMMIT QUERY 作为事务结束
- [ ] 维护 TableID → TableName 映射表
- [ ] 累计事务内所有 event 的 data_written

### 11.3 表级统计
- [ ] 解析 TABLE_MAP_EVENT 提取 db_name.table_name
- [ ] 统计每个表的事件数和字节数

### 11.4 速度分析
- [ ] 记录第一个和最后一个 event 的时间戳
- [ ] 按时间窗口 (1分钟) 分段统计

### 11.5 大事务/长事务检测
- [ ] 计算 duration = end_time - start_time
- [ ] 累计 row_count (ROWS_EVENT)
- [ ] 累计 size_bytes (所有 event 的 data_written)

---

## 附录: 参考资料

1. **MySQL 源码位置**:
   - Event 定义: `/opt/project/mysql_source/mysql_source_8043/libbinlogevents/include/`
   - 服务端实现: `/opt/project/mysql_source/mysql_source_8043/sql/log_event.h`

2. **相关文档**:
   - MySQL Binlog 官方文档: https://dev.mysql.com/doc/refman/8.0/en/binary-log.html
   - Go replication package: https://github.com/go-mysql-org/go-mysql
   - Binlog Event Types: https://dev.mysql.com/doc/dev/mysql-server/latest/PAGE_PROTOCOL_RPL_EVENTS.html

3. **GoBinlog 规格**:
   - 项目规格: `/opt/project/GoBinlog/spec.md`
