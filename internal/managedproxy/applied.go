package managedproxy

import (
	"errors"
	"os"
	"path/filepath"
)

// Applied is the single source of truth for the private endpoint used by Cage.
func Applied(profile, endpoint, revision string) (Store, error) {
	p, err := Load(profile)
	if err == nil {
		err = p.checkApplied(profile, endpoint, revision)
	}
	return p, err
}

// A previous core may still expose a retired account route even when the
// selected environment route is valid. Revocation also covers that interval.
// The core configuration is outside the store bytes, so this is never cached.
func retiredRouteCheck(profile string) error {
	_, err := BoundInterface(filepath.Join(Dir(profile), "config.yaml"))
	if err == nil || os.IsNotExist(err) {
		// A new profile may not have started the proxy core yet.
		return nil
	}
	if errors.Is(err, ErrLocalProxyNode) || errors.Is(err, errInvalidNodeEndpoints) {
		return err
	}
	// A malformed runtime file cannot prove that all retired routes are safe.
	// Keep parser details and private node data out of user-facing errors.
	return errors.New("无法核验代理运行配置，请检查并重新应用节点；外网保持关闭")
}

func (p Store) checkApplied(profile, endpoint, revision string) error {
	if _, ok := p.Find(p.Selected); !ok {
		return errors.New("尚未选择代理节点，请在网络与代理中添加来源并选择节点")
	}
	if _, err := p.Route(); err != nil {
		return err
	}
	if revision == "" || p.Revision == "" || revision != p.Revision || endpoint != p.Endpoint() {
		return errors.New("代理节点尚未应用或配置不一致，请重新应用节点；外网保持关闭")
	}
	return retiredRouteCheck(profile)
}

// StoreReader shares immutable store data among monitor ticks. Route()
// must still run after an address change, even for identical file bytes.
type StoreReader struct{ parsed parsedConfig[Store] }

func (r *StoreReader) Load(profile string) (Store, error) {
	p, err := r.parsed.read(filepath.Join(Dir(profile), "sources.json"), maxStoreSize, func(b []byte) (Store, error) { return parseStore(b, false) })
	if os.IsNotExist(err) {
		return parseStore(nil, true)
	}
	return p, err
}

func (r *StoreReader) Applied(profile, endpoint, revision string) error {
	p, err := r.Load(profile)
	if err != nil {
		return err
	}
	return p.checkApplied(profile, endpoint, revision)
}

// AppliedCheck is Applied's error for the gate watcher's once-a-second check.
type AppliedCheck struct{ reader StoreReader }

func (c *AppliedCheck) Check(profile, endpoint, revision string) error {
	return c.reader.Applied(profile, endpoint, revision)
}
