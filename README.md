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

## 旧设备四位差分环流

在原有 `/v1/build` 请求中加入环流参数即可交付旧设备码流；不带这些参数时，仍按原契约输出 `period.wav`。规范写法为：

```json
"Ring": { "Initial": 0, "Step": 2, "MaxError": 4 }
```

也接受扁平字段 `InitialValue`（或 `InitialPCM`）、`Step`（或 `StepSize`）和 `MaxError`（或 `ErrorLimit`/`ErrorTolerance`），并兼容常见 snake_case/camelCase 名称。环流只接受单声道 PCM16；周期帧数必须为偶数。

ZIP 仍从原成品下载入口获取，其中：

- `stream.bin`：实际码流，每字节先装第 1 个低四位码，再装第 2 个高四位码；
- `edit.json`：初值、步长、误差上限、实际最小最大误差、采样率、`PeriodFrames`、`PeriodBytes` 与 `SourceStart`/`SourceEnd`/`SourceInterval`。

每个四位码按 −8…7 有符号补码解释，解码值为上一值加 `code × Step`。末帧必须等于 `Initial`；服务会在满足 `MaxError` 的接缝中沿用原评分和端点顺序选择，并求出该接缝全局最小的最大绝对误差，无合格接缝返回 422。

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取和损坏拒绝，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
