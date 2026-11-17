# 更新记录 (CHANGELOG)

本项目遵循语义化版本。格式参考 Keep a Changelog。

## [v1.2.0] - 2026-11-17

### 新增
- **包结构规范化**：源码迁入 `cmd/web-path-scan/` 与 `internal/{config,target,probe,output,scan}/`，按职责分包；module 名 `web-path-scan` 不变，零第三方依赖，无 go.sum。
- **3xx 目录发现**：新增 `-follow-redirect`，3xx 响应的 Location 纳入爬虫队列（受 `-crawl-depth` 约束）。
- **DEBUG 日志开关**：新增 `-verbose`，默认关闭；关闭时 stderr 仅保留启动/完成日志。
- **软404 过滤**：新增 `-exclude-size <字节>`，响应长度等于该值时剔除。
- **关键字过滤**：新增 `-filter-string`（含则排除）、`-match-string`（不含则排除）。
- **页面标题**：新增 `-title`，抓取 `<title>` 作为附加列。
- **输出增强**：结果增加 Length、Location、Content-Type、Title 列（tsv 由 3 列扩为 7 列）。
- **多格式输出**：新增 `-format tsv|json|csv`，默认 tsv；CSV 自动转义逗号/引号/换行。
- **测试体系**：新增单元测试、Go 集成测试（`-tags=integration`，18 用例）、Python 场景测试（20 场景）、Python fixture 服务器。
- **文档**：新增 `docs/TESTING.md`、`docs/CHANGELOG.md`。

### 修复
- `extractPaths` 在 main 与 probe 中重复解析同一 body → 每 URL 仅解析一次。
- `normalizePath` 未处理 `./`、`../` → 改用 `path.Clean`，并剥离 `#fragment` 与 `data:`/`javascript:`/`mailto:` 链接。
- 字典与目标文件读取的 `bufio.Scanner` 64KB 行上限 → 提升至 1MB。
- 字典模式 `Probe` 成功路径不输出 DEBUG，导致 `-verbose` 在字典模式无效 → 已补。
- main.go 末尾 `ms` 辅助函数类型笔误、缺失 `time` 导入与 `parseStatusCodes` → 已修正。

### 变更
- **输出列数由 3 列扩为 7 列**（tsv/csv）。下游若按固定 3 列解析需适配；如需旧格式可后续增加 `-format legacy`。
- 旧根目录 5 个 .go 与旧 fixture server.go 移入 `_legacy/`，不参与构建，保留以便回退（未删除）。
- fixture 服务器由 Go 改为 Python（`tests/fixtures/server.py`），规避测试二进制被杀软误报。

### 兼容性
- 原有 13 个 CLI 参数全部保留，语义未变（`-h` 中顺序可能变化）。
- 默认 `-format tsv`，但列数变化见"变更"。

### 测试结果
- 单元测试：PASS（40+ 子用例）
- Go 集成测试：18/18 PASS
- Python 场景测试：20/20 PASS

## [v1.1.0] - 2026-08-21（历史）

### 变更
- 字典模式与自动爬虫模式；并发探测、超时、间隔控制。
- 目标解析支持 ip:port/域名/完整 URL、多目标逗号分隔、文件载入、去重。
- 结果输出 target\\tpath\\tcode；日志走 stderr；支持 `-outfile`。

## [v1.0.0] - 2026-07-30（历史）

### 新增
- 初始版本：基础 HTTP 路径探测、字典枚举。
## [v1.2.1] - 2026-11-17

### 新增（仅测试与文档，无产品代码变更）
- **多维扩展测试** `tests/integration/extended_test.py`：24 用例，覆盖自签 HTTPS、gzip、chunked、大/空 body、慢响应与超时、循环链接、深目录、300 链接规模、HTML 实体/超长/非 UTF-8 标题与 body、状态码与过滤组合、参数钳制、异常路径、POST 与多目标。
- **fixture 服务器增强**：新增 HTTPS 端口（自签证书）与上述全部端点；HTTP/HTTPS 双端口并发；QuietServer 额外抑制 SSLError。
- **自签证书** `tests/fixtures/certs/`（CN/SAN=127.0.0.1，3650 天），用于真实 TLS 校验测试。
- **文档**：TESTING.md 增第 10 章"多维扩展测试"，含维度设计表、24 用例结果表、用例缺陷记录。

### 变更
- fixture 根页新增 `<a href="/many">` 链接（供 MD-08 提取 300 子链接）。

### 测试结果
- 单元：PASS
- Go 集成：18/18 PASS
- Python 场景：20/20 PASS
- Python 多维扩展：24/24 PASS

### 说明
本轮修正的 3 处失败（MD-08/MD-13/MD-22）均为测试用例设计缺陷，产品行为符合预期，已在 TESTING.md 10.3 记录。

## [未发布]

### 变更
- **二进制统一存放于 `bin/`**：清理仓库根目录的历史 `web-path-scan.exe`（v1.1.0 产物，8.97MB），发布二进制仅保留 `bin/web-path-scan.exe`，并已入库。
- `.gitignore` 调整为仅放行 `bin/web-path-scan.exe`，其余 `bin/*` 与 `*.exe` 继续忽略；测试自签证书与私钥继续忽略。
- README 补充二进制位置说明与克隆后直接运行方式；RELEASE-v1.2.0 更新为实际入库二进制的 SHA256。
## [v1.2.2] - 2026-11-17

### 修复（正确性）
- **BUG-1 长度失真**：`Probe` 用 `Content-Length`、`ProbeFull` 用实际字节（且被 1MB 上限截断），同一路径开/不开 `-title` 长度不一致，导致 `-exclude-size` 基线失效。现统一取值规则：服务端声明长度优先采用，未声明时按实际读取字节计数。
- **BUG-2 长度 -1**：chunked 与 gzip 响应无 `Content-Length`，原实现输出 `-1`，`-exclude-size` 对其完全失效。现按实际读取字节数计数，输出真实长度。
- **BUG-3 `-title` 开关失效**：爬虫模式 `crawl()` 无条件填充标题，`-title` 关不掉。现标题仅在 `-title` 开启时填充，与字典模式一致。

### 变更（架构）
- **采集与判断分离**：`Probe` + `ProbeFull` 两条采集路径合并为单一 `Fetch(target, path, wantBody)`；`Filter.keep` 改为纯函数 `Filter.Decide(target, path, Response)`，不再触发任何网络请求。
- **消除二次请求（BUG-5）**：字典模式开 `-filter-string` / `-match-string` / `-title` 时，原实现先 `Probe` 再 `ProbeFull`，请求翻倍。现单次 `Fetch` 拿全，请求数减半。
- `probe.Response` 新增 `Truncated` 字段，标记 body 是否因 1MB 上限截断。
- `Filter` 新增 `NeedBody()`，由规则自动决定是否读 body。

### 测试
- 单元测试更新至新 API，新增 `TestFilterTitleOnlyWhenEnabled`、`TestDecideLengthPassthrough`、`TestNeedBody` 锁定修复。
- 多维扩展测试新增 MD-25~MD-31 共 7 个 bug 回归用例。
- 结果：单元 PASS、Go 集成 18/18、场景 20/20、多维 31/31，`go vet` 干净。

### 兼容性
- CLI 参数无变化，输出列数不变（7 列）。
- 行为变化：chunked/gzip 路径的长度由 `-1` 变为真实字节数；爬虫模式不再无条件输出标题。依赖旧行为的脚本需注意。