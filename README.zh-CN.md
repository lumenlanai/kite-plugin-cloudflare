# 云鸢 Cloudflare 插件

[English](README.md)

在云鸢中管理 Cloudflare 域名、DNS 记录、HTTPS 设置、全局回源认证与源站证书，也可查看账号的用量费用。

## 连接 Cloudflare 账号

在云鸢安装 Cloudflare 插件，在 `token` 字段填写 Cloudflare API 令牌。令牌的授权范围应限于要管理的账号和域名。

| 功能 | 令牌权限 |
| --- | --- |
| 查看域名与解析记录 | Zone Read 和 DNS Read |
| 新增、修改或删除解析记录 | DNS Edit |
| 查看用量费用 | Billing Read |
| 查看或修改 HTTPS 与回源认证设置 | 按操作授予 Zone Settings Read 或 Edit |
| 查看或管理源站证书 | 对应域名的 SSL and Certificates 权限 |

签发证书需要公开的证书签名请求，以及与请求一致的主机名列表。

## 图标

云鸢显示插件名称的首字。准备 1.0.0 时处于离线环境，无法核实 Cloudflare 是否许可第三方集成使用品牌标志，因此包中省略图标。
