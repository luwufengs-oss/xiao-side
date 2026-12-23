# 小Side 0.1.0

独立桌面侧栏。共享数据入口为 `tasks.go`，只读适配在 `sqlite_darwin.go` 和 `sqlite_windows.go`。Mac 在 `mac/Side.swift` 绘制窗口，Windows 使用 `ui_windows.go`。从 `build.sh` 构建，产物在 `build/` 和 `dist/`。本版本无后台服务、账号配置、自动更新或持久化归类。

Mac 本机只读核对过 Codex 任务与链接格式。Windows 两个架构已构建，WorkBuddy 仅完成合成库验证。兼容范围与操作见 [README.md](README.md)。

## 兼容性参考

- [WorkBuddy 任务管理说明](https://www.workbuddy.cn/docs/workbuddy/Task-Management)
- [WorkBuddy 本地会话列的公开实现](https://github.com/magicapple123/workbuddy-shift/blob/main/crates/wb-shift-core/src/modules/session/query.rs)
- [两种客户端的对话链接格式](https://github.com/magicapple123/workbuddy-shift/blob/main/companion-ui/src/monitor/session-link.ts)

社区实作只能说明已有客户端使用过相关格式。遇到不可识别的状态，保留为最近活动。
