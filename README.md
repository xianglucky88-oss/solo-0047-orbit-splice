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

## 变体包

通风声久播容易听出重复，`POST /v1/packs` 从同一份录音交付一包互不重复的循环变体，关卡每次只播一条，且任意一条的末帧可直接接到任意一条首帧（含接自身）。请求提供 2–6 个互不重叠的源区间和至少两条的目标数量，每区最多取一条，沿用单条构建的候选条件、拼接和 PCM16 量化；各条可异长，保留原采样率与声道顺序。

每条带一个全声道固定增益（大于零、至多八倍，条间可不同）。成品全帧全声道最大绝对值须落在 `MinPeak..MaxPeak`（1–32767）内，所有首尾接续的逐声道 PCM 差值绝对值不得超过 `MaxSeamGap`。合格且凑足数量的组合里取原始接缝总分最低者，同分按区间序号、起点、终点的提交顺序取较早者；无法满足则整包拒绝。下载得到 `variant-pack.zip`，`edit.json` 记录每条 WAV 的源区间、增益、峰值和全部接续差，可对照源录音核对。

```sh
curl -fsS http://127.0.0.1:8753/v1/pack-example -o pack-request.json
curl -fsS -H 'Content-Type: application/json' --data-binary @pack-request.json http://127.0.0.1:8753/v1/packs
```

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取、损坏拒绝以及变体包的峰值和首尾接续，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
