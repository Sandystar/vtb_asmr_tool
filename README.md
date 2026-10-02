# 介绍

一个小工具，批量爬取特定网站`https://vtbasmr.cc/`上的百度网盘分享链接。顺带提供：百度网盘资源转存、fnOS/NAS 下载、解压，这几个功能。

# 工作流程
- 从网站爬取资源链接，生成日志。
- 从日志中解释百度网盘链接，批量转存到fnOS上的百度网盘。
- 调用fnOS上的百度网盘，把转存的资源下载到fnOS的磁盘上。
- 批量解压下载的资源。

# 环境要求
- 资源网站的会员。（如果爬取的资源需要付费）
- fnOS上百度网盘的会员。（无会员下载速度慢，fnOS的百度网盘会员可以半价）
- 7z解压工具。

# 配置说明
配置文件，保存在工作目录的`config`文件夹下。
初次启动，在程序的”数据配置“页面，补全下面的数据。
## 网站抓取配置
需要填写网站`https://vtbasmr.cc/`的登录账号、登录密码。
填写抓取日志保存的文件夹。
## 抓取列表配置
添加或者修改，想要抓取的Tag、Vtb信息。
- 名字：仅作显示，没什么影响。
- 链接：网站的某个Tag、Vtb对应的链接，该链接下有多个投稿、分页。
- 归档记录文件：归档文件是一个投稿的ID列表，用于保存已经抓取过的投稿ID，避免下次重复抓取。比如`archive/vtb.txt`
- 保存文件夹：抓取的投稿内容，保存的文件夹位置。比如`save/vtb/`
## fnOS配置
需要填写fnOS的访问链接、登录账号、登陆密码。用于自动获取fnOS的百度网盘应用的数据。
- 网盘转存文件夹：填写百度网盘中的路径，抓取的资源会被转存在这个文件夹下。比如`/vtbasmr.cc`
- 下载保存文件夹：填写fnOS中磁盘的文件夹路径，转存的资源下载到这个文件夹下。比如`/vol2/1000/download/vtbasmr.cc`
## 解压配置
填写7z的可执行程序的路径，解压功能使用命令行调用7z。
解压密码已经默认填写，除非网站更新。

# 使用说明
## 运行
执行根目录下的`batch_run.bat`，直接启动程序。
## 构建
执行根目录下的`batch_build.bat`，构建程序并生成在根目录下的`build`文件夹中。

# 页面展示
## 登录抓取
![登录抓取](.doc/image/01.png)
## 资源转存
![资源转存](.doc/image/02.png)
## 资源解压
![资源解压](.doc/image/03.png)
## 数据配置
![数据配置](.doc/image/04.png)

# 0.3.1 认证与重构说明

## FNOS 认证如何复用

转存前会先用本地保存的凭据请求一次网盘目录，确认 FNOS 和百度网盘授权仍有效。有效时直接转存，不需要先点击“刷新 FNOS 认证”，也不会打开浏览器。刷新按钮也会优先检查并复用有效凭据。

凭据过期时，程序会恢复上次保存的浏览器状态，先尝试无界面更新认证；只有保存的登录状态也过期或尚未登录，才打开窗口让你完成登录和授权。网络故障会单独报错，不会反复启动登录窗口。

认证从 NAS 的飞牛桌面首页启动，再点击桌面上的“百度网盘”图标，保留桌面与内嵌应用之间的通信和令牌刷新流程。直接访问 `/app-baidu-netdisk/login` 的独立页面会跳过桌面通信桥，可能导致授权弹窗闪过后提示“未登录”。请在数据配置中填写 NAS 首页地址，并将百度网盘图标放在飞牛桌面上；有界面认证时也可以在飞牛桌面中手动启动应用。已经打开的网盘内嵌窗口会直接复用。

首次完整认证会将 Cookie、localStorage、IndexedDB 以及桌面、内嵌页面和弹窗的 sessionStorage 保存到 `config/fnos_baidu_netdisk.json` 的 `storage_state`。认证捕获覆盖整个浏览器上下文，并只在网盘文件列表接口确认成功后保存凭据。旧版本已保存的 `cookie` 和 `device_id` 可以继续使用，不需要删除配置；旧凭据失效后，可能需要完成一次登录以建立浏览器状态。服务端退出登录、撤销授权或让会话过期后，仍可能需要重新登录。

日常 Edge 与 Playwright 新建的浏览器上下文使用各自的登录状态，所以 Edge 能直接打开应用并不代表旧工具的空白 Chromium 会话也已登录。程序现在复用自己保存的状态。可在 FNOS 配置中设置 `"browser_channel": "msedge"` 来使用已安装的 Edge；这仍使用工具保存的会话，不会自动读取日常 Edge 的默认配置目录。默认 `null` 使用随工具提供的 Chromium。

