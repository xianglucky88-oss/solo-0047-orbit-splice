# 环声 · 循环周期母带

面向游戏环境声素材制作者。输入PCM16 WAV、循环端点搜索窗、时长约束和交叠长度，输出无剪辑表依赖的周期 PCM WAV 及可重算的端点与母带质检数据。仅提供 HTTP API，不包含前端，不依赖第三方 Go 模块。

另提供立体声母带选项：请求以整数 `PeakCap`（1–32767）替代 `TargetPeak`（须为零或省略）时启用，仅接受双声道源。按整圈均值去偏、双声道共享增益限峰，并保证每声道整圈码值和为零、每帧左右和落在一对实数参考和的上下取整之间（参考和为整数时精确相等），折成单声道不留残声。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。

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

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取和损坏拒绝，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
