# 环声 · 循环周期母带

面向游戏环境声素材制作者。输入PCM16 WAV、循环端点搜索窗、时长约束和交叠长度，输出无剪辑表依赖的周期 PCM WAV 及可重算的端点与母带质检数据。仅提供 HTTP API，不包含前端，不依赖第三方 Go 模块。

## 运行

需要 Go 1.22 或更高版本。在本仓根目录启动：

```sh
go run ./cmd/server
```

默认监听 `127.0.0.1:8753`，归档目录默认 `.local/`。可指定 `-port` 与 `-data`，例如 `go run ./cmd/server -port 8753 -data .local`。

```sh
curl -fsS http://127.0.0.1:8753/v1/example -o request.json
curl -fsS -H 'Content-Type: application/json' --data-binary @request.json http://127.0.0.1:8753/v1/build
```

取返回 JSON 里的 `artifact` 路径，向同一服务发送 GET，获得 `loop-master.zip`。输出摘要是交付原始字节的 SHA-256。

## 保护模式

请求可选带 `Protection`，保住源中标记的一段连续帧（如滴水起音），避免固定淡变压掉起音。提供 `ProtectedFirst`/`ProtectedLast`（可跨源回绕点）、`WeightStep`（淡变权重单帧增量上限）与 `DiffCap`（相邻 PCM16 码值差上限）。保护模式下交叠至少两帧、关闭归峰；受保护帧在成品中按原顺序各出现一次、逐样保留各声道 PCM 码值且相邻仍相邻，交叠帧权重首帧为 0、末帧为 1、单调不减且增量受限。无解（保护段越界、两侧保护帧抢占同一输出帧、权重走不完或相邻差超限）时返回 422 并说明原因；`edit.json` 的 `Protection` 段标明保护帧位置与实际权重。

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取和损坏拒绝，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
