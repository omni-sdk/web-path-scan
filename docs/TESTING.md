# 测试文档 (TESTING)

版本对应：web-path-scan v1.2.0
最后更新：2026-11-17

## 1. 测试分层

| 层级 | 位置 | 技术 | 数量 | 目的 |
|------|------|------|------|------|
| 单元测试 | `internal/*/**_test.go`、`cmd/**/**_test.go` | Go testing | 40+ 子用例 | 私有纯函数逻辑正确性，无网络 |
| 集成测试 | `tests/integration/integration_test.go` | Go testing + build tag `integration` | 18 用例 (IT-01~IT-18) | 真实 HTTP 交互，端到端验证二进制 |
| 场景测试 | `tests/integration/scenario_test.py` | Python 3 标准库 | 20 场景 (SC-01~SC-20) | 多参数组合、CLI 端到端、真实进程 |

测试夹具统一由 `tests/fixtures/server.py` 提供（纯 Python，避免编译产物被杀软误报）。固定端口：Go 集成用 18080，Python 场景用 18081。

## 2. 运行方式

```bash
# 单元测试
go test ./... -count=1

# 集成测试（自动构建二进制 + 启动 Python fixture）
go test -tags=integration ./tests/integration/ -v -count=1

# Python 场景测试（需先构建 bin/web-path-scan.exe）
go build -o bin/web-path-scan.exe ./cmd/web-path-scan
python tests/integration/scenario_test.py
# 加 -v 打印每条实际命令
python tests/integration/scenario_test.py -v
```

前置条件：Go 1.26+、Python 3.8+；端口 18080/18081 未被占用。

## 3. Fixture 服务端点

| 路径 | 状态码 | 说明 |
|------|--------|------|
| `/` | 200 | 根页，含 href/src 链接、锚点、javascript 链接 |
| `/a` | 200 | 标题 "Page A" |
| `/redir` | 302 | Location: /target |
| `/target` | 200 | 标题 "Target Page" |
| `/soft404` | 200 | 固定长度 14 字节，模拟软404 |
| `/needle` | 200 | 含关键字 SECRET_NEEDLE |
| `/headers` | 200 | 回显请求 User-Agent (JSON) |
| `/post` | GET→405 / POST→200 | 验证 -method |
| `/img.png` | 200 | image/png |
| 其它 | 404 | 未定义路径 |

## 4. 单元测试用例表

| 包 | 测试函数 | 覆盖点 |
|----|----------|--------|
| target | TestNormalize | 补协议头、去尾斜杠、空串、空格（8 子用例） |
| target | TestParseCommaSeparated | 逗号分隔 + 去重 + 空格 |
| target | TestParseEmpty | 无有效目标报错 |
| scan | TestNormalizePath | 绝对/相对/`./`/`../`/fragment/javascript/mailto/data/外链（13 子用例） |
| scan | TestExtractPaths | href+src 提取、去重、跳过锚点/javascript/mailto |
| scan | TestExtractPathsEmpty | 空 HTML |
| scan | TestFilterCodeMatch | 状态码命中 |
| scan | TestFilterExcludeSize | 软404 长度剔除 |
| scan | TestFilterFilterString | 关键字排除 |
| scan | TestFilterMatchString | 关键字必须命中 |
| scan | TestFilterTitleFill | 标题填充 |
| probe | TestExtractTitle | 大小写/属性/空白压缩/多行/空（7 子用例） |
| probe | TestExtractTitleTruncate | 超长标题截断 120 |
| output | TestCsvField | 逗号/引号/换行转义 |
| output | TestWriteTSV / JSON / CSV | 三种格式输出结构 |
| main | TestParseStatusCodes | 正常/空格/非法/越界/默认（6 子用例） |

结果：全部 PASS。

## 5. 集成测试用例表（真实 HTTP）

