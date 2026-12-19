package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/mubtadiaat/app/models"
)

// GetAppInfo — PUBLIK (tanpa auth): dipakai halaman login/splash untuk
// menampilkan nama aplikasi sebelum pengguna masuk.
func GetAppInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, models.GetAppInfo(r.Context()))
}

// UpdateAppInfo — pimpinan: ganti identitas aplikasi dari panel Pengaturan.
// Tiga field disimpan ke tabel settings (satu sumber untuk semua halaman).
func UpdateAppInfo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppName     string `json:"app_name"`
		AppLongName string `json:"app_long_name"`
		AppSub      string `json:"app_sub"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Payload tidak valid", http.StatusBadRequest)
		return
	}

	clean := func(s string) string {
		s = strings.TrimSpace(s)
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.Join(strings.Fields(s), " ")
	}

	name := clean(req.AppName)
	long := clean(req.AppLongName)
	sub := clean(req.AppSub)

	if name == "" {
		http.Error(w, "Nama singkat wajib diisi", http.StatusBadRequest)
		return
	}
	if len([]rune(name)) > 40 {
		http.Error(w, "Nama singkat maksimal 40 karakter", http.StatusBadRequest)
		return
	}
	if long == "" {
		http.Error(w, "Nama lengkap wajib diisi", http.StatusBadRequest)
		return
	}
	if len([]rune(long)) > 80 {
		http.Error(w, "Nama lengkap maksimal 80 karakter", http.StatusBadRequest)
		return
	}
	// Subjudul sidebar opsional: kosong -> pakai default (agar sidebar
	// tidak pernah kehilangan teks).
	if sub == "" {
		sub = models.DefaultAppSub
	}
	if len([]rune(sub)) > 40 {
		http.Error(w, fmt.Sprintf("Subjudul sidebar maksimal %d karakter", 40), http.StatusBadRequest)
		return
	}

	pairs := []struct{ k, v string }{
		{"app_name", name},
		{"app_long_name", long},
		{"app_sub", sub},
	}
	for _, p := range pairs {
		if err := models.UpdateSetting(r.Context(), p.k, p.v); err != nil {
			http.Error(w, internalError("", err), http.StatusInternalServerError)
			return
		}
	}

	writeJSON(w, models.GetAppInfo(r.Context()))
}
