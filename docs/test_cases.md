# GoBinlog 测试用例

> **运行测试**: `@docs/test_cases.md` 即可查看并执行本测试套件

本文档记录 GoBinlog 的完整测试用例，包括测试存储过程、测试步骤和预期结果。

## 目录

1. [测试环境准备](#1-测试环境准备)
2. [功能测试用例](#2-功能测试用例)
3. [综合测试用例](#3-综合测试用例)
4. [回归测试标准](#4-回归测试标准)

---

## 0. MySQL 连接说明

### 本地测试环境 MySQL 版本

| 别名 | MySQL 版本 | Socket 路径 | 说明 |
|------|------------|-------------|------|
| login57 | 5.7.44 | /tmp/mysql-5.7.sock | MySQL 5.7 (主要测试版本) |
| login80 | 8.0.x | /tmp/mysql-8.0.sock | MySQL 8.0 |

**注意**: 本测试文档主要测试 **MySQL 5.7** 和 **MySQL 8.0** 两个版本。

### 快速连接命令

```bash
# 定义别名（添加到 ~/.bashrc）
alias login55='/opt/mysql/5.5.62/bin/mysql -uroot -S /tmp/mysql-5.5.sock'
alias login56='/opt/mysql/5.7.44/bin/mysql -uroot -S /tmp/mysql-5.6.sock'
alias login57='/opt/mysql/5.7.44/bin/mysql -uroot -S /tmp/mysql-5.7.sock'
alias login80='/opt/mysql/9.4.0/bin/mysql -uroot -S /tmp/mysql-8.0.sock'

# 使用别名连接
login57  # 连接 MySQL 5.7（推荐用于测试）
```

**注意**: 本测试文档默认使用 **MySQL 5.7 (login57)** 作为测试环境。

---

## 1. 测试环境准备

### 1.1 创建测试表

```sql
-- 创建测试表
DROP TABLE IF EXISTS sbtest.test_large_tx;
CREATE TABLE sbtest.test_large_tx (
    id INT AUTO_INCREMENT PRIMARY KEY,
    data VARCHAR(100),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;
```

### 1.2 加载测试存储过程

```sql
-- ============================================
-- GoBinlog 测试用存储过程
-- ============================================

-- 1. 长事务测试存储过程 (通过 SLEEP)
-- 执行时间 > 60秒，触发长事务告警
DROP PROCEDURE IF EXISTS sbtest.test_long_transaction;
DELIMITER $$
CREATE PROCEDURE sbtest.test_long_transaction()
BEGIN
    DECLARE i INT DEFAULT 0;

    -- 显式开启事务
    START TRANSACTION;

    -- 插入100行，每次休眠0.65秒，总时长约65秒
    WHILE i < 100 DO
        INSERT INTO sbtest.test_large_tx (data) VALUES (CONCAT('long_tx_', i, '_', MD5(RAND())));
        SET i = i + 1;
        DO SLEEP(0.65);
    END WHILE;

    -- 最后提交
    COMMIT;
END$$
DELIMITER ;

-- 2. 大事务测试存储过程 - 超过10,000行
DROP PROCEDURE IF EXISTS sbtest.test_large_rows;
DELIMITER $$
CREATE PROCEDURE sbtest.test_large_rows()
BEGIN
    DECLARE i INT DEFAULT 0;

    START TRANSACTION;

    -- 插入15000行，超过10000行阈值
    WHILE i < 15000 DO
        INSERT INTO sbtest.test_large_tx (data) VALUES (CONCAT('large_row_', i));
        SET i = i + 1;

        -- 每5000行输出进度
        IF i % 5000 = 0 THEN
            SELECT CONCAT('Progress: ', i, ' rows...') AS status;
        END IF;
    END WHILE;

    COMMIT;
END$$
DELIMITER ;

-- 3. 超大事务 - 同时超过行数和大小阈值
DROP PROCEDURE IF EXISTS sbtest.test_huge_tx;
DELIMITER $$
CREATE PROCEDURE sbtest.test_huge_tx()
BEGIN
    DECLARE i INT DEFAULT 0;
    DECLARE large_data VARCHAR(1000);

    SET large_data = REPEAT('X', 1000);

    START TRANSACTION;

    -- 20000行 x 1KB ≈ 20MB，同时超过行数(10000)和大小(10MB)阈值
    WHILE i < 20000 DO
        INSERT INTO sbtest.test_large_tx (data) VALUES (CONCAT('huge_', i, '_', large_data));
        SET i = i + 1;

        IF i % 5000 = 0 THEN
            SELECT CONCAT('Progress: ', i, ' rows inserted...') AS status;
        END IF;
    END WHILE;

    COMMIT;
END$$
DELIMITER ;

-- 4. 大事务 - 仅超过大小阈值（size）
-- 目标：>10MB 但 <10000行，触发 "size" 告警
DROP PROCEDURE IF EXISTS sbtest.test_large_size;
DELIMITER $$
CREATE PROCEDURE sbtest.test_large_size()
BEGIN
    DECLARE i INT DEFAULT 0;
    DECLARE huge_data VARCHAR(6000);

    -- 构造约6KB的数据，每行约6KB
    SET huge_data = REPEAT('A', 6000);

    START TRANSACTION;

    -- 2000行 x 6KB ≈ 12MB，超过10MB阈值，但行数只有2000（低于10000行阈值）
    -- 这样应该触发 "size" 告警，而不是 "rows" 或 "both"
    WHILE i < 2000 DO
        INSERT INTO sbtest.test_large_tx (data) VALUES (CONCAT('size_tx_', i, '_', huge_data));
        SET i = i + 1;

        IF i % 500 = 0 THEN
            SELECT CONCAT('Progress: ', i, ' rows inserted...') AS status;
        END IF;
    END WHILE;

    COMMIT;
END$$
DELIMITER ;

-- 5. 清空测试表
TRUNCATE TABLE sbtest.test_large_tx;

-- 显示创建的存储过程
SELECT ROUTINE_NAME AS procedure_name
FROM information_schema.ROUTINES
WHERE ROUTINE_SCHEMA = 'sbtest'
AND ROUTINE_NAME LIKE 'test_%';
```

### 1.3 验证存储过程已创建

```bash
login57 -e "
    SELECT ROUTINE_NAME, ROUTINE_TYPE
    FROM information_schema.ROUTINES
    WHERE ROUTINE_SCHEMA = 'sbtest'
    AND ROUTINE_NAME LIKE 'test_%';
"
```

**预期输出**：
```
+----------------------+--------------+
| ROUTINE_NAME         | ROUTINE_TYPE  |
+----------------------+--------------+
| test_huge_tx         | PROCEDURE    |
| test_large_rows      | PROCEDURE    |
| test_long_transaction| PROCEDURE    |
+----------------------+--------------+
```

---

## 2. 功能测试用例

### 测试前准备

在执行所有测试用例前，先执行一次 FLUSH BINARY LOGS，确保测试使用新的 binlog 文件：

```bash
# 开始测试前，执行 FLUSH 切换到新的 binlog 文件
login57 -e "FLUSH BINARY LOGS;"
LATEST_BINLOG=$(login57 -e "SHOW BINARY LOGS;" 2>&1 | tail -1 | awk '{print $1}')
echo "Current binlog: $LATEST_BINLOG"
```

**注意**: 整个测试过程中不再执行 FLUSH BINARY LOGS，所有测试数据累积在同一个 binlog 文件中，便于归档。

---

### 2.1 长事务检测测试

#### 测试目的
验证 GoBinlog 能正确检测执行时间超过 60 秒的事务。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 创建参考事务（在长事务之前）
login57 -e "
    USE sbtest;
    INSERT INTO test_large_tx (data) VALUES ('before_1');
    INSERT INTO test_large_tx (data) VALUES ('before_2');
    INSERT INTO test_large_tx (data) VALUES ('before_3');
"

# 3. 启动长事务（后台执行）
login57 -e "CALL sbtest.test_long_transaction();" &

# 4. 等待5秒后，在长事务执行期间插入短事务
sleep 5
login57 -e "
    USE sbtest;
    INSERT INTO test_large_tx (data) VALUES ('during_long_tx');
"

# 5. 等待长事务完成
sleep 65

# 6. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
1. Long Transactions (Threshold: 1m0s)
   WARNING: Found 1 long transaction(s)
   ┌──────────────┬─────────────┬─────────┬──────────┐
   │ Start Pos    │ Duration    │ Rows    │ Size     │
   ├──────────────┼─────────────┼─────────┼──────────┤
   │ XXX          │ 1m5s        │ 100     │ XXX B    │
   └──────────────┴─────────────┴─────────┴──────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个长事务，Duration > 60s
- ❌ **失败**: 未检测到长事务，或 Duration < 60s

---

### 2.2 大事务检测测试

#### 测试目的
验证 GoBinlog 能正确检测影响行数超过 10,000 行的事务。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 执行大事务（15000行）
login57 -e "CALL sbtest.test_large_rows();"

# 3. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 1 large transaction
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 15000   │ XXX KB   │ rows   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个大事务，Rows > 10,000
- ❌ **失败**: 未检测到大事务

---

### 2.3 大事务检测测试 - Size 触发

#### 测试目的
验证 GoBinlog 能正确检测 binlog 大小超过 10 MB 的事务（Reason: "size"）。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 执行大事务（仅超过大小阈值，2000行 x 6KB ≈ 12MB）
login57 -e "CALL sbtest.test_large_size();"

# 3. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 1 large transaction
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 2000    │ 12.0 MB  │ size   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个大事务，Reason = "size"
- ✅ **通过**: Size > 10 MB，但 Rows < 10,000
- ❌ **失败**: Reason 不是 "size"

---

### 2.4 大事务检测测试 - Both 触发

#### 测试目的
验证 GoBinlog 能正确检测同时超过行数和大小阈值的事务（Reason: "both"）。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 执行超大事务（20000行 x 1KB ≈ 20MB，同时超过两个阈值）
login57 -e "CALL sbtest.test_huge_tx();"

# 3. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 1 large transaction
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 20000   │ 20.0 MB  │ both   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个大事务，Reason = "both"
- ✅ **通过**: Rows > 10,000 且 Size > 10 MB
- ❌ **失败**: Reason 不是 "both"

---

### 2.5 阈值显示测试

#### 测试目的
验证报告正确显示检测阈值信息。

#### 测试步骤

```bash
# 分析一个没有异常的 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/binlog.000145
```

#### 预期结果

```
1. Long Transactions   OK: No long transactions found (threshold: 1m0s)

2. Large Transactions   OK: No large transactions found (threshold: >10.0K rows or >10.0 MB)
```

#### 判断标准
- ✅ **通过**: 正确显示阈值参数
- ❌ **失败**: 阈值信息缺失或错误

---

## 3. 综合测试用例

### 3.1 完整大事务类型测试（Rows + Size + Both）

#### 测试目的
验证三种不同原因的大事务都能被正确检测。

#### 测试步骤

```bash
# 1. 准备测试环境
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 测试1: 仅行数超标 (15000行, 小数据)
login57 -e "CALL sbtest.test_large_rows();"

# 3. 测试2: 仅大小超标 (2000行 x 6KB ≈ 12MB)
login57 -e "CALL sbtest.test_large_size();"

# 4. 测试3: 同时超标 (20000行 x 1KB ≈ 20MB)
login57 -e "CALL sbtest.test_huge_tx();"

# 5. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 3 large transactions
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 20000   │ 20.0 MB  │ both   │
   │ XXX          │ 2000    │ 12.0 MB  │ size   │
   │ XXX          │ 15000   │ 1.5 MB   │ rows   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 3 个大事务
- ✅ **通过**: Reason 分别为 "both", "size", "rows"
- ❌ **失败**: Reason 类型不完整或错误

---

### 3.2 压测场景测试（Sysbench + 长事务 + 大事务）

#### 测试目的
验证在高并发场景下，GoBinlog 能正确检测长事务和大事务。

#### 测试步骤

```bash
# 1. 准备测试环境
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 启动 sysbench 压测（8线程，60秒）
/root/oltp.sh 8 &
SYSBENCH_PID=$!

# 3. 等待压测启动
sleep 3

# 4. 在压测期间执行长事务
login57 -e "CALL sbtest.test_long_transaction();" &
LONG_PID=$!

# 5. 等待10秒后执行大事务
sleep 10
login57 -e "CALL sbtest.test_large_rows();" &
LARGE_PID=$!

# 6. 等待所有测试完成
sleep 70

# 7. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
GoBinlog Analysis Report
============================================================

File: binlog.000XXX
Size: XX MB
Time Range: XXX - XXX (XX)

1. Long Transactions
   WARNING: Found 1 long transaction(s)
   ┌──────────────┬─────────────┬─────────┬──────────┐
   │ Start Pos    │ Duration    │ Rows    │ Size     │
   ├──────────────┼─────────────┼─────────┼──────────┤
   │ XXX          │ 1m5s        │ XXX     │ XXX      │
   └──────────────┴─────────────┴─────────┴──────────┘

2. Large Transactions
   WARNING: Found 2 large transaction(s)
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 15000   │ XXX KB   │ rows   │
   │ XXX          │ XXX     │ XXX MB   │ rows   │
   └──────────────┴─────────┴──────────┴────────┘

3. Per-Table Statistics
   ┌─────────────────────┬──────────┬─────────┬──────────┐
   │ Table               │ Size     │ Events  │ Rows     │
   ├─────────────────────┼──────────┼─────────┼──────────┤
   │ sbtest.sbtest1      │ X.X MB   │ XXXX    | XXX.XK   │
   │ ...                 │ ...      │ ...     | ...      │
   │ sbtest.test_large_tx │ X.X MB   │ XXXX    | XXX.XK   │
   └─────────────────────┴──────────┴─────────┴──────────┘
```

#### Sysbench 预期输出

```
SQL statistics:
    queries performed:
        read:                            182490
        write:                           52140
        other:                           26070
        total:                           260700
    transactions:                        13035  (217.02 per sec.)
    queries:                             260700 (4340.46 per sec.)

General statistics:
    total time:                          60.0611s
    total number of events:              13035

Latency (ms):
         min:                                    4.45
         avg:                                   36.83
         max:                                  360.30
         95th percentile:                       80.03
```

#### 判断标准
- ✅ **通过**: 同时检测到长事务和大事务
- ✅ **通过**: 表统计包含 9 张 sbtest 表 + 1 张 test_large_tx 表
- ✅ **通过**: 总事件数 > 100,000
- ❌ **失败**: 未检测到异常事务

---

### 3.2 Web Dashboard 测试

#### 测试目的
验证 Web 界面能正常工作。

#### 测试步骤

```bash
# 1. 启动 Web 服务
./gobinlog serve &

# 2. 检查服务状态
curl -s http://localhost:9000/health
# 预期输出: {"status":"ok"}

# 3. 上传 binlog 文件进行分析
curl -F "file=@/data/mysql/5.7/binlog.000XXX" http://localhost:9000/upload

# 4. 查询分析结果
curl http://localhost:9000/jobs/{job_id}
```

#### 判断标准
- ✅ **通过**: 健康检查返回 `{"status":"ok"}`
- ✅ **通过**: 上传成功返回 job_id
- ✅ **通过**: 查询结果返回完整的分析数据
- ❌ **失败**: 服务无响应或返回错误

---

### 3.3 Web Dashboard 批量上传测试 (v0.2.0)

#### 测试目的
验证 Web 界面支持批量文件上传和两阶段上传流程。

#### 测试步骤

```bash
# 1. 启动 Web 服务
./gobinlog serve &

# 2. 准备多个测试 binlog 文件
# binlog.000161, binlog.000162, binlog.000163

# 3. 在浏览器访问 http://localhost:9000
# 4. 选择多个文件进行上传
# 5. 点击 "Upload All (3 files)" 按钮
# 6. 等待所有文件上传完成
# 7. 点击 "Analyze All (3 files)" 按钮
# 8. 查看汇总结果
```

#### 文件状态验证

| 阶段 | 文件1 | 文件2 | 文件3 |
|------|-------|-------|-------|
| 选择文件 | pending | pending | pending |
| Upload All | uploading → uploaded | uploading → uploaded | uploading → uploaded |
| Analyze All | analyzing → completed | analyzing → completed | analyzing → completed |

#### 判断标准
- ✅ **通过**: 支持多文件选择
- ✅ **通过**: 显示上传进度（0% - 100%）
- ✅ **通过**: 上传完成后按钮变为 "Analyze All"
- ✅ **通过**: 分析完成后显示所有文件的汇总结果
- ❌ **失败**: 无法选择多个文件或上传失败

#### 预期输出

```
批量上传结果 (3 files)

文件1: binlog.000161
- Status: ✅ completed
- Large Transactions: 3 (both/size/rows)

文件2: binlog.000162
- Status: ✅ completed
- Large Transactions: 1 (rows)

文件3: binlog.000163
- Status: ✅ completed
- Time Segments: 2 段
```

---

### 2.5 大事务检测测试 - Size 触发

#### 测试目的
验证 GoBinlog 能正确检测 binlog 大小超过 10 MB 的事务（Reason: "size"）。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 执行大事务（仅超过大小阈值，2000行 x 6KB ≈ 12MB）
login57 -e "CALL sbtest.test_large_size();"

# 3. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 1 large transaction
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 2000    │ 12.0 MB  │ size   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个大事务，Reason = "size"
- ✅ **通过**: Size > 10 MB，但 Rows < 10,000
- ❌ **失败**: Reason 不是 "size"

---

### 2.6 大事务检测测试 - Both 触发

#### 测试目的
验证 GoBinlog 能正确检测同时超过行数和大小阈值的事务（Reason: "both"）。

#### 测试步骤

```bash
# 1. 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 执行超大事务（20000行 x 1KB ≈ 20MB，同时超过两个阈值）
login57 -e "CALL sbtest.test_huge_tx();"

# 3. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 1 large transaction
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 20000   │ 20.0 MB  │ both   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 1 个大事务，Reason = "both"
- ✅ **通过**: Rows > 10,000 且 Size > 10 MB
- ❌ **失败**: Reason 不是 "both"

---

### 2.7 大事务检测测试 - 完整验证（三种类型）

#### 测试目的
验证三种不同原因的大事务都能被正确检测。

#### 测试步骤

```bash
# 1. 准备测试环境
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 2. 测试1: 仅行数超标 (15000行, 小数据)
login57 -e "CALL sbtest.test_large_rows();"

# 3. 测试2: 仅大小超标 (2000行 x 6KB ≈ 12MB)
login57 -e "CALL sbtest.test_large_size();"

# 4. 测试3: 同时超标 (20000行 x 1KB ≈ 20MB)
login57 -e "CALL sbtest.test_huge_tx();"

# 5. 分析当前 binlog 文件
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG
```

#### 预期结果

```
2. Large Transactions
   WARNING: Found 3 large transactions
   ┌──────────────┬─────────┬──────────┬────────┐
   │ Start Pos    │ Rows    │ Size     │ Reason │
   ├──────────────┼─────────┼──────────┼────────┤
   │ XXX          │ 20000   │ 20.0 MB  │ both   │
   │ XXX          │ 2000    │ 12.0 MB  │ size   │
   │ XXX          │ 15000   │ 1.5 MB   │ rows   │
   └──────────────┴─────────┴──────────┴────────┘
```

#### 判断标准
- ✅ **通过**: 检测到 3 个大事务
- ✅ **通过**: Reason 分别为 "both", "size", "rows"
- ❌ **失败**: Reason 类型不完整或错误

---

### 2.8 阈值显示测试

### 4.1 核心功能回归测试

每次代码变更后，必须执行以下测试：

| 测试项 | 测试用例 | 最短执行时间 |
|--------|----------|-------------|
| 长事务检测 | 2.1 长事务检测测试 | ~70秒 |
| 大事务检测 | 2.2 大事务检测测试 | ~10秒 |
| 阈值显示 | 2.3 阈值显示测试 | ~5秒 |
| 综合场景 | 3.1 压测场景测试 | ~80秒 |

**总计执行时间**: ~3 分钟

### 4.2 性能基准

| 指标 | 基准值 | 可接受范围 |
|------|--------|-----------|
| 大文件解析速度 | > 1000 events/s | > 500 events/s |
| 内存占用 | < 100MB (20MB binlog) | < 200MB |
| Web响应时间 | < 2秒 | < 5秒 |

### 4.3 已知限制与实现细节

#### 4.3.1 行数统计方法

**实现方式**: GoBinlog 通过统计 ROWS_EVENT 的数量来估算影响行数。

**原理**: 在 MySQL ROW 格式 binlog 中：
- 每个 INSERT/UPDATE/DELETE 操作会生成 1 个 TABLE_MAP_EVENT + N 个 ROWS_EVENT
- 每个 ROWS_EVENT 通常包含 1 行数据
- 因此 ROWS_EVENT 的数量 ≈ 影响行数

**限制**:
- 如果一个 ROWS_EVENT 包含多行数据（批量操作），统计会偏低
- 精确统计需要解析 ROWS_EVENT 内部的列数据结构，实现复杂度较高

#### 4.3.2 大事务 Reason 类型说明

| Reason | 触发条件 | 示例 |
|--------|----------|------|
| **rows** | Rows > 10000 且 Size ≤ 10MB | 15000 行小数据事务 |
| **size** | Rows ≤ 10000 且 Size > 10MB | 2000 行大数据事务 |
| **both** | Rows > 10000 且 Size > 10MB | 20000 行 x 1KB 数据事务 |

#### 4.3.3 MySQL Binlog 时间戳限制

**问题**: MySQL binlog 中，同一事务内的所有事件都使用相同的提交时间戳，而不是实际执行时间。这导致无法直接从事务内部计算执行时长。

**影响**: 长事务检测依赖于事务间的时间间隔。

**解决方案**: GoBinlog 通过测量**事务间的时间间隔**来推断前一个事务的时长：
- 如果事务A的GTID到事务B的GTID之间间隔很大，说明事务A执行了很久
- 因此需要在长事务前后都有其他事务作为参考点

**测试建议**:
1. 在执行长事务之前，先执行几个短事务作为参考
2. 在长事务执行期间，插入一个短事务
3. 这样可以准确计算长事务的持续时间

---

## 5. 快速测试命令

### 5.1 一键执行所有测试

```bash
#!/bin/bash
# quick_test.sh - 快速回归测试脚本

echo "=== GoBinlog 快速回归测试 ==="

# 1. 清空测试表
echo "[1/4] 准备测试环境..."
login57 -e "TRUNCATE sbtest.test_large_tx;" 2>/dev/null

# 2. 长事务测试
echo "[2/4] 执行长事务测试..."
login57 -e "
    INSERT INTO sbtest.test_large_tx (data) VALUES ('before_1');
" 2>/dev/null
login57 -e "CALL sbtest.test_long_transaction();" &
sleep 10
login57 -e "
    INSERT INTO sbtest.test_large_tx (data) VALUES ('during_long_tx');
" 2>/dev/null
sleep 65

# 3. 分析当前 binlog
echo "[3/4] 分析 binlog..."
LATEST_BINLOG=$(login57 -e "SHOW BINARY LOGS;" 2>/dev/null | tail -1 | awk '{print $1}')
./gobinlog analyze -f /data/mysql/5.7/$LATEST_BINLOG 2>&1 | grep -A 5 "Long Transactions"

echo "[4/4] 测试完成！"
```

### 5.2 清理测试数据

```bash
# 清空测试表
login57 -e "TRUNCATE sbtest.test_large_tx;"

# 查看测试数据
login57 -e "
    SELECT COUNT(*) as total_rows,
           MIN(created_at) as first,
           MAX(created_at) as last
    FROM sbtest.test_large_tx;
"
```

---

## 6. 测试验证记录

### 6.1 功能测试验证结果 (2026-01-23)

#### 大事务检测 - 三种 Reason 类型验证

| 测试项 | 存储过程 | 实际数据 | 预期 Reason | 实际 Reason | 结果 |
|--------|----------|----------|-------------|-------------|------|
| rows 触发 | test_large_rows | 15000 行, ~1.5 MB | rows | rows | ✅ |
| size 触发 | test_large_size | 2000 行, ~12 MB | size | size | ✅ |
| both 触发 | test_huge_tx | 20000 行, ~21 MB | both | both | ✅ |

**验证命令**:
```bash
# size 触发验证 (binlog.000157)
./gobinlog analyze -f /data/mysql/5.7/binlog.000157

# both 触发验证 (binlog.000159)
./gobinlog analyze -f /data/mysql/5.7/binlog.000159
```

#### 长事务检测验证

| 测试场景 | 持续时间 | 阈值 | 检测结果 | 结果 |
|----------|----------|------|----------|------|
| test_long_transaction | ~65秒 | 60秒 | Duration: 1m5s | ✅ |

#### 综合压测验证 (Sysbench 8线程)

| 指标 | 值 | 结果 |
|------|-----|------|
| Sysbench TPS | 217.02 | ✅ |
| 总事务数 | 13,035 | ✅ |
| 总查询数 | 260,700 | ✅ |
| 长事务检测 | 正常 | ✅ |
| 大事务检测 | 正常 | ✅ |

---

### 6.2 功能测试验证结果 (2026-01-24)

#### 停止位置(Stop Pos)列验证 (2026-01-24)

| 测试项 | 期望输出 | 实际输出 | 结果 |
|--------|----------|----------|------|
| 长事务 - Stop Pos 列 | 显示 BeginPosition 和 EndPosition | ✅ 正常显示 | ✅ |
| 大事务 - Stop Pos 列 | 显示 BeginPosition 和 EndPosition | ✅ 正常显示 | ✅ |

**示例输出** (binlog.000157):
```
┌──────────────┬──────────────┬─────────────┬─────────┬──────────┬────────────────┐
│ Start Pos    │ Stop Pos     │ Duration    │ Rows    │ Size     │ Table           │
├──────────────┼──────────────┼─────────────┼─────────┼──────────┼────────────────┤
│ 6105308      │ 6106931      │ 56m3s       │ 4       │ 1.6 KB   │ sbtest9 (UPDATE) │
└──────────────┴──────────────┴─────────────┴─────────┴──────────┴────────────────┘
```

#### Rows 格式验证 (2026-01-24)

| 测试项 | 期望格式 | 实际格式 | 结果 |
|--------|----------|----------|------|
| Per-Table Statistics Rows | 带逗号分隔 (如 2,676,480) | 2,676,480 | ✅ |
| 大事务 Rows | 原始数字 | 正常显示 | ✅ |

**示例输出** (binlog.000163):
```
┌─────────────────────┬──────────┬─────────┬──────────┐
│ Table               │ Size     │ Events  │ Rows     │
├─────────────────────┼──────────┼─────────┼──────────┤
│ sbtest.sbtest9      │ 6.0 MB   │ 33456   │ 2,676,480 │
│ sbtest.sbtest5      │ 6.0 MB   │ 33278   │ 2,595,684 │
└─────────────────────┴──────────┴─────────┴──────────┘
```

#### 阈值显示验证 (2026-01-24)

| 测试项 | 期望阈值 | 实际显示 | 结果 |
|--------|----------|----------|------|
| 长事务阈值 | 1m0s | 1m0s | ✅ |
| 大事务阈值 | >10.0K rows or >10.0 MB | >10.0K rows or >10.0 MB | ✅ |

#### Min/Max 速度统计验证 (2026-01-24)

| 测试项 | 检查点 | 结果 |
|--------|--------|------|
| Min != Max | 最小值和最大值不同 | ✅ |
| Time Segments 多条 | 有多个时间分段 | ✅ |
| 自适应窗口 | 固定约20段聚合 | ✅ |

**示例输出** (binlog.000163):
```
Min: 12.2 KB/s, 85.83 events/s
Max: 438.9 KB/s, 3088.95 events/s
Peak: 399.0 KB/s at 2026-01-24 01:11:00 +0800 CST
Time Segments:
┌─────────────────────┬──────────┬──────────┬──────────┬───────────┐
│ Time Range          │ Duration │ Total    │ Bytes/s  │ Events/s  │
├─────────────────────┼──────────┼──────────┼──────────┼───────────┤
│ 01:09:00 - 01:10:00 │  1m0s    │  734.2 KB │  12.2 KB  │    85.8    │
│ 01:10:00 - 01:11:00 │  1m0s    │   2.1 MB  │  35.6 KB  │   423.5    │
│ 01:11:00 - 01:12:00 │  1m0s    │  26.3 MB  │  438.9 KB  │  3089.0    │*
└─────────────────────┴──────────┴──────────┴──────────┴───────────┘
```

#### MySQL 5.7 - 大事务三种类型验证 (binlog.000161)

| 测试项 | 存储过程 | 实际数据 | 预期 Reason | 实际 Reason | 结果 |
|--------|----------|----------|-------------|-------------|------|
| both 触发 | test_huge_tx | 20000 行, 21.4 MB | both | both | ✅ |
| size 触发 | test_large_size | 2000 行, 11.7 MB | size | size | ✅ |
| rows 触发 | test_large_rows | 15000 行, 1.8 MB | rows | rows | ✅ |

**详细输出**:
```
2. Large Transactions   WARNING: Found 3 large transactions
   ┌──────────────┬──────────────┬─────────┬──────────┬────────┬────────────────┐
   │ Start Pos    │ Stop Pos     │ Rows    │ Size     │ Reason │ Table           │
   ├──────────────┼──────────────┼─────────┼──────────┼────────┼────────────────┤
   │ 14124956     │ 46783633     │ 20000   │ 21.4 MB  │ both   │ test_large_tx (INSERT) │
   │ 1879896      │ 23865848     │ 2000    │ 11.7 MB  │ size   │ test_large_tx (INSERT) │
   │ 15836        │ 11093065     │ 15000   │ 1.8 MB   │ rows   │ test_large_tx (INSERT) │
   └──────────────┴──────────────┴─────────┴──────────┴────────┴────────────────┘
```

#### MySQL 5.7 - Sysbench 压力测试 (binlog.000162)

| 指标 | 值 | 结果 |
|------|-----|------|
| 大事务检测 | 15000 rows, 1.8 MB, Reason: rows | ✅ |
| 表统计数量 | 11 张表 (10 sbtest + 1 test_large_tx) | ✅ |
| Min 速度 | 2.5 B/s, 0.03 events/s | ✅ |
| Max 速度 | 198.3 KB/s, 1682.03 events/s | ✅ |
| Time Segments | 2 个 1 分钟分段 | ✅ |
| Peak 速度 | 198.3 KB/s at 00:13:45 | ✅ |

**详细输出**:
```
4. Generation Speed
   Overall: 111.2 KB/s, 943.21 events/s
   Min: 2.5 B/s, 0.03 events/s
   Max: 198.3 KB/s, 1682.03 events/s
   Peak: 198.3 KB/s at 2026-01-24 00:13:45 +0800 CST
   Time Segments:
   ┌─────────────────────┬──────────┬─────────┬──────────┬───────────┐
   │ Time Range          │ Duration │ Total   │ Bytes/s  │ Events/s  │
   ├─────────────────────┼──────────┼─────────┼──────────┼───────────┤
   │ 00:12:45 - 00:13:45 │   1m0s   │  150 B  │    2.5 B │      0.0  │
   │ 00:13:45 - 00:14:45 │   1m0s   │ 11.9 MB │  198.3 KB │   1682.0  │*
   └─────────────────────┴──────────┴─────────┴──────────┴───────────┘
```

#### MySQL 8.0 - 基础功能验证

| 测试项 | 结果 | 备注 |
|--------|------|------|
| 大事务检测 (rows) | ✅ | 15000 rows, 1.9 MB |
| Table 列显示 | ✅ | test_large_tx (INSERT) |
| Min/Max 速度 | ✅ | Min: 32.1 KB/s, Max: 32.1 KB/s |
| Time Segments | ✅ | 1 个时间分段 |

---

## 7. 测试记录模板

### 7.1 测试执行记录

| 日期 | 测试人员 | 测试版本 | 测试项 | 结果 | 备注 |
|------|----------|----------|--------|------|------|
| 2026-01-23 | - | v0.1.0 | 长事务检测 | ✅ 通过 | |
| 2026-01-23 | - | v0.1.0 | 大事务检测 | ✅ 通过 | |
| 2026-01-23 | - | v0.1.0 | 综合压测 | ✅ 通过 | |
| 2026-01-24 | - | v0.1.0 | MySQL 5.7 大事务三种类型 | ✅ 通过 | both/size/rows 全部检测 |
| 2026-01-24 | - | v0.1.0 | MySQL 5.7 Sysbench压测 | ✅ 通过 | Min/Max/TimeSegments 正常 |
| 2026-01-24 | - | v0.1.0 | MySQL 8.0 基础功能 | ✅ 通过 | 大事务检测正常 |
| 2026-01-24 | - | v0.1.0 | Table列+操作类型 | ✅ 通过 | 显示 table (INSERT) |
| 2026-01-24 | - | v0.1.0 | Min/Max速度统计 | ✅ 通过 | Min/Max/Peak 正常显示 |
| 2026-01-24 | Claude | v0.2.0 | Stop Pos列添加 | ✅ 通过 | 长事务/大事务显示Stop Pos |
| 2026-01-24 | Claude | v0.2.0 | Rows格式优化 | ✅ 通过 | 使用逗号分隔(2,676,480) |
| 2026-01-24 | Claude | v0.2.0 | 阈值显示修复 | ✅ 通过 | 修复阈值显示bug(1m0s) |
| 2026-01-24 | Claude | v0.2.0 | Min/Max分离 | ✅ 通过 | Min!=Max,多segments正常 |
| 2026-01-24 | Claude | v0.2.0 | 单元测试 | ✅ 通过 | 核心包测试通过 |
| 2026-01-24 | Claude | v0.2.0 | 自适应窗口+Duration/Total列 | ✅ 通过 | 固定20段聚合,新增Duration/Total列,峰值*标记 |
| 2026-01-24 | Claude | v0.2.0 | Web批量上传+两阶段上传 | ✅ 通过 | 支持多文件选择,Upload→Analyze流程 |
| | | | | | |

### 7.2 Bug 记录

| ID | 发现日期 | 问题描述 | 严重程度 | 状态 | 修复版本 |
|----|----------|----------|----------|------|----------|
| #001 | 2026-01-24 | 长事务阈值显示错误（显示56m3s而非1m0s） | 中 | 已修复 | v0.2.0 |
| #002 | 2026-01-24 | Time Segments只有1条（空窗口停止bug） | 中 | 已修复 | v0.2.0 |
| #003 | 2026-01-24 | Rows格式不清晰（2.7M） | 低 | 已修复 | v0.2.0 |
| #004 | 2026-01-24 | 需要显示每段的总数据量和时长 | 低 | 已修复 | v0.2.0 |

| ID | 发现日期 | 问题描述 | 严重程度 | 状态 | 修复版本 |
|----|----------|----------|----------|------|----------|
| - | - | - | - | - | - |

---

## 附录 A: 默认阈值配置

```go
// internal/config/defaults.go
Thresholds: ThresholdConfig{
    LongTransaction:     60 * time.Second,    // 60 秒
    LargeTransactionRows: 10000,               // 10,000 行
    LargeTransactionSize: 10 * 1024 * 1024,   // 10 MB
}
```

## 附录 B: 退出代码

| 代码 | 含义 |
|------|------|
| 0 | 成功 |
| 1 | 一般错误 |
| 2 | 文件不存在 |
| 3 | 解析错误 |

---

## 8. 测试归档

### 8.1 归档位置

测试结果归档位置: `docs/test-results/`

```
/opt/project/GoBinlog/docs/test-results/
├── test-report-20260124.md    # 2026-01-24 测试报告
└── test-report-YYYYMMDD.md    # 其他测试报告（按日期归档）
```

### 8.2 测试数据保留策略

| 数据类型 | 保留位置 | 保留策略 |
|----------|----------|----------|
| 测试报告 | `docs/test-results/` | 永久保留，按日期归档 |
| Binlog 文件 | `/data/mysql/5.7/binlog.*` | 由 MySQL 自动管理（expire_logs_days） |
| 测试表数据 | `sbtest.test_large_tx` | 定期 TRUNCATE |

### 8.3 生成新测试报告

测试完成后，执行以下命令生成测试报告：

```bash
# 1. 执行所有测试用例（不执行 FLUSH BINARY LOGS）
# 2. 生成测试报告
cat > docs/test-results/test-report-$(date +%Y%m%d).md << 'EOF'
# 复制模板内容...
EOF

# 3. 分析当前 binlog 并保存结果
./build/gobinlog analyze -f /data/mysql/5.7/binlog.XXXXXX > docs/test-results/analysis-$(date +%Y%m%d).txt 2>&1
```

### 8.4 已归档测试报告

| 日期 | 报告文件 | 测试内容 | Binlog 文件 |
|------|----------|----------|-------------|
| 2026-01-24 | test-report-20260124.md | 全功能回归测试 | binlog.000163 |

---

*最后更新: 2026-01-24*
