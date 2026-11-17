# web-path-scan v1.2.0

Web 路径扫描工具，支持字典枚举与自动爬虫两种模式，并发探测目标 Web 服务的有效路径，按状态码与响应特征筛选结果。

## 核心功能

- 目标解析：支持 ip:port、域名、完整 http/https 地址，多目标逗号分隔，外部文件批量载入，自动去重
- HTTP 探测引擎：支持 HTTP/HTTPS，可跳过 TLS 证书校验，自定义 User-Agent 和请求方法
- 字典枚举：加载外部路径字典，拼接至目标地址发起请求，根据状态码筛选有效路径
- 自动爬虫：未指定字典时，从根路径开始提取 href/src 链接，按深度递归扫描
- 流量控制：自定义并发数量、请求超时、请求间隔，降低被防护设备拦截概率
- **结果过滤（v1.2.0）**：按响应长度剔除软404、按 body 关键字排除/保留、抓取页面标题
- **多格式输出（v1.2.0）**：tsv / json / csv，结果含长度、跳转地址、内容类型、标题
- **3xx 目录发现（v1.2.0）**：可选将 3xx 的 Location 纳入爬虫队列

## 项目结构

```
web-path-scan/
├── cmd/web-path-scan/main.go     入口与命令行解析
├── internal/
│   ├── config/                   配置与结果结构
│   ├── target/                   目标解析
│   ├── probe/                    HTTP 探测
│   ├── output/                   输出与日志
│   └── scan/                     字典/爬虫调度与过滤
├── tests/
│   ├── fixtures/server.py        集成测试用 Python HTTP fixture
│   └── integration/              Go 集成测试 + Python 场景测试
├── docs/
│   ├── TESTING.md                测试文档
│   └── CHANGELOG.md              更新记录
├── bin/
│   └── web-path-scan.exe         发布二进制（已入库，可直接使用）
├── _legacy/                      旧版源码（不参与构建，仅备查）
└── go.mod
```

零第三方依赖，无需 go.sum。

> **二进制位置说明**：可执行文件统一位于 `bin/web-path-scan.exe`。
> 仓库根目录不再存放 exe；历史版本遗留在根目录的 `web-path-scan.exe` 已于 v1.2.0 清理。

## 编译

```bash
cd web-path-scan
go build -o bin/web-path-scan.exe ./cmd/web-path-scan
```

仓库已入库一份 windows/amd64 构建产物 `bin/web-path-scan.exe`，克隆后可直接运行，无需本地编译：

```bash
bin/web-path-scan.exe -h
```

自行编译时请保持输出路径为 `bin/web-path-scan.exe`，以保证与文档、测试脚本（`tests/integration/*.py` 默认读取该路径）一致。

## 命令行参数

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `-targets` | string | - | 目标地址，多个使用逗号分隔 |
| `-file` | string | - | 加载目标列表文件 |
| `-wordlist` | string | - | 路径字典文件路径；留空则使用自动爬虫模式 |
| `-method` | string | GET | HTTP 请求方法 |
| `-ua` | string | - | 自定义 User-Agent |
| `-skip-verify` | bool | false | 跳过 TLS 证书校验 |
| `-status-code` | string | 200,201,301,302,401,403,500 | 有效状态码列表，逗号分隔 |
| `-timeout` | int | 3000 | HTTP 请求超时 (ms) |
| `-concurrency` | int | 20 | 并发协程数量（最大 100） |
| `-delay` | int | 0 | 请求间隔毫秒数 |
| `-outfile` | string | - | 探测结果写入本地文件 |
| `-crawl-depth` | int | 3 | 爬虫最大深度（仅自动模式） |
| `-verbose` | bool | false | 输出 DEBUG 日志到 stderr |
| `-exclude-size` | int64 | 0 | 响应体长度等于该值时排除（软404），0 不启用 |
| `-filter-string` | string | - | 响应体包含该字符串时排除 |
| `-match-string` | string | - | 响应体必须包含该字符串才保留 |
| `-title` | bool | false | 抓取页面 `<title>` 作为附加列 |
| `-format` | string | tsv | 输出格式：tsv / json / csv |
| `-follow-redirect` | bool | false | 3xx 时解析 Location 并纳入爬虫队列 |

## 使用示例

### 字典扫描

