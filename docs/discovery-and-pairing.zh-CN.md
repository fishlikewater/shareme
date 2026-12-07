[English](discovery-and-pairing.md) | [简体中文](discovery-and-pairing.zh-CN.md)

# 发现与配对

本文说明局域网内设备如何互相发现、手动添加与完成配对。

## 自动发现

- 每个活动 IPv4 网卡向其子网定向广播地址发送 UDP 公告，同时向 `255.255.255.255` 广播。
- 默认发现端口为 `19091`（`SHAREME_DISCOVERY_UDP_PORT`），公告间隔约 `2s`，实际间隔带 ±20% 抖动（`SHAREME_DISCOVERY_INTERVAL` 可调）。
- 网卡地址变化后会立即按新目标重播公告，无需重启应用。
- `SHAREME_DISCOVERY_BROADCAST_ADDR` 可显式指定广播目标，用于多网卡或特殊网络环境。
- `SHAREME_DISCOVERY_LISTEN_ADDR` 控制监听地址，默认为 `:19091`。

## macOS 本地网络权限

macOS 15 起，UDP 广播与局域网连接受「本地网络」隐私权限管控，首次使用需在弹窗中允许；未授权时发现与配对静默失败。排查方式见[运行数据与排查](runtime-and-troubleshooting.zh-CN.md#macos-局域网权限排查)。

## 手动添加

广播不可达时，在设备列表输入 `IP[:端口]` 添加设备。桌面应用先请求对端 `/peer/identity` 校验协议版本与身份，校验通过后登记为可达设备，端口缺省为 `19090`。

## 配对

- 配对短码由双方 nonce 与双方设备指纹共同派生，有效期 2 分钟。
- 入站配对请求需显式接受后才会确认；可以拒绝并重新发起。
- 双方同时发起配对时，按 DeviceID 较小的一方收敛，避免双配对冲突。

## 协议版本

当前对端协议版本为 `2`。与旧版本不互通，收到的旧版本公告会标记为不兼容。

## 局域网 REST

桌面应用进程内提供 HTTPS REST 接口（默认 `:52400`），使用 Bearer token 与设备 TLS 证书鉴权，端点、错误码与调用示例见[局域网 REST API](lan-api.zh-CN.md)。
