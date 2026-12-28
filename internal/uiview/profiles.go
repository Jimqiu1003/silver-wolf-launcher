package uiview

// ProfilesView 是「Profile 切换」区块的视图。
//
// Profile 是一套 MOD 组合。界面需要同时知道三件事，缺一不可：
// 有哪些、当前激活的是哪一个、以及"读不到"时为什么读不到。
//
// 因此激活项**单独带状态**而不是用 bool 或空字符串表示"没有激活"：
//   - 没有激活的 Profile 是正常状态（Unavailable），说明"还没选"；
//   - 读列表失败才是 Error，说明"出了故障"。
//
// 这两者的界面措辞完全不同，用 bool 表达就会像本项目此前两次事故那样
// 把故障渲染成正常状态（见 field.go 包注释）。
type ProfilesView struct {
	Field[ProfilesData]
}

// ProfilesData 是 Profile 列表与激活项。
type ProfilesData struct {
	Profiles []ProfileView `json:"profiles"`
	// Active 是当前激活的 Profile。没有激活时是 Unavailable，不是零值。
	Active Field[ProfileView] `json:"active"`
}

// ProfileView 是单个 Profile 的可见信息。
type ProfileSummary struct {
	Client  string   `json:"client"`
	Server  string   `json:"server"`
	Version string   `json:"version"`
	Mods    bool     `json:"mods"`
	Enabled []string `json:"enabled"`
	Total   int      `json:"total"`
	Changed bool     `json:"changed"`
}
type ProfileView struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	IsActive  bool            `json:"isActive"`
	CreatedAt string          `json:"createdAt"`
	Snapshot  *ProfileSummary `json:"snapshot"`
}

// ProfileInput 是构造视图的输入。
//
// 刻意不复用 store.Profile：视图层不依赖数据库包，
// 存储结构变化时界面契约不必跟着改。
type ProfileInput struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	IsActive  bool            `json:"isActive"`
	CreatedAt string          `json:"createdAt"`
	Snapshot  *ProfileSummary `json:"snapshot"`
}

// BuildProfiles 把存储层的 Profile 记录转成视图。
//
// 空列表不是 Unavailable：**还没创建任何 Profile** 是正常状态，
// 页面仍然可用（用户可以新建）。只有激活项在无激活时给 Unavailable，
// 因为那一格必须解释"为什么这里是空的"。
func BuildProfiles(inputs []ProfileInput) ProfilesView {
	views := make([]ProfileView, 0, len(inputs))

	active := Field[ProfileView]{}
	foundActive := false

	for _, in := range inputs {
		v := ProfileView{
			ID:        in.ID,
			Name:      in.Name,
			IsActive:  in.IsActive,
			CreatedAt: in.CreatedAt, Snapshot: in.Snapshot,
		}
		views = append(views, v)
		if in.IsActive {
			active = NewOK(v)
			foundActive = true
		}
	}

	if !foundActive {
		if len(views) == 0 {
			active = NewUnavailable[ProfileView](
				"尚未创建 Profile；创建后可以把当前 MOD 组合保存下来")
		} else {
			active = NewUnavailable[ProfileView](
				"尚未激活任何 Profile；激活后这组 MOD 才会生效")
		}
	}

	return ProfilesView{Field: NewOK(ProfilesData{Profiles: views, Active: active})}
}
