# 环声：后端契约

## 领域流程

`WAV` 为 Base64 编码的 RIFF/WAVE PCM16，允许 8–96 kHz、单或双声道、4–480000 采样帧；识别 `fmt ` 与 `data` 并跳过额外块。`Start`、`End` 是各自帧号的含端点搜索窗，每窗最多 128 个候选；选定音频区间是 `[Start, End)`。`Context` 是 2–32 帧的比较窗口，`Fade` 取 0 或 2–8192 帧。

周期是 `End-Start-Fade`，必须满足 `MinPeriod..MaxPeriod` 且留足两端上下文与重叠。评分使用跨缝振幅差、一级差分差、局部 RMS 差和有淡变时的交叠差；平分按最早开始、再最早结束选取。先输出中段，末端用线性权重将源尾交叠到源头，形成一个完整周期。`TargetPeak=0` 保留增益，否则应用同声道一致的系数，上限 8 倍，之后饱和量化。

ZIP 包含 `period.wav` 和 `edit.json`。普通构建的 WAV 从所选 `Start+Fade` 开始输出一个周期，沿用源声道和采样率。设备构建通过 `DeviceFrameBudget`（等价的 `Device: {"FrameBudget": ...}` 嵌套形式也可）启用：源必须是至少 24 kHz 的 PCM16，仅接受交叠后周期 `PeriodFrames*24000/SourceRate` 为正整数且不超过预算的接缝，评分、平分顺序和源周期约束不变。设备 WAV 固定为 24 kHz、保留源声道数与 `OriginFrame`，帧数就是换算出的整数设备帧；峰值设置在重采样后的设备样点上执行。编辑信息保留源端点并给出 `DeviceFrames`。不附播放器循环标记，接收方可按确切 `PeriodFrames` 循环。编辑说明保留端点、候选数、原始接缝评分和输出量化后的首尾差、峰值、RMS 与 DC。

## HTTP 接口

| 入口 | 结果 |
| --- | --- |
| `GET /healthz` | 进程就绪 |
| `GET /v1/example` | 无外部依赖的合成请求 |
| `POST /v1/build` | 新成品返回 201；已存在的相同制品返回 200；均带 `digest`、`bytes`、`artifact` 与 `Location` |
| `GET /v1/artifacts/{digest}` | 原始成品下载；支持 ETag 与字节范围；未知摘要 404，摘要不符 409 |

提交仅接受 JSON，最多 3 MiB；未知字段、多余 JSON 值 400，类型错误 415，超体积 413，领域拒绝 422，同时处理中的构建最多 2 项，繁忙返回 503。不提供鉴权和多租户隔离，部署为本地工具服务，不应直接暴露到公网。应由使用者管理归档目录容量和保留期；服务不覆盖已有摘要。归档文件系统须支持硬链接。

## 单一职责

`cmd/server` 管理配置及监听，`internal/service` 负责请求和响应，`internal/domain` 拥有领域校验、核心计算和编码，`internal/vault` 负责归档和摘要完整性。中间结果只在一次构建中有效，成功成品按内容寻址，重启后仍可通过原摘要读取。
