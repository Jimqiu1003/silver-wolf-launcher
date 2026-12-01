package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Repository 是数据库的唯一入口。
//
// ADR-008 要求：业务模块不直接持有 *sql.DB、不拼接 SQL。
// 所有语句都在本包内，并且一律参数化。
type Repository struct {
	db *sql.DB
}

// NewRepository 包装一个已迁移好的数据库。
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// DB 仅供本包的测试与迁移使用，业务代码不应调用。
func (r *Repository) DB() *sql.DB { return r.db }

// Close 关闭底层数据库连接池。
//
// 打开库的入口在 paths.go（OpenDefault/OpenAt），原先没有对应的关闭手段：
// 临时库（测试、切换数据目录）用完仍占着文件，Windows 上表现为删不掉目录。
// 长期驻留的服务不需要调用它——进程退出即释放。
func (r *Repository) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// 领域错误。
var (
	ErrNotFound  = errors.New("记录不存在")
	ErrDuplicate = errors.New("记录已存在")
	ErrInvalid   = errors.New("参数不合法")
)

// ── 游戏 ──────────────────────────────────────────────

// Game 是一个已注册的游戏。
type Game struct {
	ID        string
	Name      string
	AdapterID string
	CreatedAt string
}

// UpsertGame 登记或更新游戏。
func (r *Repository) UpsertGame(g Game) error {
	if strings.TrimSpace(g.ID) == "" || strings.TrimSpace(g.AdapterID) == "" {
		return fmt.Errorf("%w: 游戏 ID 与适配器 ID 不能为空", ErrInvalid)
	}
	now := nowUTC()
	_, err := r.db.Exec(`
		INSERT INTO games (id, name, adapter_id, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, adapter_id = excluded.adapter_id`,
		g.ID, g.Name, g.AdapterID, firstNonEmpty(g.CreatedAt, now))
	return wrapErr(err, "登记游戏失败")
}

// ListGames 按 ID 排序返回全部游戏。
func (r *Repository) ListGames() ([]Game, error) {
	rows, err := r.db.Query(`SELECT id, name, adapter_id, created_at FROM games ORDER BY id`)
	if err != nil {
		return nil, wrapErr(err, "读取游戏列表失败")
	}
	defer rows.Close()

	var out []Game
	for rows.Next() {
		var g Game
		if err := rows.Scan(&g.ID, &g.Name, &g.AdapterID, &g.CreatedAt); err != nil {
			return nil, wrapErr(err, "扫描游戏失败")
		}
		out = append(out, g)
	}
	return out, wrapErr(rows.Err(), "遍历游戏失败")
}

