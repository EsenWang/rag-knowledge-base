//go:build windows

package localsandbox

import (
	"github.com/EsenWang/rag-knowledge-base/internal/localsandbox/core"
	"github.com/EsenWang/rag-knowledge-base/internal/localsandbox/winhost"
)

func NewBackend() (core.Backend, error) { return winhost.New() }
