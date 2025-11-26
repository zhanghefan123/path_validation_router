# Packet router

该示例展示了一个在 Ubuntu 上运行的 Go 路由器，它会在所有配置的网卡上抓取以太网帧，并根据静态路由策略将 IPv4 数据包转发到指定接口。

## 构建与运行

```bash
go build ./cmd/router
sudo ./router -config router.json
```

> 需要 root 权限才能打开 AF_PACKET 原始套接字。使用 `Ctrl+C` 停止进程。

## 配置

路由器使用 `router.json` 文件：

```json
{
  "interfaces": ["eth0", "eth1"],
  "routes": [
    {"network": "10.0.0.0/24", "out_interface": "eth0"},
    {"network": "0.0.0.0/0", "out_interface": "eth1"}
  ]
}
```

- `interfaces`：要监听的接口列表，留空则自动选择所有非 loopback 的启用接口。
- `routes`：CIDR 前缀到输出接口的映射，按定义顺序匹配。`out_interface` 必须填写并且需要存在于可用接口列表中。

## 工作流程

1. 程序为每个接口创建 AF_PACKET 原始套接字并开启 goroutine 持续读取数据包。
2. 解析以太网后的 IPv4 头，根据目标地址查找匹配的路由条目。
3. 将数据包通过对应接口的原始套接字转发出去。对于当前接口即是目标接口的流量会被丢弃避免环路。

此实现专注于演示基本的收包与转发流程，未实现诸如 TTL 处理、校验和重算或 ARP 管理等完整路由功能，可根据需要扩展。
