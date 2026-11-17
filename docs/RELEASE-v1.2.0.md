# Release v1.2.0

发布日期：2026-11-17
提交：ad1e7d4
标签：v1.2.0（已推送 origin/gitee 与 gitcode）

## 亮点

- 包结构规范化为 `cmd/` + `internal/{config,target,probe,output,scan}`，零第三方依赖
- 新增 7 个实用参数：`-verbose` `-exclude-size` `-filter-string` `-match-string` `-title` `-format` `-follow-redirect`
- 输出由 3 列扩为 7 列，支持 tsv / json / csv
- 修复 5 个既有缺陷，补齐 62+ 用例的四级测试体系

## 二进制

- 文件：`bin/web-path-scan.exe`（已入库，见提交 `2870236`）
- 大小：6,518,784 字节
- SHA256：`d6fdeb3d7683b7787f055792b47b2dcd30a849712ababced750afee0ca0eb931`
- 构建：`go build -trimpath -ldflags "-s -w" -o bin/web-path-scan.exe ./cmd/web-path-scan`
- 平台：windows/amd64，Go 1.26.2
- 说明：仓库根目录的历史二进制 `web-path-scan.exe` 已清理，统一由 `bin/` 存放

## 新增功能

| 参数 | 说明 |
|------|------|
| `-verbose` | 输出 DEBUG 日志到 stderr |
| `-exclude-size` | 响应体长度等于该值时排除（软404），0 不启用 |
| `-filter-string` | 响应体包含该字符串时排除 |
| `-match-string` | 响应体必须包含该字符串才保留 |
| `-title` | 抓取 `<title>` 作为附加列 |
| `-format` | 输出格式 tsv/json/csv，默认 tsv |
| `-follow-redirect` | 3xx 时解析 Location 并入爬虫队列 |

## 修复

- 字典模式 `Probe` 成功路径不打印 DEBUG，导致 `-verbose` 失效
- `extractPaths` 重复解析同一 body
- `normalizePath` 未处理 `./` `../` 与 `#fragment`
- 字典/目标文件读取的 64KB 行限制提升至 1MB
- main.go `ms` 函数类型笔误、缺 `time` 导入与 `parseStatusCodes`

## 兼容性

- 原有 13 个 CLI 参数全部保留，语义未变
- **tsv/csv 由 3 列扩为 7 列**：target / path / status_code / length / location / content_type / title
- 下游按固定 3 列解析的脚本需适配

## 测试

| 层级 | 数量 | 结果 |
|------|------|------|
| 单元测试 | 40+ 子用例 | PASS |
| Go 集成测试 | 18 | 18/18 PASS |
| Python 场景测试 | 20 | 20/20 PASS |
| Python 多维扩展 | 24 | 24/24 PASS |

复跑：
```bash
go test ./... -count=1
go test -tags=integration ./tests/integration/ -count=1
python tests/integration/scenario_test.py
python tests/integration/extended_test.py
```

## 已知限制

- 仅 IPv4；不支持 Cookie、HTTP 代理
- 自动爬虫只提取 href/src，不执行 JavaScript
- `-filter-string` / `-match-string` / `-title` 会对命中路径额外读取 body（上限 1MB），请求数可能翻倍
- 测试用自签证书由脚本自动生成，不入库

## 文档

- [README](../README.md)
- [测试文档](TESTING.md)
- [更新记录](CHANGELOG.md)
- [LICENSE](../LICENSE)