// GetGame 按 ID 取游戏。
func (r *Repository) GetGame(id string) (Game, error) {
	var g Game
	err := r.db.QueryRow(
		`SELECT id, name, adapter_id, created_at FROM games WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.AdapterID, &g.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Game{}, fmt.Errorf("%w: 游戏 %s", ErrNotFound, id)
	}
	return g, wrapErr(err, "读取游戏失败")
}

// ── 安装 ──────────────────────────────────────────────

// Installation 是一条游戏安装记录。
type Installation struct {
	ID         string
	GameID     string
	Root       string
	Executable string
	Version    string
	IsValid    bool
	DetectedAt string
}

// UpsertInstallation 以 (game_id, root) 为键登记安装。
//
// 同一目录重复登记时更新版本与有效性，不产生重复行——
// 探测每次启动都会跑，重复插入是最容易发生的事故。
func (r *Repository) UpsertInstallation(in Installation) error {
	if strings.TrimSpace(in.GameID) == "" || strings.TrimSpace(in.Root) == "" {
		return fmt.Errorf("%w: game_id 与 root 不能为空", ErrInvalid)
	}
	id := in.ID
	if id == "" {
		id = in.GameID + "@" + in.Root
	}
	_, err := r.db.Exec(`
		INSERT INTO installations
			(id, game_id, root, executable, version, is_valid, detected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(game_id, root) DO UPDATE SET
			executable = excluded.executable,
			version    = excluded.version,
			is_valid   = excluded.is_valid,
			detected_at= excluded.detected_at`,
		id, in.GameID, in.Root, in.Executable, in.Version, boolInt(in.IsValid),
		firstNonEmpty(in.DetectedAt, nowUTC()))
	return wrapErr(err, "登记安装失败")
}

// ListInstallations 返回某游戏的全部安装。
func (r *Repository) ListInstallations(gameID string) ([]Installation, error) {
	rows, err := r.db.Query(`
		SELECT id, game_id, root, executable, COALESCE(version,''), is_valid, detected_at
		FROM installations WHERE game_id = ? ORDER BY detected_at DESC`, gameID)
	if err != nil {
		return nil, wrapErr(err, "读取安装失败")
	}
	defer rows.Close()

	var out []Installation
	for rows.Next() {
		var in Installation
		var valid int
		if err := rows.Scan(&in.ID, &in.GameID, &in.Root, &in.Executable,
			&in.Version, &valid, &in.DetectedAt); err != nil {
			return nil, wrapErr(err, "扫描安装失败")
		}
		in.IsValid = valid == 1
		out = append(out, in)
	}
	return out, wrapErr(rows.Err(), "遍历安装失败")
}

// DeleteInstallation 移除安装记录（不动磁盘文件）。
func (r *Repository) DeleteInstallation(id string) error {
	res, err := r.db.Exec(`DELETE FROM installations WHERE id = ?`, id)
	if err != nil {
		return wrapErr(err, "删除安装失败")
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("%w: 安装 %s", ErrNotFound, id)
	}
	return nil
}

// ── Profile ──────────────────────────────────────────

// Profile 是一个 MOD 组合。
type Profile struct {
	ID         string
	GameID     string
	Name       string
	IsActive   bool
	ConfigJSON string
	CreatedAt  string
}

// CreateProfile 新建 Profile。
func (r *Repository) CreateProfile(p Profile) error {
	if p.GameID == "" || strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("%w: game_id 与名称不能为空", ErrInvalid)
	}
	if p.ID == "" {
		p.ID = p.GameID + ":profile:" + p.Name
	}
	cfg := p.ConfigJSON
	if cfg == "" {
		cfg = "{}"
	}
	_, err := r.db.Exec(`
		INSERT INTO profiles (id, game_id, name, is_active, config_json, created_at)
		VALUES (?, ?, ?, 0, ?, ?)`,
		p.ID, p.GameID, p.Name, cfg, firstNonEmpty(p.CreatedAt, nowUTC()))
	return wrapErr(err, "创建 Profile 失败")
}

// ListProfiles 返回某游戏的全部 Profile。
func (r *Repository) ListProfiles(gameID string) ([]Profile, error) {
	rows, err := r.db.Query(`
		SELECT id, game_id, name, is_active, config_json, created_at
		FROM profiles WHERE game_id = ? ORDER BY created_at, name`, gameID)
	if err != nil {
		return nil, wrapErr(err, "读取 Profile 失败")
	}
	defer rows.Close()

	var out []Profile
	for rows.Next() {
		var p Profile
		var active int
		if err := rows.Scan(&p.ID, &p.GameID, &p.Name, &active, &p.ConfigJSON, &p.CreatedAt); err != nil {
			return nil, wrapErr(err, "扫描 Profile 失败")
		}
		p.IsActive = active == 1
		out = append(out, p)
	}
	return out, wrapErr(rows.Err(), "遍历 Profile 失败")
}

// ActivateProfile 切换激活的 Profile。
//
// **必须是单事务**：先清后设。分两步执行时，中途崩溃会留下"没有激活 Profile"
// 或"两个都激活"的状态（后者会被唯一索引挡住，前者不会）。
func (r *Repository) ActivateProfile(gameID, profileID string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return wrapErr(err, "切换 Profile 失败")
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM profiles WHERE id = ? AND game_id = ?`,
		profileID, gameID).Scan(&exists); err != nil {
		return wrapErr(err, "校验 Profile 失败")
	}
	if exists == 0 {
		return fmt.Errorf("%w: Profile %s 不属于游戏 %s", ErrNotFound, profileID, gameID)
	}

	if _, err := tx.Exec(
		`UPDATE profiles SET is_active = 0 WHERE game_id = ? AND is_active = 1`, gameID); err != nil {
		return wrapErr(err, "取消旧 Profile 失败")
	}
	if _, err := tx.Exec(
		`UPDATE profiles SET is_active = 1 WHERE id = ?`, profileID); err != nil {
		return wrapErr(err, "激活 Profile 失败")
	}
	return wrapErr(tx.Commit(), "提交切换失败")
}

// ActiveProfile 返回当前激活的 Profile。
func (r *Repository) ActiveProfile(gameID string) (Profile, error) {
	var p Profile
	var active int
	err := r.db.QueryRow(`
		SELECT id, game_id, name, is_active, config_json, created_at
		FROM profiles WHERE game_id = ? AND is_active = 1`, gameID).
		Scan(&p.ID, &p.GameID, &p.Name, &active, &p.ConfigJSON, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, fmt.Errorf("%w: 游戏 %s 没有激活的 Profile", ErrNotFound, gameID)
	}
	if err != nil {
		return Profile{}, wrapErr(err, "读取激活 Profile 失败")
	}
	p.IsActive = active == 1
	return p, nil
}

// DeleteProfile 删除 Profile（级联删除其 MOD 记录，不动磁盘文件）。
func (r *Repository) DeleteProfile(id string) error {
	res, err := r.db.Exec(`DELETE FROM profiles WHERE id = ?`, id)
	if err != nil {
		return wrapErr(err, "删除 Profile 失败")
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("%w: Profile %s", ErrNotFound, id)
	}
	return nil
}

// ── 设置 ──────────────────────────────────────────────

// SetSetting 写入全局设置。
func (r *Repository) SetSetting(key, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: 设置键不能为空", ErrInvalid)
	}
	_, err := r.db.Exec(`
		INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, nowUTC())
	return wrapErr(err, "写入设置失败")
}

// GetSetting 读取全局设置，不存在时返回 ok=false。
func (r *Repository) GetSetting(key string) (string, bool, error) {
	var v string
	err := r.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, wrapErr(err, "读取设置失败")
	}
	return v, true, nil
}

// AllSettings 返回全部设置。
func (r *Repository) AllSettings() (map[string]string, error) {
	rows, err := r.db.Query(`SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return nil, wrapErr(err, "读取设置失败")
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, wrapErr(err, "扫描设置失败")
		}
		out[k] = v
	}
	return out, wrapErr(rows.Err(), "遍历设置失败")
}

