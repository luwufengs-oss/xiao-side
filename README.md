# 小Side

在桌面右侧看 Codex 和 WorkBuddy 的最近任务。哪条还在跑，哪条中断了，扫一眼就知道。点任务标题，回到原对话。

免费开源 · [MIT 许可](LICENSE) · 0.1.0 测试版

[下载 0.1.0 测试版](https://github.com/luwufengs-oss/xiao-side/releases/tag/v0.1.0) · 按下表选择对应的压缩包。无需填写 API 密钥，也不调用模型。

<img src="assets/sidebar.png" alt="小Side 的 Mac 界面。示例中的两条任务正在执行，一条中断，点击顶部的应用名称可分别查看。" width="286">

*图中为虚构任务。Windows 使用系统标题栏和翻页按钮。*

## 选哪个文件

Windows 两版已编译，尚未在真机上运行。WorkBuddy 依据模拟记录适配，任务状态和点击跳转仍待实测。

| 电脑 | 下载包 | 怎么打开 |
| --- | --- | --- |
| Windows 10 或 11，常见的 Intel、AMD 处理器 | [xiao-side-windows-x64.zip](https://github.com/luwufengs-oss/xiao-side/releases/download/v0.1.0/xiao-side-windows-x64.zip) | 解压后双击「小Side.exe」 |
| Windows 11，ARM 处理器 | [xiao-side-windows-arm64.zip](https://github.com/luwufengs-oss/xiao-side/releases/download/v0.1.0/xiao-side-windows-arm64.zip) | 解压后双击「小Side.exe」 |
| macOS 14 及以上，Apple 芯片 | [xiao-side-macos-arm64.zip](https://github.com/luwufengs-oss/xiao-side/releases/download/v0.1.0/xiao-side-macos-arm64.zip) | 解压后把「小Side.app」拖到「应用程序」，双击打开 |

Windows 可在「设置 → 系统 → 系统信息」查看系统类型。Mac 可在「关于本机」查看芯片。源码压缩包需要自行编译。

Windows 程序未签名，Mac 程序只有本地临时签名，未经 Apple 公证。系统可能拦截首次启动。遇到安全提示时，请先核对来源和文件校验值，保留系统安全设置。

## 开始使用

先在 Codex 或 WorkBuddy 桌面版发起一个任务，再打开小Side。它会浮在屏幕右侧，约每 5 秒读取一次本机记录。点「全部」「Codex」或「WorkBuddy」切换来源。

- 每个本地任务库最多显示最近 30 条对话，执行中的排在前面。多段对话会分开显示。
- 「执行中」表示客户端记录为运行状态，并且最近 20 分钟内有更新。「已回复」只说明这一轮有了结果，整个任务是否完成由你判断。
- 「中断」包括客户端标记为失败或中断的记录。「最近」表示当前状态无法确认，或运行记录已超过 20 分钟没有更新。
- 点击标题时，小Side 会请求系统打开对应客户端。若只打开了应用首页，按标题在原应用中搜索即可。
- Mac 点右上角的双箭头收起，点窄条恢复，也可从菜单栏隐藏或退出。Windows 用滚轮或底部按钮翻页，点标题栏上的最小化按钮收起。关闭侧栏不会停止原任务。

## 隐私和兼容性

小Side 只读本机任务库，使用标题、任务编号、来源、状态、更新时间和账号区分信息。它不读取聊天消息表，不上传数据，也不写回原对话。标题可能包含提问原文，分享屏幕前请先隐藏窗口。从可见任务中识别到同一库有多个账号时，暂停显示该库。

- **Codex** 从 `CODEX_HOME` 或用户目录下的 `.codex` 读取桌面主对话。已在 Apple 芯片 Mac 上验证读取、切换来源和收起窗口，部分版本缺少历史库时只能显示最近活动。
- **WorkBuddy（实验性）** 读取用户目录下的 `.workbuddy/workbuddy.db` 或 `.workbuddy-ai/workbuddy.db`。已用模拟记录测试两种库，尚未在真实客户端验证状态和跳转。
- **Windows（测试版）** 已完成 x64 和 ARM64 交叉编译与静态检查，尚未在 Windows 电脑上运行验证。

客户端升级可能改变存储格式和跳转方式。若列表为空，先确认这个系统账号下的桌面客户端已有本机任务。网页、远程主机以及 WSL 内另一用户的记录不会自动同步过来。

## 从源码构建

依赖 Go 1.24 或更新版本。Mac 另需 Xcode 命令行工具，制作压缩包和校验清单需要 Python 3。没有第三方 Go 模块。集成测试用 `sqlite3` 命令生成临时数据库。

在 Mac 的项目目录运行以下命令，会在 `dist/` 生成本机架构的 Mac 包和两个架构的 Windows 压缩包。

```sh
go test ./...
sh build.sh
python3 package.py
```

在 Windows 的项目目录运行以下 PowerShell 命令，生成本机架构的程序。

```powershell
go test ./...
go build -buildvcs=false -trimpath -ldflags="-H=windowsgui -s -w" -o 小Side.exe .
```

运行时使用系统自带的 SQLite。Go 运行库许可见 [THIRD_PARTY_GO.txt](THIRD_PARTY_GO.txt)。本项目独立开发，与 OpenAI 和腾讯没有隶属关系。