```bash
# 单目标扫描
bin/web-path-scan.exe -targets http://192.168.1.1 -wordlist dict.txt

# 多目标扫描
bin/web-path-scan.exe -targets 192.168.1.1:8080,10.0.0.1 -wordlist dict.txt

# 自定义状态码过滤和并发
bin/web-path-scan.exe -targets https://example.com -wordlist dict.txt -status-code 200,403 -concurrency 50

# 跳过证书校验 + 自定义 UA + 请求间隔
bin/web-path-scan.exe -targets https://192.168.1.1 -wordlist dict.txt -skip-verify -ua "Mozilla/5.0" -delay 100
```

### 自动爬虫

```bash
# 不指定字典，自动爬取根路径并递归
bin/web-path-scan.exe -targets http://192.168.1.1

# 指定爬虫深度
bin/web-path-scan.exe -targets http://192.168.1.1 -crawl-depth 2

# 跟随 3xx Location 继续深入
bin/web-path-scan.exe -targets http://192.168.1.1 -crawl-depth 3 -follow-redirect
```

### 结果过滤（v1.2.0）

```bash
# 软404：先不加过滤跑一次，看到长度为 1234 的无效页，再排除该长度
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt -exclude-size 1234

# 排除含 "Not Found" 的页面，同时只保留含 "admin" 的页面
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt \
  -filter-string "Not Found" -match-string "admin"

# 抓取标题便于人工判读
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt -title
```

### 输出格式（v1.2.0）

```bash
# 默认 tsv
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt

# JSON 每行一个对象，便于管道处理
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt -format json

# CSV
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt -format csv -title
```

### 文件输入与结果输出

```bash
# 从文件加载目标
bin/web-path-scan.exe -file targets.txt -wordlist dict.txt

# 结果写入文件
bin/web-path-scan.exe -targets http://example.com -wordlist dict.txt -outfile result.txt
```

## 字典文件格式

每行一个路径，以 / 开头或直接写路径名均可，支持 # 注释与空行：

```
/admin
/login.php
/config.bak
# 注释行
/robots.txt
```

## 输出格式

### tsv（默认）

stdout 每行一条结果，制表符分隔 7 列：

```
目标地址	路径	状态码	响应长度	跳转地址	内容类型	页面标题
```

示例：

```
http://192.168.1.1	/admin	200	5231		text/html; charset=utf-8	Admin Login
http://192.168.1.1	/login.php	302	0	/dashboard	text/html	 
http://192.168.1.1	/robots.txt	200	128		text/plain	
```

### json

每行一个 JSON 对象，字段：`target`、`path`、`status_code`、`length`、`location`、`content_type`、`title`（空值字段省略）。

```json
{"target":"http://192.168.1.1","path":"/admin","status_code":200,"length":5231,"content_type":"text/html; charset=utf-8","title":"Admin Login"}
```

### csv

7 列，顺序同 tsv；含逗号、引号、换行的字段自动加引号并转义。

## 测试

```bash
# 单元测试
go test ./... -count=1

# 集成测试（自动构建二进制并启动 Python fixture）
go test -tags=integration ./tests/integration/ -v -count=1

# Python 多场景测试
go build -o bin/web-path-scan.exe ./cmd/web-path-scan
python tests/integration/scenario_test.py
```

当前基线：单元 PASS、集成 18/18 PASS、场景 20/20 PASS。详见 [docs/TESTING.md](docs/TESTING.md)，版本变更见 [docs/CHANGELOG.md](docs/CHANGELOG.md)。

## 注意事项

- stdout 仅输出结果数据，所有日志和错误信息输出到 stderr
- 仅支持 IPv4
- 不支持 Cookie、HTTP 代理
- 自动爬虫只提取 href/src 链接，不执行 JavaScript
- 默认不跟随重定向；`-follow-redirect` 仅将 Location 纳入爬虫队列，不改变状态码输出
- 使用 `-filter-string` / `-match-string` / `-title` 时，对命中状态码的路径会额外读取一次 body（上限 1MB），请求数可能翻倍
- tsv/csv 输出为 7 列，与 v1.1.0 的 3 列不兼容，下游脚本请适配

## 许可

MIT License

## 法律声明

本工具仅用于个人网络安全研究和授权的渗透测试，严禁用于任何违法犯罪活动。使用者需遵守所在国家/地区的法律法规，并自行承担所有责任。