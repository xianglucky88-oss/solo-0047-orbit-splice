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

## 多层同步构建（2–3 层）

同一个 `POST /v1/build` 入口也接受多层文档；不带 `Layers` 时行为与单层完全一致。各层必须同为 PCM16、同采样率、同声道数，一次提交 2 或 3 层：

```json
{
  "Margin": 9000,
  "Layers": [
    {
      "WAV": "<base64 PCM16 WAV>",
      "Start": {"First": 0, "Last": 0},
      "End":   {"First": 11, "Last": 11},
      "MinPeriod": 8, "MaxPeriod": 8,
      "Context": 2, "Fade": 3, "Marker": 4
    },
    {
      "WAV": "<base64 PCM16 WAV>",
      "Start": {"First": 0, "Last": 1},
      "End":   {"First": 11, "Last": 12},
      "MinPeriod": 8, "MaxPeriod": 8,
      "Context": 2, "Fade": 3, "Marker": 5
    }
  ]
}
```

- `Marker` 是零起算的源帧同步点；每层成品都从该标记对应的干声起播，把原有交叠周期旋转到该点，按原顺序完整循环一圈，因此各层 WAV 等长（共同 `PeriodFrames`）。
- 选缝条件、评分、采样率、声道、拼接、原电平（单位增益，不做归一化）与 PCM16 量化均沿用单层流程。
- 标记落入任一交叠源区 `[Start, Start+Fade)` 或 `[End-Fade, End)` 时淘汰该候选；即使淡变端点某一侧权重为零也同样淘汰。
- 所有候选必须周期相同才可组合。对每个等长组合，把各层成品量化后的有符号 PCM 按帧/声道以单位增益相加，削波前的和须满足 `|sum| <= Margin`；`Margin` 取 `0..32767`，允许相消，不会为通过检查而降低电平。
- 在合格组合中取各层原接缝评分之和最低者；总分相同时按提交顺序逐层比较 `Start`、再比较 `End`，较早（较小）者优先。
- 返回回执、摘要去重与 `GET /v1/artifacts/{digest}` 下载完全不变。多层 ZIP 内含 `edit.json` 与 `layer-0.wav`、`layer-1.wav`、（第三层）`layer-2.wav`；`edit.json` 给出共同帧数、余量、合成峰值位置，以及每层的成品文件名、源起止端点、窗口、标记、旋转量和所选接缝评分。
- 采样率/声道不一致、标记越界、缺少共同周期、没有标记安全候选或没有满足余量的组合时返回 `422` 并在 `error` 中说明原因，不产生回执或下载链接。

下面的脚本复现任务给定的 8 kHz 单声道 20 帧算例（余量 9000 选 `0/11`、峰值 7000；14000 选评分更好的 `1/12`、峰值 13000；6500 拒绝）：

```python
import base64, io, json, struct, wave, zipfile, urllib.request

def wav(samples):
    data = struct.pack(f'<{len(samples)}h', *samples)
    head = (b'RIFF' + struct.pack('<I', 36 + len(data)) + b'WAVEfmt '
            + struct.pack('<IHHIIHH', 16, 1, 1, 8000, 16000, 2, 16)
            + b'data' + struct.pack('<I', len(data)))
    return head + data

def b64(s): return base64.b64encode(wav(s)).decode()
def layer(w, a0, a1, b0, b1, m):
    return {"WAV": w, "Start": {"First": a0, "Last": a1},
            "End": {"First": b0, "Last": b1}, "MinPeriod": 8, "MaxPeriod": 8,
            "Context": 2, "Fade": 3, "Marker": m}

s1 = [0]*20; s1[4], s1[8] = 3000, 1000
s2 = [0]*20; s2[5], s2[9] = 2000, 12000
req = {"Margin": 9000, "Layers": [layer(b64(s1), 0, 0, 11, 11, 4),
                                  layer(b64(s2), 0, 1, 11, 12, 5)]}
r = urllib.request.Request('http://127.0.0.1:8753/v1/build',
                           data=json.dumps(req).encode(),
                           headers={'Content-Type': 'application/json'})
row = json.load(urllib.request.urlopen(r))
blob = urllib.request.urlopen('http://127.0.0.1:8753' + row['artifact']).read()
z = zipfile.ZipFile(io.BytesIO(blob))
with wave.open(io.BytesIO(z.read('layer-0.wav'))) as w:
    p0 = struct.unpack('<8h', w.readframes(8))   # p0[0] == 3000
with wave.open(io.BytesIO(z.read('layer-1.wav'))) as w:
    p1 = struct.unpack('<8h', w.readframes(8))   # p1[0] == 2000
assert max(abs(a + b) for a, b in zip(p0, p1)) == 7000
```

## 核验

`go build ./...` 构建全部 Go 包。安装 Python 3.9+ 后运行 `python3 -B tools/verify.py all`：启动临时回环服务，用内置样例验证实际产物与拒绝边界、并发去重、重启复取和损坏拒绝，随后关闭实例。完整测试套件暂缓。详见 [PROJECT_SPEC.md](PROJECT_SPEC.md)。
