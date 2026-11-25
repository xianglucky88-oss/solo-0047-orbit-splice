package service

import (
	"example.local/orbit-splice/internal/domain"
	"example.local/orbit-splice/internal/vault"
)

type Service struct {
	vault vault.Vault
	slots chan struct{}
}

func New(path string) *Service {
	return &Service{vault: vault.Vault{Dir: path}, slots: make(chan struct{}, 2)}
}
func compile(body domain.Request) ([]byte, error) { return domain.Build(body) }
