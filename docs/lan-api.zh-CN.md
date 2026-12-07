[English](lan-api.md) | [简体中文](lan-api.zh-CN.md)

# 局域网 REST API

桌面应用在启动时额外提供一个 HTTPS REST 接口，供局域网内的受信客户端调用。接口与桌面 UI 共用同一运行时服务，不复制业务逻辑。

## 开关与配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SHAREME_API_ENABLED` | `true` | 是否启动 REST 监听；`false` 时进程不监听该端口 |
| `SHAREME_API_LISTEN_ADDR` | `:52400` | 监听地址，非法值回退默认；端口 `0` 表示随机端口（测试用） |
| `SHAREME_API_TOKEN` | 空 | Bearer token 覆盖值；未设置时读取/生成 `<数据目录>/api-token` |

未设置 `SHAREME_API_TOKEN` 时，首次启动会在数据目录生成 32 字节随机 token（hex 编码，权限 `0600`），后续启动复用同一文件。修改方式：删除 `api-token` 文件后重启，或直接设置环境变量。

## 传输与鉴权

- 仅提供 HTTPS（TLS 1.3），与对等设备传输复用同一套设备证书；服务端要求客户端提供任意证书（不做链校验）。
- 除健康检查外，所有接口要求请求头 `Authorization: Bearer <token>`。
- 鉴权失败固定返回 `401 {"error":"unauthorized"}`，不泄露细节。

示例：

```bash
curl --cert client.crt --key client.key --cacert server.crt \
  -H "Authorization: Bearer $SHAREME_API_TOKEN" \
  https://192.168.1.10:52400/v1/bootstrap
```

## 端点

所有路径以 `/v1` 为前缀，响应体为 JSON。

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| GET | `/v1/health` | 否 | 存活检查，返回 `{"status":"ok"}` |
| GET | `/v1/bootstrap` | 是 | 全量启动快照（本机、设备、配对、会话、消息、传输） |
| GET | `/v1/identity` | 是 | 本机身份（设备 ID、名称、指纹、协议版本、TCP 端口） |
| POST | `/v1/pairings` | 是 | 发起配对，请求体 `{"peerDeviceId":"..."}` |
| POST | `/v1/pairings/:pairingID/confirm` | 是 | 确认已发起的配对，无请求体 |
| POST | `/v1/peers` | 是 | 按地址添加设备，请求体 `{"address":"192.168.1.20:19090"}` |
| POST | `/v1/peers/:peerDeviceID/messages` | 是 | 发送文本消息，请求体 `{"body":"..."}` |
| GET | `/v1/conversations/:conversationID/messages?before=<cursor>` | 是 | 会话历史分页；`before` 为空取最新一页 |
| DELETE | `/v1/messages/:messageID` | 是 | 删除消息，成功返回 `204` 无响应体 |

## 错误响应

失败时响应体固定为 `{"error":"<code>"}`，内部错误细节只写入服务端日志。

| HTTP 状态 | code | 触发条件 |
| --- | --- | --- |
| 400 | `invalid_request` | 请求体不是合法 JSON 或必填字段为空 |
| 401 | `unauthorized` | 缺少或错误的 Bearer token |
| 404 | `not_found` | 配对不存在、已过期、被拒绝或被对方取代 |
| 502 | `peer_unavailable` | 访问对端设备失败（网络不可达、对端拒绝等） |
| 500 | `internal_error` | 本地存储或其它未分类错误 |

## 行为说明

- 写操作与桌面 UI 完全等价：配对、收发消息都会发布事件，桌面端会实时收到更新。
- `POST /v1/peers` 成功即把设备加入发现列表；发送消息前需先完成配对（对端被信任）。
- 本接口不提供文件上传或按服务器本地路径发送文件，避免暴露服务器文件系统。
