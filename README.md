<div align="center">

<img src="resources/icon.png" alt="LumiTomato Logo" width="88" />

# 微光番茄 · LumiTomato

基于 **Go** 与 **[mygo](https://github.com/egoist/mygo)** 构建的轻量级桌面番茄时钟<br />
随专注进度呼吸的三态微光界面 · 系统字体联想切换 · 本地 SQLite 日志 · 常驻内存约 50MB

`Go 1.27+` · `mygo` · `SQLite` · `Windows`

</div>

> **Language / 语言说明**：当前项目界面与文档仅提供中文版本。如果你需要英文支持（English UI / README），欢迎在仓库中 **提交 Issue** 告诉我们。

---

## 界面预览

### 三态微光主界面

计时运行中，背景光晕会随时间轻柔呼吸并缓慢位移；暂停、切到设置页或隐藏到托盘时自动停帧以降低 CPU / GPU 占用。

| 专注 · 清昼晴空 | 短休 · 微风清岚 | 长休 · 暖阳蜜桃 |
| :---: | :---: | :---: |
| <img src="docs/images/首页-专注.png" alt="专注模式" width="240" /> | <img src="docs/images/首页-短休.png" alt="短休模式" width="240" /> | <img src="docs/images/首页-长休.png" alt="长休模式" width="240" /> |

### 设置与专注日志

| 时长与系统字体设置 | 本地专注日志 |
| :---: | :---: |
| <img src="docs/images/设置页.png" alt="设置页" width="280" /> | <img src="docs/images/首页-日志页.png" alt="日志页" width="280" /> |

---

## 核心特性

- **微光色域视觉**：专注、短休、长休三套配色平滑过渡，配合极细圆环与均匀实心进度圆点，柔和不抢眼。
- **清晰耐看的计时显示**：固定 `440×600` 无边框窗口（兼容 1080p / 2K / 4K 主流缩放），倒计时数字锁定 `D-DIN` 等宽字体。
- **系统字体联想切换**：无需内嵌庞大中文字库，启动时自动读取系统已安装字体，支持下拉框实时中英文关键词搜索切换界面文字字体。
- **本地 SQLite 日志**：采用纯 Go 驱动 `modernc.org/sqlite` 记录每日专注轮次、时长与标签，支持按日期查看、单条删除与清空确认。
- **托盘常驻与到点提醒**：关闭窗口默认隐藏到系统托盘，后台倒计时照常运行，到点弹出系统通知并自动唤醒窗口记录。
- **低资源占用**：运行与托盘常驻内存约 `50MB`，无动画需求时自动停止渲染帧循环。

---

## 快捷键与托盘操作

| 操作 | 方式 |
| :--- | :--- |
| 开始 / 暂停 / 继续 | 点击倒计时区域，或按 `Shift + Space` |
| 最小化窗口 | 点击右上角 `—`，或按 `Shift + M` |
| 隐藏到托盘 | 点击右上角 `×`（后台继续计时） |
| 托盘快捷菜单 | 显示窗口、开始 / 暂停、跳过当前阶段、重置本轮、退出程序 |

---

## 快速开始

### 环境要求

- Go `1.27+`
- Bun（用于调用 `mygo` CLI 开发与打包）

### 常用命令

```bash
# 安装 / 更新 Go 依赖
go mod tidy

# 开发模式运行
bun run dev

# 构建桌面应用（输出到 build/ 目录，应用名 LumiTomato）
bun run build

# 运行单元测试
go test ./...
```

---

## 目录结构

```text
lumitomato/
├── main.go                 # 入口、固定窗口配置、系统托盘与生命周期
├── mygo.config.ts          # mygo 打包配置（LumiTomato）
├── internal/
│   ├── clock/              # 8 阶段番茄钟计时引擎（基于 deadline 防漂移）
│   ├── config/             # 本地配置文件读写
│   ├── db/                 # SQLite 专注日志存储
│   └── app/                # 界面视图、微光画布渲染与系统字体加载
├── resources/              # 应用图标与托盘图标
└── docs/images/            # README 预览截图
```
