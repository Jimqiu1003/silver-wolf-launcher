package gamelab

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/sys/windows"
	"silver-wolf-launcher/internal/platform/win"
)

// Never dial a URI from configuration, follow replica set discovery or send
// user credentials. Only contact our own verified, local MongoDB child.
func (l Layout) database(r run) (*mongo.Client, error) {
	if l.Key != Genshin || len(r.Children) != 2 || !r.Host.alive() {
		return nil, errors.New("请先启动原神服务端")
	}
	ports, _, err := l.ports(r)
	if err != nil {
		return nil, err
	}
	if !ports[len(ports)-1].Verified {
		return nil, errors.New("本机数据库尚未就绪")
	}
	return mongo.Connect(options.Client().SetHosts([]string{loopback(mongoPort)}).SetDirect(true).
		SetConnectTimeout(time.Second).SetServerSelectionTimeout(2 * time.Second).SetMaxPoolSize(2).
		SetRetryWrites(false).SetRetryReads(false).SetAppName("SilverWolf"))
}

func (l Layout) waitMongo(r run, c *child) error {
	deadline := time.Now().Add(75 * time.Second)
	for time.Now().Before(deadline) {
		if l.requested(r) {
			return context.Canceled
		}
		if c.exited() {
			return errors.New("原生数据库提前退出，请检查存档和本次日志")
		}
		db, err := l.database(r)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			err = db.Ping(ctx, nil)
			cancel()
			_ = db.Disconnect(context.Background())
			if err == nil {
				return nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	return errors.New("原生数据库 75 秒内未就绪，未启动 AstaPS")
}

// ImportSave makes a one-time, verified copy of the stopped legacy store.
// Never run mongod against the original, even when recovery is needed.
func (l Layout) ImportSave() error {
	if l.Key != Genshin {
		return errors.New("此游戏不使用 MongoDB")
	}
	release, err := l.lock()
	if err != nil {
		return err
	}
	defer release()
	if err = l.current(); err != nil {
		return err
	}
	if err = l.idle(); err != nil {
		return err
	}
	table, err := win.ReadListeners()
	if err != nil {
		return err
	}
	if len(table.TCP[27017]) != 0 {
		return errors.New("原数据库端口正在使用，请停服后再导入")
	}
	if !isDir(l.ServerPath) || isFile(l.updateMarker()) {
		return errors.New("请先完成服务端配置")
	}
	dest := l.mongoData()
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("已有原生存档或目标不可访问，拒绝覆盖")
	}
	src := filepath.Join(l.Work, "mongodb-data")
	if !isFile(filepath.Join(src, "WiredTiger")) {
		return errors.New("未找到原有 WiredTiger 存档")
	}
	// An unclean shutdown can leave a stale PID. Take a non-blocking OS lock
	// and hold it while copying instead of using/truncating that PID.
	p, err := windows.UTF16PtrFromString(filepath.Join(src, "mongod.lock"))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return errors.New("原存档被占用或锁文件不可读，请先停止原数据库")
	}
	defer windows.CloseHandle(h)
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".import-")
	if err != nil {
		return err
	}
	// Only unpublished files created by this operation can be removed.
	defer os.RemoveAll(stage)
	type stamp struct{ size, mtime int64 }
	files := map[string]stamp{}
	scan := func(verify bool) error {
		return filepath.WalkDir(src, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(src, path)
			if e != nil || !filepath.IsLocal(rel) {
				return errors.New("存档包含无效路径")
			}
			if d.Type()&os.ModeSymlink != 0 {
				return errors.New("存档包含链接，已停止导入")
			}
			target := filepath.Join(stage, rel)
			if d.IsDir() {
				if verify {
					return nil
				}
				return os.MkdirAll(target, 0700)
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return errors.New("存档含非常规文件")
			}
			s := stamp{info.Size(), info.ModTime().UnixNano()}
			if verify {
				if prev, ok := files[rel]; !ok || prev != s {
					return errors.New("原存档正在变化，请停服后再导入")
				}
				delete(files, rel)
				return nil
			}
			files[rel] = s
			return copyChecked(path, target)
		})
	}
	if err = scan(false); err != nil {
		return err
	}
	if err = scan(true); err != nil {
		return err
	}
	if len(files) > 0 {
		return errors.New("导入期间原存档文件数发生变化")
	}
	return os.Rename(stage, dest)
}

func copyChecked(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	before := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, before), in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	check, err := os.Open(dest)
	if err != nil {
		return err
	}
	defer check.Close()
	after := sha256.New()
	if _, err = io.Copy(after, check); err != nil {
		return err
	}
	if string(before.Sum(nil)) != string(after.Sum(nil)) {
		return fmt.Errorf("副本校验失败: %s", filepath.Base(src))
	}
	return nil
}
