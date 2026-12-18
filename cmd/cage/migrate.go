package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sylvinus/agent-vm/internal/workbench"
	"golang.org/x/term"
)

const migrationUsage = `CCBox 本地虚拟机冷迁移

  cage migrate export ARCHIVE [--password-stdin]
  cage migrate verify ARCHIVE [--password-stdin]
  cage migrate import ARCHIVE NEW_PROFILE_DIRECTORY [--password-stdin]

先停止环境并完全退出 CCBox。导出读取 CCBOX_CONFIG 指定的配置或默认配置。
只导入自己信任的迁移包。目标必须是不存在的目录，父目录应已存在。
请使用独立强密码，至少 12 字节。默认从终端隐藏输入，自动化可从标准输入读取一行。
请保留原 CCBox 账户密码。迁移不包括宿主机共享项目，需要在目标电脑上重新授权。
`

func runMigration(ctx context.Context, config string, args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, migrationUsage)
		return err
	}
	pipe := len(args) > 0 && args[len(args)-1] == "--password-stdin"
	if pipe {
		args = args[:len(args)-1]
	}
	if !(len(args) == 2 && (args[0] == "export" || args[0] == "verify") || len(args) == 3 && args[0] == "import") {
		return errors.New(migrationUsage)
	}
	for _, arg := range args[1:] {
		if arg == "" || strings.HasPrefix(arg, "-") {
			return errors.New(migrationUsage)
		}
	}
	archive, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}
	var pass []byte
	if pipe {
		line, e := bufio.NewReaderSize(stdin, 4098).ReadSlice('\n')
		if e != nil && e != io.EOF {
			return errors.New("无法读取迁移密码或输入过长")
		}
		pass = bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
	} else {
		f, ok := stdin.(*os.File)
		if !ok || !term.IsTerminal(int(f.Fd())) {
			return errors.New("需要交互终端或 --password-stdin")
		}
		prompt := func(label string) ([]byte, error) {
			fmt.Fprint(out, label)
			b, e := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(out)
			return b, e
		}
		pass, err = prompt("迁移包密码：")
		if err != nil {
			return err
		}
		if args[0] == "export" {
			again, e := prompt("再次输入：")
			defer clear(again)
			if e != nil || !bytes.Equal(pass, again) {
				clear(pass)
				return errors.New("两次密码不一致")
			}
		}
	}
	defer clear(pass)
	if len(pass) < 12 || len(pass) > 4096 {
		return errors.New("迁移密码应为 12–4096 字节")
	}
	switch args[0] {
	case "export":
		if err = workbench.ExportColdVM(ctx, config, archive, pass); err != nil {
			return err
		}
		fmt.Fprintln(out, "已导出并验证加密迁移包。请保留原件并保持源环境关闭。")
	case "verify":
		if err = workbench.VerifyColdVM(ctx, archive, pass); err != nil {
			return err
		}
		fmt.Fprintln(out, "迁移包完整性与版本校验通过。")
	case "import":
		target, e := filepath.Abs(args[2])
		if e != nil {
			return e
		}
		if err = workbench.ImportColdVM(ctx, archive, target, pass); err != nil {
			return err
		}
		fmt.Fprintln(out, "原环境已恢复，网络保持暂停。请在启动 CCBox 前设置 CCBOX_CONFIG 为", filepath.Join(target, "config.json"))
	}
	return nil
}
