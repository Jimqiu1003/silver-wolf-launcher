// Package version 是版本号的唯一定义处。
//
// 之前 CLI、界面、前端各写一份，结果界面底部长期显示 0.6.0 而实际已是 0.6.3。
// 现在只在这里改，CLI 与界面都从这里取。
package version

// Version 是当前发布版本，与 git tag 一致。
const Version = "0.8.0"
