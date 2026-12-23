# 云鸢 Cloudflare 插件

[English](README.md)

在云鸢中管理 Cloudflare 域名、DNS 记录、HTTPS 设置、全局回源认证与源站证书，也可查看账号的用量费用。

## 连接 Cloudflare 账号

在云鸢安装 Cloudflare 插件，填写 Cloudflare 的**用户** API 令牌（账号 API 令牌不能用）。页面上的「查看教程」会打开预选好权限的新建页。下面的权限一次给全：

| 权限 | 用途 |
| --- | --- |
| Zone Read | 查看域名 |
| DNS Edit | 查看和修改解析记录 |
| Zone Settings Edit | HTTPS 与回源认证设置 |
| SSL and Certificates Edit | 边缘证书与源站证书 |
| Billing Read | 查看用量费用 |

插件拿不到你的令牌，每次请求由云鸢带上。

签发证书需要公开的证书签名请求，以及与请求一致的主机名列表。

## 图标

云鸢显示插件名称的首字。准备 1.0.0 时处于离线环境，无法核实 Cloudflare 是否许可第三方集成使用品牌标志，因此包中省略图标。
