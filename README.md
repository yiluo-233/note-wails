# note (Wails 版)

基于 **Wails v2 (Go) + Vue 3 + TypeScript + SQLite** 的本地书影音管理工具。

## 目录结构

- `main.go`、`app.go`：Wails 入口与前端可调用的业务接口
- `internal/`：Go 后端模块（SQLite 数据库、封面存储、Bangumi / NeoDB 聚合搜索、系统字体、窗口状态、更新检查）
- `frontend/`：Vue 3 + TypeScript + Vite 前端界面与共享类型定义

## 本地数据

数据默认存放在 `%APPDATA%\note`（与原 Electron 版一致），包含：
- `library.db`：SQLite 作品数据库
- `covers/`：本地与远程缓存的封面图片
- `window-state.json`：窗口尺寸与最大化状态

## 开发与构建

```powershell
# 开发模式（热重载）
wails dev

# 打包单文件可执行程序（输出到 build/bin/note.exe）
wails build

# 后端单元测试
go test ./internal/...

# 前端类型检查
cd frontend
npm.cmd run typecheck
```
