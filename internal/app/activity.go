package app

import (
	"log"

	"silver-wolf-launcher/internal/store"
)

// 活动的写入约定（0.9.5 BACKEND-GAP-REPORT §3）。
//
// 0.9.0 之前 operations 表只有一处业务写入（下载），Activity 页因此只会
// 显示下载历史，而不是"活动"。这里把其余里程碑补齐：
//
//	动作             kind
//	启动官方模式     session.start.official
//	启动私服模式     session.start.private
//	停止服务端       server.stop
//	切换服务端版本   server.switch
//	检查组件更新     components.check
//	新建 Profile     profile.create
//	切换 Profile     profile.activate
//	删除 Profile     profile.delete
//	启用/禁用 MOD    mod.enable / mod.disable
//
// 三条纪律，与下载那边记录三个里程碑是同一个理由：
//  1. **只在成功后记录**。失败有自己的错误路径，两样都记会把需要复查的记录淹掉。
//  2. 记录失败不影响主操作。历史是旁路，不能让它把创建 Profile、启动会话搞失败。
//  3. 不记敏感信息。路径可以记（它本来就在配置里），密钥、令牌不行。
const (
	OpKindSessionStartOfficial = "session.start.official"
	OpKindSessionStartPrivate  = "session.start.private"
	OpKindServerTest           = "server.test"
	OpKindServerStop           = "server.stop"
	OpKindServerSwitch         = "server.switch"
	OpKindServerUpdate         = "server.update"
	OpKindComponentsCheck      = "components.check"
	OpKindProfileCreate        = "profile.create"
	OpKindProfileActivate      = "profile.activate"
	OpKindProfileDelete        = "profile.delete"
	OpKindModEnable            = "mod.enable"
	OpKindModDisable           = "mod.disable"
	// OpKindGameClose 记录"为收尾而请求游戏退出"这个动作本身。
	// 与 server.stop 分开，是因为两者可能只发生其一：
	// 游戏被安全关掉但服务端本来就没在跑，这时也该留下记录。
	OpKindGameClose = "game.close"
)

// recordOperation 尽力追加一条活动历史。
//
// 数据源用 launcherStore()（与 Profile 同一份仓储），不另开连接：
// 同一个库两份句柄在 WAL 下能跑，但两处"打开数据库"迟早会有一处忘了迁移。
//
// 拿不到数据库时**静默跳过**——数据库打不开时用户还能改 MOD、还能读日志，
// 为了写一条历史而让这些操作失败是本末倒置。
func (l *Launcher) recordOperation(kind, gameID, detail string) {
	r, err := launcherStore()
	if err != nil {
		return
	}
	if err := r.RecordOperation(kind, gameID, detail, store.OperationOK); err != nil {
		log.Printf("写活动历史失败（不影响主操作）: %v", err)
	}
}
