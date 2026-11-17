// Package probe 提供 HTTP 探测引擎
package probe

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"web-path-scan/internal/config"
)

const (
	maxBodyBytes  = 1024 * 1024 // 保存 body 上限 1MB
	drainLimit    = 64 * 1024   // 无需 body 且长度已知时，最多读这么多用于复用连接
)

// Prober HTTP 探测器
type Prober struct {
	client    *http.Client
	method    string
	userAgent string
	verbose   bool
}

// Response 探测返回的完整信息
type Response struct {
	Code        int
	Body        string // 仅 wantBody 时填充，上限 1MB
	Length      int64  // 响应体真实长度；未知长度时为实际读取字节数
	Truncated   bool   // body 是否因 1MB 上限被截断
	Location    string
	ContentType string
}

var reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// New 创建探测器
func New(cfg config.Config) *Prober {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.SkipVerify},
	}
	client := &http.Client{
		Timeout:   cfg.Timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // 不跟随重定向
		},
	}
	return &Prober{
		client:    client,
		method:    cfg.Method,
		userAgent: cfg.UserAgent,
		verbose:   cfg.Verbose,
	}
}

// Fetch 唯一网络出口：一次请求拿全所需字段。
// wantBody=true 时读取并保存 body（上限 1MB），用于标题/关键字判断；
// 否则尽量只消费少量数据以复用连接。
// 长度取值规则（修复 BUG-1/BUG-2）：
//   - 服务端声明了 Content-Length（>=0）→ 直接采用，不因 body 截断而失真
//   - 未声明（chunked / gzip 解压后为 -1）→ 读满计数得到真实字节数
func (p *Prober) Fetch(target string, path string, wantBody bool) (Response, bool) {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request create failed for %s: %v\n", url, err)
		}
		return Response{}, false
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request failed for %s: %v\n", url, err)
		}
		return Response{}, false
	}
	defer resp.Body.Close()

	out := Response{
		Code:        resp.StatusCode,
		Location:    resp.Header.Get("Location"),
		ContentType: resp.Header.Get("Content-Type"),
	}

	if resp.ContentLength >= 0 {
		out.Length = resp.ContentLength
		if wantBody {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
			if rerr != nil {
				if p.verbose {
					fmt.Fprintf(os.Stderr, "[DEBUG] read body failed for %s: %v\n", url, rerr)
				}
			} else {
				out.Body = string(b)
				out.Truncated = int64(len(b)) >= maxBodyBytes && resp.ContentLength > maxBodyBytes
			}
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
		}
	} else {
		// 长度未知：读满计数（同时保留前 1MB 供 body 判断）
		var buf bytes.Buffer
		n1, _ := io.Copy(&buf, io.LimitReader(resp.Body, maxBodyBytes))
		n2, _ := io.Copy(io.Discard, resp.Body)
		out.Length = n1 + n2
		if wantBody {
			out.Body = buf.String()
			out.Truncated = n1 >= maxBodyBytes
		}
	}

	if p.verbose {
		fmt.Fprintf(os.Stderr, "[DEBUG] %s -> %d (len=%d, body=%v)\n", url, out.Code, out.Length, wantBody)
	}
	return out, true
}

// ExtractTitle 提取页面标题
func ExtractTitle(body string) string {
	m := reTitle.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := strings.TrimSpace(m[1])
	t = strings.Join(strings.Fields(t), " ")
	if len(t) > 120 {
		t = t[:120]
	}
	return t
}