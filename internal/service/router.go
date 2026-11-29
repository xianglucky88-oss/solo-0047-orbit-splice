package service

import "net/http"

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/example", s.example)
	mux.HandleFunc("POST /v1/build", s.build)
	mux.HandleFunc("POST /v1/packs", s.buildPack)
	mux.HandleFunc("GET /v1/pack-example", s.packExample)
	mux.HandleFunc("GET /v1/artifacts/{digest}", s.download)
	return mux
}
