package tunnel

import (
	"errors"
	"github.com/nqmgaming/blockads-tunnel/internal/mitm"
)

type WebProxy = mitm.ExplicitProxy
type WebPolicy = mitm.WebPolicy

func (e *Engine) NewWebProxy(https bool, policy WebPolicy) (*WebProxy, error) {
	e.mu.Lock()
	cert, filter := e.stackCertMgr, e.stackMitmFilter
	e.mu.Unlock()
	if cert == nil || filter == nil {
		return nil, errors.New("web filtering is not initialized")
	}
	return mitm.NewExplicitProxy(cert, filter, &mitmBlockerAdapter{Engine: e}, https, policy), nil
}
