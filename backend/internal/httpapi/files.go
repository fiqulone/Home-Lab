package httpapi

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"homelabs/internal/httpapi/middleware"
	"homelabs/internal/modules/sessions"
	"homelabs/internal/modules/storage"
	"homelabs/internal/platform/broker"
)

func fileRoute(r *http.Request) (string, string, bool) {
	p, ok := strings.CutPrefix(r.URL.Path, "/lab/shelves/")
	id, op, _ := strings.Cut(p, "/")
	if !ok || len(id) > 64 || !storage.UUID.MatchString(id) {
		return "", "", false
	}
	switch op {
	case "preview", "download":
		return id, op, r.Method == "GET"
	case "upload", "operations":
		return id, op, r.Method == "POST"
	}
	return "", "", false
}

func preview(name string, b []byte) string {
	mime := http.DetectContentType(b)
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".md", ".csv", ".log":
		if len(b) <= 256<<10 && utf8.Valid(b) && !bytes.ContainsRune(b, 0) {
			return "text/plain"
		}
	case ".pdf":
		if bytes.HasPrefix(b, []byte("%PDF-")) {
			return "application/pdf"
		}
	case ".jpg", ".jpeg", ".png":
		if mime == "image/png" || mime == "image/jpeg" {
			cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
			if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 8192 && cfg.Height <= 8192 && cfg.Width*cfg.Height <= 16000000 {
				return mime
			}
		}
	case ".mp4", ".webm", ".wav", ".mp3", ".ogg":
		switch mime {
		case "video/mp4", "video/webm", "audio/wave", "audio/mpeg", "application/ogg":
			return mime
		}
	}
	return ""
}

func serveFile(w http.ResponseWriter, r *http.Request, g *middleware.Guard, s *sessions.Service, token, id, op string) {
	ctx := r.Context()
	if r.Method == "POST" && !g.ValidCSRF(r, token) {
		failure(w, 403, "FORBIDDEN", "Akses ditolak")
		return
	}
	req := storage.Transfer{}
	invalid := func() { failure(w, 422, "INVALID_INPUT", "Permintaan file tidak valid") }
	if op == "operations" {
		if r.ContentLength > 4096 || !g.ValidCSRF(r, token) {
			failure(w, 403, "FORBIDDEN", "Akses ditolak")
			return
		}
		if !decode(w, r, &req.Change) {
			return
		}
		if req.Read() || req.Action == "upload" {
			invalid()
			return
		}
	} else {
		name, err := url.PathUnescape(r.Header.Get("X-HL-Path"))
		if err != nil || len(r.Header.Values("X-HL-Path")) != 1 {
			invalid()
			return
		}
		req.Path, req.Action = name, op
	}
	if !req.Valid() {
		invalid()
		return
	}
	if !req.Read() && (!g.ValidCSRF(r, token) || len(r.Header.Values("X-HL-Confirm")) != 1 || r.Header.Get("X-HL-Confirm") != "yes" || len(r.Header.Values("Idempotency-Key")) != 1) {
		failure(w, 403, "FORBIDDEN", "Konfirmasi diperlukan")
		return
	}
	var data []byte
	var err error
	if req.Read() {
		err = g.Download(w, r, s, id)
	}
	if op == "upload" {
		data, err = g.Upload(w, r, s, id)
		defer clear(data)
	}
	if err == middleware.ErrTransfer {
		invalid()
		return
	}
	if err != nil {
		accessError(w, err)
		return
	}
	req.Volume, err = s.ReadVolume(ctx, token, id)
	if err != nil {
		accessError(w, err)
		return
	}
	inv, err := storage.Read()
	d := inv.Reconcile(req.Volume)
	if err != nil || !(d.Status == "mounted" || req.Read() && d.Status == "readonly") {
		accessError(w, storage.ErrUnavailable)
		return
	}
	job, err := s.BeginFile(ctx, token, r.Header.Get("Idempotency-Key"), req)
	if err != nil {
		accessError(w, err)
		return
	}
	out, err := broker.Transfer(ctx, req, data)
	defer clear(out)
	kind := "application/octet-stream"
	if op == "preview" {
		kind = preview(req.Path, out)
	}
	if e := s.EndFile(job, err == nil && kind != ""); e != nil {
		accessError(w, e)
		return
	}
	if err != nil {
		failure(w, 409, "CONFLICT", "Periksa izin, kapasitas dan tujuan file")
		return
	}
	if kind == "" {
		failure(w, 415, "UNSUPPORTED", "Pratinjau tidak tersedia")
		return
	}
	if req.Read() {
		w.Header().Set("Content-Type", kind)
		w.Write(out)
		return
	}
	w.Write([]byte(`{"data":{"id":"` + job.ID + `"}}`))
}