// ── 组件与包版本 ─────────────────────────────────────

// Component 是一个外部组件。
//
// 注意：路径**是否被信任不在数据库里**（ADR-009 用 DPAPI 的独立文件）。
// 这里只存"组件装在哪、什么版本"。
type Component struct {
	ID             string
	GameID         string // 空字符串 = 全局组件
	Key            string
	Name           string
	Kind           string
	Source         string
	CurrentVersion string
	InstalledPath  string
	UpdatedAt      string
}

// UpsertComponent 登记或更新组件。
func (r *Repository) UpsertComponent(c Component) error {
	if strings.TrimSpace(c.Key) == "" {
		return fmt.Errorf("%w: 组件 key 不能为空", ErrInvalid)
	}
	id := c.ID
	if id == "" {
		if c.GameID == "" {
			id = "global:" + c.Key
		} else {
			id = c.GameID + ":" + c.Key
		}
	}
	var gameArg any
	if c.GameID != "" {
		gameArg = c.GameID
	}
	// 冲突目标随 game_id 是否为 NULL 而不同，因此分开写两条语句，
	// 而不是依赖 ON CONFLICT 猜测命中的是哪个部分索引。
	var err error
	if c.GameID == "" {
		_, err = r.db.Exec(`
			INSERT INTO components
				(id, game_id, component_key, name, kind, source, current_version, installed_path, updated_at)
			VALUES (?, NULL, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(component_key) WHERE game_id IS NULL DO UPDATE SET
				name = excluded.name, kind = excluded.kind, source = excluded.source,
				current_version = excluded.current_version,
				installed_path = excluded.installed_path,
				updated_at = excluded.updated_at`,
			id, c.Key, c.Name, c.Kind, c.Source, c.CurrentVersion, c.InstalledPath,
			firstNonEmpty(c.UpdatedAt, nowUTC()))
	} else {
		_, err = r.db.Exec(`
			INSERT INTO components
				(id, game_id, component_key, name, kind, source, current_version, installed_path, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(game_id, component_key) WHERE game_id IS NOT NULL DO UPDATE SET
				name = excluded.name, kind = excluded.kind, source = excluded.source,
				current_version = excluded.current_version,
				installed_path = excluded.installed_path,
				updated_at = excluded.updated_at`,
			id, gameArg, c.Key, c.Name, c.Kind, c.Source, c.CurrentVersion, c.InstalledPath,
			firstNonEmpty(c.UpdatedAt, nowUTC()))
	}
	return wrapErr(err, "登记组件失败")
}

