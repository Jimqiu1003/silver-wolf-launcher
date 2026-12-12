package app

// Profile 的会话层绑定。
//
// 存储实现在 internal/store/repo.go（0.9.0 已完成），这里只做三件事：
// 打开数据库、把 store 的记录转成视图、把产品规则（激活中的 Profile 不可删）
// 落成一次明确拒绝。业务规则不复制，路径不自己拼（store.OpenDefault 已迁移）。

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	hsradapter "silver-wolf-launcher/internal/adapters/hsr"
	"silver-wolf-launcher/internal/store"
	"silver-wolf-launcher/internal/uiview"
)

// ErrProfileActive 表示目标 Profile 正在使用中。
//
// 用哨兵错误而不是只拼字符串：调用方（界面与测试）需要
// 把"这条产品规则"与"数据库故障"区分开。
var ErrProfileActive = errors.New("该 Profile 正在使用中，请先切换到其他 Profile 再删除")

// openLauncherStore 可替换，便于测试指向临时数据库。
//
// 生产路径固定是 store.OpenDefault()：数据库位置与迁移由 store 决定，
// 应用层不拼路径（拼一套就多一份真相）。
var openLauncherStore = store.OpenDefault

var (
	storeMu     sync.Mutex
	sharedStore *store.Repository
)

// launcherStore 返回进程内共享的仓储。
//
// 复用同一个句柄：每次调用都 Open + 迁移会重复做 quick_check 与 DDL，
// Wails 的调用是同步的，那点开销会直接变成界面卡顿。
//
// 只缓存成功结果：打开失败（目录不可写、库损坏）下次仍会重试，
// 而不是把一次瞬时故障固化成整个进程的永久故障。
func launcherStore() (*store.Repository, error) {
	storeMu.Lock()
	defer storeMu.Unlock()

	if sharedStore != nil {
		return sharedStore, nil
	}

	r, err := openLauncherStore()
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	// 先登记游戏：profiles.game_id 外键指向 games(id)。
	// 缺这一行时 CreateProfile 会被数据库直接拒绝，
	// 用户看到的是一句 FOREIGN KEY 报错，而不是能看懂的原因。
	// UpsertGame 是幂等的，重复调用无副作用。
	if err := r.UpsertGame(store.Game{
		ID:        hsradapter.GameID,
		Name:      hsradapter.New().Name(),
		AdapterID: hsradapter.GameID,
	}); err != nil {
		_ = r.Close()
		return nil, err
	}

	sharedStore = r
	return sharedStore, nil
}

// Profiles 返回当前游戏的 Profile 列表与激活项。
func (l *Launcher) Profiles() uiview.ProfilesView {
	r, err := launcherStore()
	if err != nil {
		return uiview.ProfilesView{Field: uiview.NewError[uiview.ProfilesData](err.Error())}
	}

	list, err := r.ListProfiles(hsradapter.GameID)
	if err != nil {
		return uiview.ProfilesView{Field: uiview.NewError[uiview.ProfilesData](
			fmt.Sprintf("读取 Profile 失败: %v", err))}
	}

	current, _ := captureEnvironment()
	inputs := make([]uiview.ProfileInput, 0, len(list))
	for _, p := range list {
		inputs = append(inputs, uiview.ProfileInput{
			ID:        p.ID,
			Name:      p.Name,
			IsActive:  p.IsActive,
			CreatedAt: p.CreatedAt, Snapshot: describeEnvironment(p.ConfigJSON, current),
		})
	}
	return uiview.BuildProfiles(inputs)
}

// CreateProfile 新建一个 Profile，返回它的 ID。
//
// 返回 ID 而不是消息：界面紧接着需要用它去激活，
// 让前端自己再翻一遍列表去认领新记录是没必要的往返。
func (l *Launcher) CreateProfile(name string) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("请填写 Profile 名称")
	}

	r, err := launcherStore()
	if err != nil {
		return "", err
	}

	// ID 留空，由 store 按自己的规则生成——ID 规则只允许存在一份。
	snapshot, err := captureEnvironment()
	if err != nil {
		return "", err
	}
	if err := r.CreateProfile(store.Profile{GameID: hsradapter.GameID, Name: name, ConfigJSON: snapshot}); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return "", fmt.Errorf("已存在同名 Profile「%s」，请换一个名称", name)
		}
		return "", err
	}

	p, err := profileByName(r, name)
	if err != nil {
		return "", err
	}
	l.recordOperation(OpKindProfileCreate, hsradapter.GameID,
		fmt.Sprintf("新建 Profile「%s」", p.Name))
	return p.ID, nil
}

// ActivateProfile 切换激活的 Profile。
//
// 切换本身是单事务（store.ActivateProfile），这里只负责把
// "找不到 / 不属于本游戏"翻译成一句能行动的话。
func (l *Launcher) ActivateProfile(profileID string) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return "", errors.New("缺少 Profile ID")
	}

	r, err := launcherStore()
	if err != nil {
		return "", err
	}

	p, err := profileByID(r, profileID)
	if err != nil {
		return "", err
	}
	if err := l.restoreEnvironment(p.ConfigJSON, func() error { return r.ActivateProfile(hsradapter.GameID, p.ID) }); err != nil {
		return "", err
	}
	l.recordOperation(OpKindProfileActivate, hsradapter.GameID,
		fmt.Sprintf("切换激活 Profile 到「%s」", p.Name))
	return fmt.Sprintf("已激活 Profile「%s」", p.Name), nil
}

// DeleteProfile 删除 Profile。
//
// 激活中的 Profile 拒绝删除：删掉正在用的那一套，用户下一步
// 加载游戏时就拿到一个没有配置的会话——产品上不允许出现这个状态。
func (l *Launcher) DeleteProfile(profileID string) (string, error) {
	environmentMu.Lock()
	defer environmentMu.Unlock()
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return "", errors.New("缺少 Profile ID")
	}

	r, err := launcherStore()
	if err != nil {
		return "", err
	}

	p, err := profileByID(r, profileID)
	if err != nil {
		return "", err
	}
	if p.IsActive {
		return "", fmt.Errorf("%w：「%s」", ErrProfileActive, p.Name)
	}
	if err := r.DeleteProfile(p.ID); err != nil {
		return "", err
	}
	l.recordOperation(OpKindProfileDelete, hsradapter.GameID,
		fmt.Sprintf("删除 Profile「%s」", p.Name))
	return fmt.Sprintf("已删除 Profile「%s」", p.Name), nil
}

// profileByID 在当前游戏的 Profile 里按 ID 取一条。
//
// 通过 ListProfiles 而不是直接按 ID 查：store 没有暴露 GetProfile，
// 而且顺带确认了这条记录属于当前游戏（跨游戏删记录会被拒）。
func profileByID(r *store.Repository, id string) (store.Profile, error) {
	list, err := r.ListProfiles(hsradapter.GameID)
	if err != nil {
		return store.Profile{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return store.Profile{}, fmt.Errorf(
		"%w: 未找到 Profile %s（可能已被删除，请刷新列表）", store.ErrNotFound, id)
}

// profileByName 按名称取一条，用于拿回 store 生成的新 ID。
func profileByName(r *store.Repository, name string) (store.Profile, error) {
	list, err := r.ListProfiles(hsradapter.GameID)
	if err != nil {
		return store.Profile{}, err
	}
	for _, p := range list {
		if p.Name == name {
			return p, nil
		}
	}
	return store.Profile{}, fmt.Errorf(
		"%w: Profile「%s」创建后未能读回，请刷新列表确认", store.ErrNotFound, name)
}
