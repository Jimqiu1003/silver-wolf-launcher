package uiview

// ComponentsView 是「组件」区块的视图。
//
// 与 PackagesView 的分工（P4 契约）：
//   - 组件看的是**实况**：装没装、路径在不在、本地版本多少、来源是谁；
//   - 包看的是**版本决策**：本地版本与上游最新谁新，用户跳过过没有。
//
// 两者数据源不同，所以是两个区块而不是一个。组件的首屏视图
// （app.Components）只读本地状态，**不联网**；上游最新版本来自
// 「检查组件更新」这个显式动作（app.CheckComponents），其结果缓存在
// update.ComponentCache 里，刷新时由 resolveComponents 合并进行。
type ComponentsView struct {
	Field[[]ComponentView]
}

// ComponentView 是一个组件的可见状态。
//
// 字段与 app.ComponentRow 一一对应：app 层用 ComponentInput 转过来，
// 格式（camelCase tag）只在这一处定义，序列化契约由
// internal/uiview/json_contract_test.go 钉住。
type ComponentView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind 是分组键：self / generated / external（登记表的值），
	// 未来新增 importer / hook / server / game 时界面按同一个键分组。
	Kind   string `json:"kind"`
	Source string `json:"source"`
	// Check 说明「这个组件的版本是怎么判断的」，读不出时也用得上。
	Check string `json:"check"`

	LocalVersion string `json:"localVersion"`
	LocalPath    string `json:"localPath"`
	// Status 是 ok / update / unknown / warning / missing。
	//
	// 界面必须把 Status 翻译成**文字**再展示，不能只靠颜色：
	// 色弱用户看不出「橙点和红点」的区别，而这两个状态要做的事完全不同。
	Status  string `json:"status"`
	Message string `json:"message"`
	Note    string `json:"note"`

	// LatestVersion / LatestURL 只在「检查组件更新」之后才有值。
	//
	// 首屏为空是**正常状态**（还没查过），不是缺失，更不是错误：
	// 界面必须显示「未检查」，不要渲染成「未知错误」。
	LatestVersion string `json:"latestVersion"`
	LatestURL     string `json:"latestUrl"`
}

// ComponentInput 是构造视图的输入。
//
// 字段与 ComponentRow 同名同序，app 层只做一次结构搬运，不参与任何判定。
type ComponentInput struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Source        string `json:"source"`
	Check         string `json:"check"`
	LocalVersion  string `json:"localVersion"`
	LocalPath     string `json:"localPath"`
	Status        string `json:"status"`
	Message       string `json:"message"`
	Note          string `json:"note"`
	LatestVersion string `json:"latestVersion"`
	LatestURL     string `json:"latestUrl"`
}

// BuildComponents 把组件行转成视图。
//
// 空输入 → Unavailable 并给出**可行动**的下一步，而不是 NewOK 空数组：
// 空列表会让用户以为「本程序没有组件」，而真相是「还没配置到能看见组件的地方」。
// 这正是本项目反复踩的「把读不到渲染成没有」。
func BuildComponents(inputs []ComponentInput) ComponentsView {
	if len(inputs) == 0 {
		return ComponentsView{Field: NewUnavailable[[]ComponentView](
			"没有识别到任何组件；请先在「设置」中指定 XXMI / SRMI 位置")}
	}

	out := make([]ComponentView, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, ComponentView{
			ID:            in.ID,
			Name:          in.Name,
			Kind:          in.Kind,
			Source:        in.Source,
			Check:         in.Check,
			LocalVersion:  in.LocalVersion,
			LocalPath:     in.LocalPath,
			Status:        in.Status,
			Message:       in.Message,
			Note:          in.Note,
			LatestVersion: in.LatestVersion,
			LatestURL:     in.LatestURL,
		})
	}
	return ComponentsView{Field: NewOK(out)}
}
