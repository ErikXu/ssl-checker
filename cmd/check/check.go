package check

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jedib0t/go-pretty/table"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var sitesFilePath string
var outputFormat string

type Config struct {
	Sites []string `yaml:"sites"`
}

type SSLInfo struct {
	Site               string `json:"site" yaml:"site"`
	CommonName         string `json:"common_name,omitempty" yaml:"common_name,omitempty"`
	Issuer             string `json:"issuer,omitempty" yaml:"issuer,omitempty"`
	NotBefore          string `json:"not_before,omitempty" yaml:"not_before,omitempty"`
	NotAfter           string `json:"not_after,omitempty" yaml:"not_after,omitempty"`
	TotalDays          int    `json:"total_days,omitempty" yaml:"total_days,omitempty"`
	RemainingDays      int    `json:"remaining_days,omitempty" yaml:"remaining_days,omitempty"`
	PublicKeyAlgorithm string `json:"public_key_algorithm,omitempty" yaml:"public_key_algorithm,omitempty"`
	SignatureAlgorithm string `json:"signature_algorithm,omitempty" yaml:"signature_algorithm,omitempty"`
	Error              string `json:"error,omitempty" yaml:"error,omitempty"`
}

func init() {
	CheckCmd.Flags().StringVarP(&sitesFilePath, "path", "p", "", "Sites file path")
	CheckCmd.MarkFlagRequired("path")

	CheckCmd.Flags().StringVarP(&outputFormat, "format", "f", "table", "Check output format (table|json|yaml|html|markdown|csv)")
}

var CheckCmd = &cobra.Command{
	Use:   "check",
	Short: "Ssl check tools",
	RunE: func(cmd *cobra.Command, args []string) error {
		data, err := os.ReadFile(sitesFilePath)
		if err != nil {
			return fmt.Errorf("读取配置文件失败: %w", err)
		}

		var cfg Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("解析 YAML 失败: %w", err)
		}

		if len(cfg.Sites) == 0 {
			return fmt.Errorf("配置文件中未找到任何 sites")
		}

		// 在 CheckCmd 的 RunE 中使用带缓冲的 channel 限制最大并发数为 5
		results := make([]SSLInfo, len(cfg.Sites))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 5) // 控制最大并发数，避免触发 WAF 频控

		for i, site := range cfg.Sites {
			wg.Add(1)
			go func(idx int, target string) {
				defer wg.Done()
				sem <- struct{}{}        // 获取令牌
				defer func() { <-sem }() // 释放令牌

				results[idx] = inspectSSLWithRetry(target, 3) // 最多尝试 3 次
			}(i, site)
		}
		wg.Wait()

		return renderOutput(results, outputFormat)
	},
}

// inspectSSLWithRetry 对偶发网络错误（如 EOF、超时）进行自动重试
func inspectSSLWithRetry(rawSite string, maxAttempts int) SSLInfo {
	var info SSLInfo
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		info = inspectSSL(rawSite)
		if info.Error == "" {
			return info
		}
		// 如果不是最后一次尝试，等待短暂时间后重试（500ms, 1000ms...）
		if attempt < maxAttempts {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
	}
	return info
}

func inspectSSL(rawSite string) SSLInfo {
	info := SSLInfo{Site: rawSite}

	host := strings.TrimPrefix(rawSite, "https://")
	host = strings.TrimPrefix(host, "http://")
	host = strings.Split(host, "/")[0]
	if !strings.Contains(host, ":") {
		host = host + ":443"
	}

	// 提取不带端口的纯域名，用于 SNI
	serverName, _, err := net.SplitHostPort(host)
	if err != nil {
		serverName = host
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         serverName,       // 显式指定 SNI
		MinVersion:         tls.VersionTLS10, // 兼容老旧 TLS 版本的服务器
	}

	conn, err := tls.DialWithDialer(dialer, "tcp", host, tlsConfig)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	defer conn.Close()

	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		info.Error = "未获取到证书"
		return info
	}

	cert := certs[0]
	now := time.Now()

	info.CommonName = cert.Subject.CommonName
	info.Issuer = cert.Issuer.CommonName
	info.NotBefore = cert.NotBefore.Local().Format("2006-01-02 15:04:05")
	info.NotAfter = cert.NotAfter.Local().Format("2006-01-02 15:04:05")
	info.TotalDays = int(cert.NotAfter.Sub(cert.NotBefore).Hours() / 24)
	info.RemainingDays = int(cert.NotAfter.Sub(now).Hours() / 24)
	info.PublicKeyAlgorithm = cert.PublicKeyAlgorithm.String()
	info.SignatureAlgorithm = cert.SignatureAlgorithm.String()

	return info
}

func renderOutput(results []SSLInfo, format string) error {
	switch strings.ToLower(format) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(results)

	case "yaml", "yml":
		enc := yaml.NewEncoder(os.Stdout)
		enc.SetIndent(2)
		defer enc.Close()
		return enc.Encode(results)

	case "table", "html", "markdown", "md", "csv", "":
		t := buildTableWriter(results)
		switch strings.ToLower(format) {
		case "html":
			t.RenderHTML()
		case "markdown", "md":
			t.RenderMarkdown()
		case "csv":
			t.RenderCSV()
		default:
			t.Render()
		}
		return nil

	default:
		return fmt.Errorf("不支持的输出格式: %s (可选: table, json, yaml, html, markdown, csv)", format)
	}
}

// buildTableWriter 统一封装表格数据和样式，供多种表格渲染器复用
func buildTableWriter(results []SSLInfo) table.Writer {
	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.SetStyle(table.StyleLight)

	t.AppendHeader(table.Row{
		"Site", "Issuer", "Not Before", "Not After", "Total Days", "Remaining", "Algorithm", "Status",
	})

	for _, r := range results {
		if r.Error != "" {
			t.AppendRow(table.Row{
				r.Site, "-", "-", "-", "-", "-", "-", fmt.Sprintf("ERROR: %s", r.Error),
			})
			continue
		}

		algo := fmt.Sprintf("%s / %s", r.PublicKeyAlgorithm, r.SignatureAlgorithm)
		t.AppendRow(table.Row{
			r.Site,
			r.Issuer,
			r.NotBefore,
			r.NotAfter,
			r.TotalDays,
			r.RemainingDays,
			algo,
			"OK",
		})
	}

	return t
}