| ID | 用例 | 预期 | 实测 |
|----|------|------|------|
| IT-01 | `-h` 帮助 | 19 个参数齐全 | PASS |
| IT-02 | 字典模式 tsv | 2 行 × 7 列，命中 /a /target | PASS |
| IT-03 | 状态码过滤 | 默认滤 404；`-status-code 404` 输出 | PASS |
| IT-04 | 爬虫 depth=1 | 含 /a /redir /soft404 /needle /img.png，不含 /target | PASS |
| IT-05 | `-follow-redirect` | depth=2 可达 /target | PASS |
| IT-06 | `-title` | /a 标题列 = Page A | PASS |
| IT-07 | `-format json` | 合法 JSON，字段正确 | PASS |
| IT-08 | `-format csv` | 7 字段，标题正确 | PASS |
| IT-09 | `-exclude-size` | 按实测长度剔除 /soft404 | PASS |
| IT-10 | `-filter-string` | 剔除含 NOT FOUND 的 /soft404 | PASS |
| IT-11 | `-match-string` | 仅保留含 SECRET_NEEDLE 的 /needle | PASS |
| IT-12 | `-verbose` | 默认无 DEBUG，开启后有 | PASS |
| IT-13 | `-outfile` | 文件内容与 stdout 一致 | PASS |
| IT-14 | `-concurrency` | 回显 workers=7 | PASS |
| IT-15 | `-timeout` | 不可达目标无输出且 <20s 返回 | PASS |
| IT-16 | `-ua` | 服务端回显 UA，match-string 验证 | PASS |
| IT-17 | `-method` | GET→405，POST→200 | PASS |
| IT-18 | 多目标+`-file` | 去重后 1 行 | PASS |

结果：18/18 PASS。

## 6. Python 场景测试用例表

| ID | 场景 | 预期 | 实测 |
|----|------|------|------|
| SC-01 | 帮助含全部参数 | 19 参数齐全 | PASS |
| SC-02 | 字典模式 tsv 7 列 | 2 行 × 7 列 | PASS |
| SC-03 | 状态码默认过滤与放行 | 默认空，显式 404 输出 | PASS |
| SC-04 | 爬虫 depth=1 不跟随 302 | 不含 /target | PASS |
| SC-05 | follow-redirect 深入 | 含 /target | PASS |
| SC-06 | title 填充 | Page A | PASS |
| SC-07 | json 合法 | path/status/title 正确 | PASS |
| SC-08 | csv 7 字段 | 字段正确 | PASS |
| SC-09 | exclude-size 剔除软404 | 输出为空 | PASS |
| SC-10 | filter-string | 排除 soft404 保留 /a | PASS |
| SC-11 | match-string | 保留 needle 排除 /a | PASS |
| SC-12 | verbose 开关 | 默认无，开启有 DEBUG | PASS |
| SC-13 | outfile 一致 | 文件=stdout | PASS |
| SC-14 | concurrency 回显 | workers=7 | PASS |
| SC-15 | timeout 快速失败 | 无输出且 <20s | PASS |
| SC-16 | ua 真实送达 | match 命中；无 ua 为空 | PASS |
| SC-17 | method POST | GET 405 / POST 200 | PASS |
| SC-18 | 多目标去重 | 1 行 | PASS |
| SC-19 | 字典注释与补斜杠 | 仅 /a 1 行 | PASS |
| SC-20 | 组合场景 | json+title+filter+并发+verbose 全生效 | PASS |

结果：20/20 PASS。

## 7. 测试中发现并修复的缺陷

| 缺陷 | 发现用例 | 修复 |
|------|----------|------|
| 字典模式 `Probe` 成功路径不打印 DEBUG，`-verbose` 无效 | IT-12 | probe.go Probe 增加 verbose 输出 |
| `-follow-redirect` 用例深度不足（用例缺陷，非产品） | IT-05 | 用例改为 depth=2 |
| `-h` 输出在 stderr，断言只看 stdout（用例缺陷） | IT-01 | 断言合并 stdout+stderr |
| Python fixture 客户端断连产生大量堆栈噪音 | 观察 | 自定义 QuietServer 抑制 ConnectionResetError |
| 场景脚本 subprocess 按 GBK 解码 UTF-8 失败导致 stdout=None | SC-01 | 显式 encoding=utf-8, errors=replace |

