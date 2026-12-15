# ssl-checker

一个基于 Go 语言与 Cobra 构建的命令行工具，用于批量读取 YAML 配置文件中的域名列表，并发检测目标站点的 SSL/TLS 证书信息（颁发机构、生效时间、过期时间、有效天数、剩余天数及加密算法），并支持多种格式导出。

## 功能特性

- **批量并发检测**：自动并发探测配置文件中的所有站点，输出顺序与配置保持一致。
- **全面证书信息**：提取颁发机构（Issuer）、颁发时间、过期时间、总有效天数、剩余有效天数以及公钥/签名算法。
- **宽容连接模式**：支持检测已过期或自签名证书，不会因证书校验失败而中断信息读取。
- **多格式输出**：原生支持 `table`（默认终端表格）、`json`、`yaml`、`html`、`markdown` 和 `csv` 六种格式。

## 环境要求

- Go 1.20 或更高版本

## 安装与构建

### 1. 克隆项目并安装依赖

```bash
git clone <你的仓库地址>
cd <项目目录>
go mod tidy
```

### 2. 编译可执行文件

```bash
# 编译为当前系统可执行文件
go build -o ssl-checker main.go
```

*(你也可以直接使用 `go run main.go` 运行而无需编译)*

## 配置文件准备

在运行检测前，需要准备一个 YAML 配置文件（例如 `sites.yaml`），在 `sites` 列表中填写需要检测的域名（支持纯域名、带端口域名或完整 URL）：

```yaml
sites:
  - https://baidu.com
  - github.com
  - https://google.com
  - example.com:8443
```

## 使用方法

### 基本语法

```bash
ssl-checker check -p <配置文件路径> [-f <输出格式>]
```

### 参数说明

| 参数 | 简写 | 必填 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `--path` | `-p` | **是** | 无 | 指定包含站点列表的 YAML 配置文件路径 |
| `--format` | `-f` | 否 | `table` | 指定结果输出格式，可选：`table`、`json`、`yaml`、`html`、`markdown` (`md`)、`csv` |
| `--help` | `-h` | 否 | 无 | 查看命令帮助信息 |

### 运行示例

**1. 默认终端表格输出**
```bash
./ssl-checker check -p sites.yaml
```
输出效果：
```text
┌───────────────┬─────────────────────────────┬─────────────────────┬─────────────────────┬────────────┬───────────┬────────────────────┬────────┐
│ SITE          │ ISSUER                      │ NOT BEFORE          │ NOT AFTER           │ TOTAL DAYS │ REMAINING │ ALGORITHM          │ STATUS │
├───────────────┼─────────────────────────────┼─────────────────────┼─────────────────────┼────────────┼───────────┼────────────────────┼────────┤
│ baidu.com     │ GlobalSign RSA OV SSL CA... │ 2025-07-08 09:41:02 │ 2026-08-09 09:41:01 │        396 │       237 │ RSA / SHA256-RSA   │ OK     │
└───────────────┴─────────────────────────────┴─────────────────────┴─────────────────────┴────────────┴───────────┴────────────────────┴────────┘
```

**2. 输出为 JSON 或 YAML 格式（适合自动化脚本解析）**
```bash
# JSON 格式
./ssl-checker check -p sites.yaml -f json

# YAML 格式
./ssl-checker check -p sites.yaml -f yaml
```

**3. 导出为报告文件（CSV / Markdown / HTML）**
```bash
# 导出为 CSV 表格
./ssl-checker check -p sites.yaml -f csv > report.csv

# 导出为 Markdown 文档
./ssl-checker check -p sites.yaml -f markdown > report.md

# 导出为 HTML 表格片段
./ssl-checker check -p sites.yaml -f html > report.html
```

## kubernetes ingress 快速检测

```bash
# 输出所有 ingress host
kubectl get ingress -A -o jsonpath='{range .items[*].spec.rules[*]}- {.host}{"\n"}{end}' | sort -u

# 把所有 ingress host 输出到 sites.yaml
{
  echo "sites:"
  kubectl get ingress -A -o jsonpath='{range .items[*].spec.rules[*]}  - {.host}{"\n"}{end}' | grep -v '^  - $' | sort -u
} > sites.yaml

# 兼容 traefik ingress route
{
  echo "sites:"
  {
    # 1. 提取原生 Ingress 的 host
    kubectl get ingress -A -o jsonpath='{range .items[*].spec.rules[*]}{.host}{"\n"}{end}'
    
    # 2. 提取 Traefik IngressRoute 的 Host(`...`)
    kubectl get ingressroute -A -o jsonpath='{range .items[*].spec.routes[*]}{.match}{"\n"}{end}' \
      | grep -oE 'Host\(`[^`]+`' \
      | sed -E 's/Host\(`([^`]+)`/\1/'
  } | grep -v '^$' | sort -u | sed 's/^/  - /'
} > sites.yaml

```

## 依赖库

- [spf13/cobra](https://github.com) - CLI 命令行框架
- [jedib0t/go-pretty](https://github.com) - 终端表格及多格式（HTML/Markdown/CSV）渲染
- [gopkg.in/yaml.v3](https://gopkg.in) - YAML 配置文件解析与序列化
