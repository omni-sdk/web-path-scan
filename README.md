# web-path-scan v1.0.0

Web 路径爆破工具，并发探测目标 Web 服务的有效路径，输出状态码匹配的路径列表。

## 核心功能

- 目标解析：支持 ip:port、域名、完整 http/https 地址，多目标逗号分隔，外部文件批量载入，自动去重
- HTTP 探测引擎：支持 HTTP/HTTPS，可跳过 TLS 证书校验，自定义 User-Agent 和请求方法
- 字典枚举：加载外部路径字典，拼接至目标地址发起请求，根据状态码筛选有效路径
- 流量控制：自定义并发数量、请求超时、请求间隔，降低被防护设备拦截概率

## 编译

```bash
cd web-path-scan
go build -o web-path-scan .
```

## 命令行参数

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `-targets` | string | - | 目标地址，多个使用逗号分隔 |
| `-file` | string | - | 加载目标列表文件 |
| `-wordlist` | string | 必填 | 路径字典文件路径 |
| `-method` | string | GET | HTTP 请求方法 |
| `-ua` | string | - | 自定义 User-Agent |
| `-skip-verify` | bool | false | 跳过 TLS 证书校验 |
| `-status-code` | string | 200,201,301,302,401,403 | 有效状态码列表，逗号分隔 |
| `-timeout` | int | 3000 | HTTP 请求超时 (ms) |
| `-concurrency` | int | 20 | 并发协程数量（最大 100） |
| `-delay` | int | 0 | 请求间隔毫秒数 |
| `-outfile` | string | - | 探测结果写入本地文件 |

## 使用示例

### 基础扫描

```bash
# 单目标扫描
./web-path-scan -targets http://192.168.1.1 -wordlist dict.txt

# 多目标扫描
./web-path-scan -targets 192.168.1.1:8080,10.0.0.1 -wordlist dict.txt
```

### 自定义参数

```bash
# 自定义状态码过滤和并发
./web-path-scan -targets https://example.com -wordlist dict.txt -status-code 200,403 -concurrency 50

# 跳过证书校验 + 自定义 UA + 请求间隔
./web-path-scan -targets https://192.168.1.1 -wordlist dict.txt -skip-verify -ua "Mozilla/5.0" -delay 100
```

### 文件输入与结果输出

```bash
# 从文件加载目标
./web-path-scan -file targets.txt -wordlist dict.txt

# 结果写入文件
./web-path-scan -targets http://example.com -wordlist dict.txt -outfile result.txt
```

## 字典文件格式

每行一个路径，以 / 开头或直接写路径名均可，支持 # 注释：

```
/admin
/login.php
/config.bak
# 注释行
/robots.txt
```

## 输出格式

stdout 每行一条结果，制表符分隔：

```
目标地址	路径	HTTP状态码
```

示例：

```
http://192.168.1.1	/admin	200
http://192.168.1.1	/login.php	302
http://192.168.1.1	/robots.txt	200
```

## 注意事项

- stdout 仅输出结果数据，所有日志和错误信息输出到 stderr
- 仅支持 IPv4
- 基础版本不支持 Cookie、HTTP 代理、递归目录扫描

## 许可

MIT License


## 法律声明
本工具仅用于个人网络安全研究和授权的渗透测试，严禁用于任何违法犯罪活动。使用者需遵守所在国家/地区的法律法规，并自行承担所有责任。