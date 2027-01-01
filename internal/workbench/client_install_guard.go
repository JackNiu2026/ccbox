package workbench

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/host"
)

const aiOfflineOrigin = "offline"

var errAIInFlight = errors.New("上次维护的完成状态尚未确认，请保持环境运行，待软件包事务结束后重试")

// Called with Server.mu held. Cancel closes already established CONNECT
// tunnels, including when the user quickly resumes after a manual pause.
func (s *Server) revokeAIMaintenanceLocked() {
	if cancel := s.aiClients.maintenanceCancel; cancel != nil {
		cancel()
	}
}

func (s *Server) maintenanceReceipt() string {
	return filepath.Join(s.profile, "ai-maintenance-inflight.json")
}

// Mutating jobs leave an intent before SSH starts. An SSH exit code alone
// cannot establish whether systemd's independent unit has stopped. Reconcile
// after a service restart as well, before allowing a power/storage operation.
func (s *Server) guardAIMaintenance() error {
	return reconcileAIMaintenance(s.maintenanceReceipt(), func(ctx context.Context) ([]byte, error) {
		return s.guest(ctx, "state=$(systemctl show cage-maintenance-operation.service --property=ActiveState --value) || test \"$state\" = inactive || exit 1; printf '%s' \"$state\"")
	})
}

func reconcileAIMaintenance(path string, probe func(context.Context) ([]byte, error)) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return errAIInFlight
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	data, err := probe(ctx)
	if err != nil || !aiUnitSettled(string(data)) {
		return errAIInFlight
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return errAIInFlight
	}
	return nil
}

func aiUnitSettled(raw string) bool {
	switch strings.TrimSpace(raw) {
	case "inactive", "failed":
		return true
	}
	return false
}

func (s *Server) aiMaintenanceAuthorization(epoch context.Context, plan aiPlan, offline bool, path string) func(context.Context, bool) bool {
	return func(ctx context.Context, commit bool) bool {
		if commit && plan.transaction == "" || ctx.Err() != nil || epoch.Err() != nil {
			return false
		}
		if !offline {
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if !s.phoneSurfaceNetwork(probe) {
				return false
			}
		}
		if s.trialBlocked(path, http.MethodPost) {
			return false
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return !s.closing && (offline || (!s.networkPaused && !s.proxyNetworkLost)) &&
			ctx.Err() == nil && epoch.Err() == nil && (plan.transaction == "" || plan.expires.After(time.Now()))
	}
}

func (s *Server) aiHostSpace(offline bool) (uint64, error) {
	if offline {
		return 0, nil
	}
	free, ok := host.FreeGiB(s.instanceDir())
	if !ok || free < 1 {
		return 0, aiInstallError("ERROR HOST_SPACE")
	}
	return uint64(free) << 30, nil
}

// Only allowlisted failure classes cross the guest boundary. Never echo
// stderr, arbitrary stdout, full repository URLs, package data or tokens.
func aiInstallError(output string) error {
	switch strings.TrimSpace(output) {
	case "ERROR HOST_SPACE":
		return errors.New("虚拟磁盘所在主机卷空间不足或无法核实，请释放空间后重试")
	case "ERROR SPACE":
		return errors.New("客机根目录、安装目录或临时目录空间不足，请释放空间后重新检查")
	case "ERROR PREREQUISITE":
		return errors.New("缺少 Chromium、输入桥或运行组件，请先在环境维护中检查并修复组件")
	case "ERROR SOURCE":
		return errors.New("无法获取官方软件源，请检查网络和代理后重试")
	case "ERROR SIGNATURE":
		return errors.New("软件源签名、密钥或包来源校验失败，请检查官方发布信息")
	case "ERROR SOURCE_CHANGED":
		return errors.New("维护期间检测到系统软件源或信任配置变化，请检查客机软件源，确认安全后再修复")
	case "ERROR STATE":
		return errors.New("软件包归属、状态或运行会话已变化，请关闭客户端并刷新后重试")
	case "ERROR CONFLICT":
		return errors.New("存在软件包冲突或额外变更，请检查依赖和未完成的软件包事务")
	case "ERROR DRIFT":
		return errors.New("软件包版本、依赖或卸载范围已变化，请重新检查并确认")
	case "ERROR AUTH":
		return errors.New("维护授权已失效，请检查登录、试用期限和网络安全状态并重新确认")
	case "ERROR COMMIT":
		return errors.New("软件包事务未完成，请刷新客户端状态，检查后确认修复，原有资料已保留")
	}
	return errAIInstall
}