// ListComponents 返回全局组件（gameID 为空）或某游戏的组件。
func (r *Repository) ListComponents(gameID string) ([]Component, error) {
	var rows *sql.Rows
	var err error
	base := `SELECT id, COALESCE(game_id,''), component_key, name, kind,
		COALESCE(source,''), COALESCE(current_version,''), COALESCE(installed_path,''), updated_at
		FROM components`
	if gameID == "" {
		rows, err = r.db.Query(base + ` WHERE game_id IS NULL ORDER BY component_key`)
	} else {
		rows, err = r.db.Query(base+` WHERE game_id = ? ORDER BY component_key`, gameID)
	}
	if err != nil {
		return nil, wrapErr(err, "读取组件失败")
	}
	defer rows.Close()

	var out []Component
	for rows.Next() {
		var c Component
		if err := rows.Scan(&c.ID, &c.GameID, &c.Key, &c.Name, &c.Kind,
			&c.Source, &c.CurrentVersion, &c.InstalledPath, &c.UpdatedAt); err != nil {
			return nil, wrapErr(err, "扫描组件失败")
		}
		out = append(out, c)
	}
	return out, wrapErr(rows.Err(), "遍历组件失败")
}

// PackageVersion 是包的版本三态（M-05）。
type PackageVersion struct {
	ID        string
	GameID    string
	Key       string
	Latest    string
	Skipped   string
	Deployed  string
	CheckedAt string
}

// SetPackageVersions 写入包的三态。
func (r *Repository) SetPackageVersions(p PackageVersion) error {
	if strings.TrimSpace(p.Key) == "" {
		return fmt.Errorf("%w: 包 key 不能为空", ErrInvalid)
	}
	id := p.ID
	if id == "" {
		if p.GameID == "" {
			id = "global:" + p.Key
		} else {
			id = p.GameID + ":" + p.Key
		}
	}
	var err error
	if p.GameID == "" {
		_, err = r.db.Exec(`
			INSERT INTO packages
				(id, game_id, package_key, latest_version, skipped_version, deployed_version, checked_at)
			VALUES (?, NULL, ?, ?, ?, ?, ?)
			ON CONFLICT(package_key) WHERE game_id IS NULL DO UPDATE SET
				latest_version = excluded.latest_version,
				skipped_version = excluded.skipped_version,
				deployed_version = excluded.deployed_version,
				checked_at = excluded.checked_at`,
			id, p.Key, p.Latest, nullIfEmpty(p.Skipped), p.Deployed,
			firstNonEmpty(p.CheckedAt, nowUTC()))
	} else {
		_, err = r.db.Exec(`
			INSERT INTO packages
				(id, game_id, package_key, latest_version, skipped_version, deployed_version, checked_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(game_id, package_key) WHERE game_id IS NOT NULL DO UPDATE SET
				latest_version = excluded.latest_version,
				skipped_version = excluded.skipped_version,
				deployed_version = excluded.deployed_version,
				checked_at = excluded.checked_at`,
			id, p.GameID, p.Key, p.Latest, nullIfEmpty(p.Skipped), p.Deployed,
			firstNonEmpty(p.CheckedAt, nowUTC()))
	}
	return wrapErr(err, "写入包版本失败")
}

// GetPackage 读取单个包的三态；不存在时 ok=false。
func (r *Repository) GetPackage(gameID, key string) (PackageVersion, bool, error) {
	q := `SELECT id, COALESCE(game_id,''), package_key,
		COALESCE(latest_version,''), COALESCE(skipped_version,''),
		COALESCE(deployed_version,''), COALESCE(checked_at,'')
		FROM packages WHERE package_key = ?`
	args := []any{key}
	if gameID == "" {
		q += ` AND game_id IS NULL`
	} else {
		q += ` AND game_id = ?`
		args = append(args, gameID)
	}

	var p PackageVersion
	err := r.db.QueryRow(q, args...).Scan(
		&p.ID, &p.GameID, &p.Key, &p.Latest, &p.Skipped, &p.Deployed, &p.CheckedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return PackageVersion{}, false, nil
	}
	if err != nil {
		return PackageVersion{}, false, wrapErr(err, "读取包版本失败")
	}
	return p, true, nil
}

// ── 辅助 ──────────────────────────────────────────────

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// wrapErr 给底层错误加上下文，同时保留可 errors.Is 判定的原始错误。
func wrapErr(err error, msg string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalid) || errors.Is(err, ErrDuplicate) {
		return err
	}
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return fmt.Errorf("%w: %s", ErrDuplicate, err)
	}
	if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		return fmt.Errorf("%s: 关联记录不存在: %w", msg, err)
	}
	return fmt.Errorf("%s: %w", msg, err)
}
