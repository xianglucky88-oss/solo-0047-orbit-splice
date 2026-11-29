package service

import (
	"example.local/orbit-splice/internal/domain"
	"net/http"
)

func (s *Service) buildPack(w http.ResponseWriter, r *http.Request) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.Header().Set("Retry-After", "1")
		problem(w, 503, "compiler busy")
		return
	}
	input, status, err := decodePack(w, r)
	if err != nil {
		problem(w, status, err.Error())
		return
	}
	bytes, err := domain.BuildPack(input)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	if r.Context().Err() != nil {
		return
	}
	digest, created, err := s.vault.Put(bytes)
	if err != nil {
		problem(w, 500, "cannot save artifact")
		return
	}
	location := "/v1/artifacts/" + digest
	w.Header().Set("Location", location)
	status = 200
	if created {
		status = 201
	}
	writeJSON(w, status, Receipt{Digest: digest, Bytes: len(bytes), Artifact: location})
}