## 8. 已知测试限制

- `-skip-verify` 仅验证 https 链路连通性，未构造自签证书做严格校验（需额外证书生成，属后续增强）。
- 未覆盖 IPv6、代理、Cookie（产品本身未实现）。
- 性能/压力（高并发下服务端 QPS 上限）未纳入断言，仅功能正确性。
- 时间敏感用例（IT-15/SC-15）阈值设为 20s，避免慢环境误判。

## 9. 回归基线

截至 v1.2.0：单元 PASS、集成 18/18 PASS、场景 20/20 PASS。任何改动需保持三级全绿。
## 10. 多维扩展测试（v1.2.1 增补）

位置：`tests/integration/extended_test.py`（Python 标准库，自管理 HTTP 18091 + 自签 HTTPS 18491）
前置：`openssl` 生成 `tests/fixtures/certs/{cert,key}.pem`（已生成，CN/SAN=127.0.0.1，有效期 3650 天）

运行：
```bash
python tests/integration/extended_test.py        # 汇总
python tests/integration/extended_test.py -v     # 含每条命令与实际断言上下文
```

### 10.1 维度设计

| 维度 | 覆盖点 | 用例 |
|------|--------|------|
| 传输协议 | 自签 HTTPS 默认失败、`-skip-verify` 成功 | MD-01 |
| 响应编码 | gzip、chunked 传输正常解析 | MD-04、MD-05 |
| 响应体量 | 约 2MB 大 body、0 字节空 body | MD-03、MD-09 |
| 时序 | 慢响应 + timeout 生效、`-delay` 实际耗时 | MD-02、MD-23 |
| 递归安全 | 循环链接不无限递归、深目录 depth 边界 | MD-06、MD-07 |
| 规模 | 单页 300 链接不丢失不崩溃 | MD-08 |
| 文本边界 | HTML 实体标题、超长标题截断 120、非 UTF-8 body | MD-10、MD-11、MD-12 |
| 过滤组合 | 403/500 状态码、filter+match 与 AND 语义、`-exclude-size 0` 不启用 | MD-13、MD-14、MD-15 |
| 参数钳制 | concurrency 200→100、0→1 | MD-16、MD-17 |
| 异常路径 | 无有效目标、空字典、字典不存在、outfile 目录不存在 | MD-18~MD-21 |
| 方法/多目标 | POST 字典模式、HTTP+HTTPS 双目标 | MD-22、MD-24 |

### 10.2 用例结果表