修改转存目录、下载目录或同一账号的密码会保留已保存的状态。修改 NAS 地址或账号会清除旧 Cookie、设备 ID 和浏览器状态，防止误用其他账号的认证。保存数据配置时会读取最新认证，避免页面中的旧配置覆盖刚完成的登录。

如果桌面代理拦截了内网 NAS 请求，可在 FNOS 配置中设置 `"use_system_proxy": false` 来直接连接 NAS；默认 `true` 保持系统代理行为。自签证书可通过已有的 `verify_ssl` 设置控制，HTTP 请求和认证浏览器采用相同设置。

## 工程结构与行为

```text
src/spider_vtbasmr/
  browser/           浏览器创建、登录状态恢复与资源释放
  core/              抓取流程、批量调度、访问上限处理
  manager/           配置、归档、详情与抓取日志
  scraper/           页面解析与访问状态判断
  storage.py         UTF-8 JSON 读取、原子写入与磁盘刷新
src/spider_vtbasmr_gui/
  config/            桌面工具配置模型与存储
  integrations/netdisk/
    auth_service.py  凭据检查、静默恢复、交互登录
    auth_capture.py  浏览器认证捕获
    gateway.py       HTTP 请求与网络错误处理
    client.py        分享验证、分页转存、NAS 下载
  services/          日志解析、资源转存、抓取与解压用例
  controllers/       UI 信号和后台用例协调
  ui/                Qt 页面、组件和任务执行器
tests/               无外部账号依赖的自动化测试
tools/               构建、手动抓取和历史数据修复脚本
```

- 配置、归档、详情和抓取日志采用统一的原子写入。损坏日志会明确报错并保留原文件，不能被当作空日志覆盖。
- 批量抓取共用一个浏览器实例；配置中的 Tag 键与显示名称可以不同。详情和日志成功写入后才归档，达到每日访问上限后停止后续 Tag。
- 转存输入会去重并验证链接和路径；分享目录会翻页读取，避免遗漏第 100 个以后的文件。默认使用同步转存请求后再提交下载。
- 某条分享失败会记录原因并继续其他资源；网络或认证失败会中断后续写入。已经完成的转存路径会保留在结果中，成功资源可单独提交 NAS 下载。请求失败不会自动重放转存或下载写入。
- GUI 转存结果报告保存到 `.data/transfers/`，包括成功路径、失败项和下载提交状态，方便检查部分完成的任务。每批目录带唯一后缀，避免同秒任务碰撞。
- 后台任务通过 Qt 队列信号回到主线程更新界面；原生工作线程结束后才回收任务对象。
- 解压按文件内容识别格式，常见格式通过文件头检测，减少启动 7z 的次数。每次使用独立临时目录；普通压缩包只解压一次，再复制到输出目录，避免重复解压及混入旧临时文件。
- 应用路径由 `ProjectPaths` 提供，启动 GUI 不再修改整个进程的当前目录。

## 开发与验证

使用 Python 3.13，在工程根目录执行：

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -e ".[dev]"
.\.venv\Scripts\python.exe -m playwright install chromium
.\.venv\Scripts\python.exe -m ruff check src tests tools
.\.venv\Scripts\python.exe -m ruff format --check src tests tools
.\.venv\Scripts\python.exe -m pytest -q
```

`pyproject.toml` 是依赖定义的唯一来源，`requirements.txt` 安装同一个项目。Windows CI 执行格式、静态检查和测试。浏览器集成测试只访问本地模拟 NAS，覆盖飞牛桌面的延迟登录跳转、图标启动、内嵌窗口恢复、弹窗请求捕获及两个真实 Chromium 实例之间恢复四种存储；第二次启动移除登录账号密码，确保依赖保存的状态。测试不访问真实账号或提交 NAS 下载。缺少 Chromium 时，这项测试会跳过；可通过 `pytest -m "not browser"` 只运行其他测试。

原先 `tests/test_*` 中手动执行的抓取和修复脚本已移至 `tools/`：`crawl_single.py`、`crawl_batch.py`、`scrape_tag.py`、`scrape_detail.py`、`fix_archive.py`、`fix_saved_detail_download_links.py` 和 `fix_saved_detail_timestamp.py`。先在脚本中确认目标，再从工程根目录使用项目虚拟环境执行。修复脚本也使用原子写入。

源码更新后重新运行 `batch_run.bat`。如果使用已打包的 EXE，需要重新运行 `batch_build.bat`；现有 EXE 不会随源码自动更新。
