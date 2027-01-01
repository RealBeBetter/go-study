# website-hosts

通过 DNS-over-HTTPS（Cloudflare / Google）查询域名可用 IP，绕过本地 DNS 污染，
生成带标记区块的 hosts 内容。默认解析 github.com 及相关域名，纯标准库实现，无第三方依赖。

## 用法

```bash
cd tool/website-hosts

# 生成 ./hosts 文件（默认）
go run ./cmd

# 预览，不写文件
go run ./cmd -dry-run

# 指定域名和输出路径
go run ./cmd -domains github.com,api.github.com -o /tmp/hosts

# 直接更新系统 hosts（写入前自动备份，可能需要 sudo）
sudo go run ./cmd -system
```

## 参数

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `-o` | `./hosts` | 输出文件路径 |
| `-system` | `false` | 写系统 hosts（Linux/macOS `/etc/hosts`，Windows `C:\Windows\System32\drivers\etc\hosts`） |
| `-domains` | GitHub 相关域名 | 逗号分隔的域名列表 |
| `-timeout` | `10s` | 单请求超时 |
| `-concurrency` | `8` | 并发查询数 |
| `-dry-run` | `false` | 只打印不写文件 |
| `-no-backup` | `false` | 写前不备份 |

生成内容位于 `# GitHub Start` / `# GitHub End` 标记之间，重复运行只会替换该区块，
不会重复追加；写文件前默认备份为 `<文件>.bak.<时间戳>`，并以原子方式写入。
单个域名解析失败只告警、不中断整体。