| ID | 用例 | 预期 | 实测 |
|----|------|------|------|
| MD-01 | 自签 HTTPS | 默认无输出；`-skip-verify` 命中 200 | PASS |
| MD-02 | 慢响应 + timeout | 500ms 超时无输出且 <8s；5000ms 命中 | PASS |
| MD-03 | 约 2MB 大 body | 退出码 0，命中 /big | PASS |
| MD-04 | gzip | 命中且标题=Gzip Page | PASS |
| MD-05 | chunked | 命中且标题=Chunked | PASS |
| MD-06 | 循环链接 | depth=10 仍 <15s 结束，行数≤4 | PASS |
| MD-07 | 深目录 depth | depth=4 行数≥depth=2 | PASS |
| MD-08 | 300 链接 | 提取 ≥290 个 /m* | PASS |
| MD-09 | 空 body | 命中且长度=0 | PASS |
| MD-10 | HTML 实体标题 | 标题保留 `a &amp; b` 原样 | PASS |
| MD-11 | 超长标题 | 截断为 120 字符 | PASS |
| MD-12 | 非 UTF-8 body | 不崩溃，仍命中 | PASS |
| MD-13 | 403/500 过滤 | 默认含 403/500；`-status-code 200` 排除 | PASS |
| MD-14 | `-exclude-size 0` | 不启用过滤，空 body 仍输出 | PASS |
| MD-15 | filter+match AND | needle 保留，a 与 soft404 剔除 | PASS |
| MD-16 | concurrency=200 | 钳制 workers=100 | PASS |
| MD-17 | concurrency=0 | 钳制 workers=1，仍正常 | PASS |
| MD-18 | 无有效目标 | 退出码非0，报 no valid targets | PASS |
| MD-19 | 空字典 | 退出码 0，Loaded 0 paths，无输出 | PASS |
| MD-20 | 字典不存在 | 退出码非0，报 failed to load wordlist | PASS |
| MD-21 | outfile 目录不存在 | 不崩溃，stdout 正常，stderr 警告 | PASS |
| MD-22 | POST 字典模式 | POST→200，GET→405 | PASS |
| MD-23 | `-delay` 耗时 | 5 路径×200ms ≥0.9s | PASS |
| MD-24 | HTTP+HTTPS 双目标 | 两个 target 均出现在结果 | PASS |

结果：24/24 PASS。

### 10.3 本轮发现的用例缺陷（产品行为正确）

| 用例 | 原断言 | 问题 | 修正 |
|------|--------|------|------|
| MD-08 | depth=1 期望提取 /m* | 字典模式不递归，根页无 /m* 链接 | fixture 根页加 /many 链接，改 depth=2 |
| MD-13 | 默认应排除 403/500 | 默认状态码集本就含 403、500（README 已写明） | 改为断言默认含、`-status-code 200` 时排除 |
| MD-22 | POST 爬虫根路径应 200 | fixture 根路径 POST 返回 404，属正常 | 改为字典模式验证 /post |

以上均为测试设计问题，非产品缺陷；修正后全绿。

### 10.4 回归基线更新

| 层级 | 数量 | 结果 |
|------|------|------|
| 单元测试 | 40+ 子用例 | PASS |
| Go 集成测试 | 18 | 18/18 PASS |
| Python 场景测试 | 20 | 20/20 PASS |
| Python 多维扩展 | 24 | 24/24 PASS |

总计 62+ 用例，全部通过。

### 10.5 Bug 回归用例（v1.2.2）

| ID | 对应缺陷 | 断言 | 实测 |
|----|---------|------|------|
| MD-25 | BUG-2 长度 -1 | chunked/gzip 长度 >0 且 ≠ -1 | PASS |
| MD-26 | BUG-1 长度失真 | 开/不开 `-title` 时 /big 长度一致且 >1MB | PASS |
| MD-27 | BUG-1 影响 exclude-size | 开 `-title` 时 `-exclude-size` 仍能排除 | PASS |
| MD-28 | BUG-3 title 关不掉 | 爬虫无 `-title` 时标题为空 | PASS |
| MD-29 | BUG-3 title 开关 | 爬虫加 `-title` 时标题=Page A | PASS |
| MD-30 | BUG-5 二次请求 | 多过滤参数组合仍快速返回且结果正确 | PASS |
| MD-31 | 两模式一致性 | 字典与爬虫对 /a 的长度、Location 相同 | PASS |

多维扩展测试总数更新为 31，全部通过。

### 10.6 v1.2.2 修复前后对比（实测证据）

| 场景 | 修复前 | 修复后 |
|------|--------|--------|
| `/big` 裸跑 | 2097188 | 2097188 |
| `/big` 加 `-title` | **1048576（截断）** | 2097188 |
| `/chunked` 长度 | **-1** | 47 |
| `/gzip` 长度 | **-1** | 2037 |
| 爬虫无 `-title` 标题 | **Root Page（错误填充）** | 空 |
| 开过滤参数请求数 | 2× | 1× |