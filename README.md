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

## 备份抢救

请求可附加同源备份 WAV：

```json
{
  "BackupWAV": "<base64 PCM16 WAV>",
  "MissingRanges": [{"Start": 3, "End": 4}, [8, 9]],
  "Offsets": [1, 2, 3]
}
```

`MissingRanges` 是零起算、左闭右开的主录音缺帧区间；也可用 `MissingFrames: [3, 8]` 表示单个缺帧。`Offsets` 是备份第 0 帧对应主时间轴帧号的候选整数，最多 128 个，允许负值；也接受 `OffsetRange: {"First": 1, "Last": 3}`。两份 WAV 必须有相同采样率、声道数和声道顺序。只有至少两个完好主帧逐样匹配的偏移才合格；某个缺帧仅在所有合格偏移都覆盖且给出相同整帧样值时补回。未补回的缺帧不可进入任何候选 `[Start, End)`，但只覆盖完好区段的候选仍可正常构建；没有可靠候选时返回 422。抢救后的样点与原样点一起走原有评分、交叠、峰值和量化流程。

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取和损坏拒绝，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
