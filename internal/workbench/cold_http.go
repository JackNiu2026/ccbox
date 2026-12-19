package workbench

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) coldMigration(w http.ResponseWriter, r *http.Request) {
	if !s.hasTrustedView(r) || !s.localVMStorage() || s.desktopEntry {
		http.Error(w, "请在本机 CCBox 窗口中使用冷迁移", http.StatusForbidden)
		return
	}
	var input struct {
		Operation string `json:"operation"`
		Archive   string `json:"archive"`
		Target    string `json:"target"`
		Password  string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	op, archive, target := input.Operation, input.Archive, input.Target
	validPath := func(p string) bool { return filepath.IsAbs(p) && !strings.ContainsAny(p, "\r\n\x00") }
	switch {
	case op != "export" && op != "verify" && op != "import":
		http.Error(w, "未知的冷迁移操作", 400)
		return
	case !validPath(archive) || (op == "import" && !validPath(target)):
		http.Error(w, "请填写完整的绝对路径", 400)
		return
	case op == "export" && !strings.EqualFold(filepath.Ext(archive), ".ccbox"):
		http.Error(w, "请使用 .ccbox 文件名", 400)
		return
	case len(input.Password) < 12 || len(input.Password) > 4096 || strings.ContainsAny(input.Password, "\r\n"):
		http.Error(w, "迁移密码长度应为 12 至 4096 字节", 400)
		return
	}
	if op == "import" {
		if err := checkColdTargetPath(target, ""); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	password := []byte(input.Password)
	input.Password = ""
	s.launch(w, "migration-"+op, func() error {
		defer clear(password)
		ctx := s.operationContext()
		if op == "export" {
			if s.windowsGuest != nil {
				return errors.New("暂不支持导出 Hyper-V 客机")
			}
			if s.vmRunning() {
				return errors.New("请先停止环境再导出")
			}
			s.setMessage("正在加密并校验迁移包")
			return exportColdVMLocked(ctx, s.configPath, archive, password)
		}
		info, err := os.Lstat(archive)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("请选择迁移包文件")
		}
		if op == "verify" {
			s.setMessage("正在验证迁移包")
			return VerifyColdVM(ctx, archive, password)
		}
		s.setMessage("正在验证并导入环境")
		return ImportColdVM(ctx, archive, target, password)
	})
}
