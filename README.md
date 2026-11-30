# VTB ASMR Tool (v2)

跨平台自动化资源抓取、FNOS 百度网盘转存下载、纯 Go 多级加密解压、WebDAV 冷备归档与 Git 自动同步工具。

采用 **Go + Wails v2 + Vue 3 / TypeScript / Tailwind CSS** 双模式架构：
- **Windows 纯绿色便携桌面端（`!server`）**：前端全量 `//go:embed` 嵌入单文件，走 Wails 原生 IPC，**零本机端口监听**，所有数据保存在同级 `./data/`。
- **Linux Docker 网页端（`server`）**：纯 Go 零 GUI、零 Chromium、零外部 7z/git 二进制依赖，镜像仅 ~25MB，完美运行于 FNOS / 飞牛 NAS。

## 核心能力
1. **纯 Go HTTP 站点抓取**：WordPress 模拟登录 + `erphpdown` 自动解锁，支持为每个主播独立配置抓取模式（`until_archived` / `skip_archived` / `all`）与翻页顺序；触发每日次数上限自动中止剩余主播并继续后续流水线。
2. **纯 Go FNOS 认证与百度网盘控制**：原生 WebSocket RSA+AES 登录换取 `ost` Cookie（彻底解决新版 FNOS 浏览器认证卡死问题），自动转存、提交 NAS 下载并轮询 `fileTask/list` 等待下载完成。
3. **纯 Go 多级加密解压**：魔数探测 `.tar / .7z / .zip / .rar / .gz / .bz2 / .xz / .zst`，支持最多 3 层嵌套解压与多候选密码，无需第三方 `7z.exe`。
4. **WebDAV 冷备归档**：5 秒连通性快检（目标 NAS 离线时自动跳过并保留本地积压文件），在线时流式上传大文件，同大小自动跳过幂等，归档成功后可选自动清理。
5. **纯 Go Git 自动同步**：基于 `go-git/v5` + GitHub PAT，流水线前自动 `clone/pull`，完成后自动 `commit & push` 到 `vtb_asmr_work` 仓库。
6. **Cron 定时调度与全局互斥**：内置标准 Cron 调度与防重入锁，桌面端与 Docker 网页端共用同一套配置。

## 构建命令
- Windows 便携版打包：双击运行 `build_windows.bat`（产物输出至 `dist/vtb_asmr_tool-<版本号>.zip`）
- 无头服务端构建：`make build-server`
- Docker 构建与运行：`docker compose up -d --build`
