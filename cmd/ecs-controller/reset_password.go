package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/clawpai/CDT-ecs/internal/store"
)

var (
	currentEUID = os.Geteuid
	lchownPath  = os.Lchown
)

func dbOwnerForRootFixup(info os.FileInfo) (uid, gid int, needFixup bool) {
	if info == nil || currentEUID() != 0 {
		return -1, -1, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || (stat.Uid == 0 && stat.Gid == 0) {
		return -1, -1, false
	}
	return int(stat.Uid), int(stat.Gid), true
}

func restoreSQLiteOwnership(dataDir string, uid, gid int) error {
	for _, name := range []string{"data.sqlite", "data.sqlite-wal", "data.sqlite-shm", "data.sqlite-journal", ".secret_encryption.key"} {
		p := filepath.Join(dataDir, name)
		fi, err := os.Lstat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			continue
		}
		if err := lchownPath(p, uid, gid); err != nil {
			return err
		}
	}
	return nil
}

// Read from standard input, not process arguments or an environment variable.
func resetPassword(dataDir string, in io.Reader, out io.Writer) error {
	dbPath := filepath.Join(dataDir, "data.sqlite")
	dbInfo, err := os.Stat(dbPath)
	if err != nil {
		return fmt.Errorf("未找到已有数据库，请确认 ECS_DATA_DIR 指向当前服务的数据目录")
	}
	raw, err := io.ReadAll(io.LimitReader(in, 256))
	if err != nil {
		return fmt.Errorf("无法读取密码")
	}
	line := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if strings.ContainsAny(line, "\r\n") {
		return fmt.Errorf("请输入单行密码，长度需要 6 到 72 字节")
	}
	password := strings.TrimSpace(line)
	if len(password) < 6 || len(password) > 72 {
		return fmt.Errorf("请输入单行密码，长度需要 6 到 72 字节")
	}

	ownerUID, ownerGID, preserveOwner := dbOwnerForRootFixup(dbInfo)
	var st *store.Store
	defer func() {
		if st != nil {
			_ = st.Close()
		}
		if preserveOwner {
			if fixErr := restoreSQLiteOwnership(dataDir, ownerUID, ownerGID); fixErr != nil {
				fmt.Fprintf(out, "警告：检测到以 root 身份操作非 root 属主 (%d:%d) 的数据库，恢复文件属主失败：%v；若服务出现 SQLITE_READONLY，请执行 chown %d:%d %s/data.sqlite* 或重启容器。\n", ownerUID, ownerGID, fixErr, ownerUID, ownerGID, dataDir)
			} else {
				fmt.Fprintf(out, "提示：检测到以 root 身份操作非 root 属主 (%d:%d) 的数据库，已自动保持 data.sqlite 及 WAL/SHM 文件属主。\n", ownerUID, ownerGID)
			}
		}
	}()

	st, err = store.Open(dataDir)
	if err != nil {
		return err
	}
	if err = st.ResetAdminPassword(password); err != nil {
		return err
	}
	fmt.Fprintln(out, "管理员密码已重置，密码登录已开启，旧登录会话已失效。账号、配置、历史记录和 Passkey 均已保留。")
	return nil
}
