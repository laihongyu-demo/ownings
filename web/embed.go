// Package web 把前端构建产物打进二进制，实现「单 exe 交付」。
//
// 前端用 hash 路由，因此服务端不需要做 SPA fallback，
// 少一处能在部署时出错的地方（C3：应用无状态）。
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var dist embed.FS

// Handler 托管前端静态资源。
//
// dist 必须存在，否则编译期就失败——这是有意的：
// 交付物应当是「一个能打开界面的 exe」，而不是只有 API 的空壳。
// 仓库里提交了占位 index.html，执行 npm run build 后会被真实产物覆盖。
func Handler() http.Handler {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// 只可能在 embed 声明写错时发生，属于构建期错误。
		panic("web: 无法定位 dist 目录: " + err.Error())
	}
	return http.FileServer(http.FS(sub))
}
